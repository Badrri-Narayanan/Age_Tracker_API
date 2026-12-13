package controller

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"

	"main/auth"
	"main/model"
	"main/store"

	"github.com/gin-gonic/gin"
)

const maxCANAttempts = 5

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,50}$`)

type AuthController struct {
	Store  store.Store
	Tokens *auth.TokenManager
}

func (c *AuthController) Register(ctx *gin.Context) {
	var creds model.Credentials
	if err := ctx.ShouldBindJSON(&creds); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "body must be JSON with username and password"})
		return
	}
	username := strings.ToLower(strings.TrimSpace(creds.Username))
	if !usernamePattern.MatchString(username) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "username must be 3-50 characters: letters, digits, '.', '_' or '-'"})
		return
	}
	hash, err := auth.HashPassword(creds.Password)
	if errors.Is(err, auth.ErrPasswordLength) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		log.Printf("hash password: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	// A new CAN can collide with an existing one; the database's unique constraint catches it and we draw again.
	for attempt := 0; attempt < maxCANAttempts; attempt++ {
		can, err := auth.NewCAN()
		if err != nil {
			log.Printf("generate CAN: %v", err)
			break
		}
		err = c.Store.CreateUser(ctx.Request.Context(), can, username, hash)
		if err == nil {
			ctx.JSON(http.StatusCreated, gin.H{"can": can, "username": username})
			return
		}
		if !errors.Is(err, store.ErrDuplicate) {
			log.Printf("create user: %v", err)
			break
		}
		if _, lookupErr := c.Store.GetUserByUsername(ctx.Request.Context(), username); lookupErr == nil {
			ctx.JSON(http.StatusConflict, gin.H{"error": "username is already taken"})
			return
		}
	}
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

func (c *AuthController) Login(ctx *gin.Context) {
	var creds model.Credentials
	if err := ctx.ShouldBindJSON(&creds); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "body must be JSON with username and password"})
		return
	}
	username := strings.ToLower(strings.TrimSpace(creds.Username))

	user, err := c.Store.GetUserByUsername(ctx.Request.Context(), username)
	if errors.Is(err, store.ErrNotFound) {
		auth.SpendTimeOnMissingUser(creds.Password)
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "invalid username or password"})
		return
	}
	if err != nil {
		log.Printf("load user: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	if !auth.CheckPassword(user.PasswordHash, creds.Password) {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "invalid username or password"})
		return
	}

	token, err := c.Tokens.Issue(user.CAN, user.Username)
	if err != nil {
		log.Printf("issue token: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   int(c.Tokens.TTL().Seconds()),
		"can":          user.CAN,
		"username":     user.Username,
	})
}
