package middleware

import (
	"net/http"
	"strings"

	"main/auth"

	"github.com/gin-gonic/gin"
)

const callerCANKey = "callerCAN"

// RequireAuth rejects requests without a valid bearer token and records the caller's CAN for later handlers.
func RequireAuth(tokens *auth.TokenManager) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		header := ctx.GetHeader("Authorization")
		tokenString, found := strings.CutPrefix(header, "Bearer ")
		if !found || tokenString == "" {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		can, err := tokens.Verify(tokenString)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		ctx.Set(callerCANKey, can)
		ctx.Next()
	}
}

// RequireOwnCAN refuses any request whose :can path segment is not the caller's own CAN.
func RequireOwnCAN() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Param("can") != CallerCAN(ctx) {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "you can only access your own CAN"})
			return
		}
		ctx.Next()
	}
}

func CallerCAN(ctx *gin.Context) string {
	return ctx.GetString(callerCANKey)
}
