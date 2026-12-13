package controller

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"main/middleware"
	"main/model"
	"main/store"

	"github.com/gin-gonic/gin"
)

const maxNameLength = 200

type PeopleController struct {
	Store store.Store
}

// The CAN always comes from the verified token, never from the request, so even a routing mistake cannot expose another customer's data.

func (c *PeopleController) List(ctx *gin.Context) {
	people, err := c.Store.ListPeople(ctx.Request.Context(), middleware.CallerCAN(ctx))
	if err != nil {
		log.Printf("list people: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "unable to fetch people"})
		return
	}
	for i := range people {
		people[i].CalculateAge()
	}
	ctx.JSON(http.StatusOK, people)
}

func (c *PeopleController) Add(ctx *gin.Context) {
	var person model.UserInfo
	if err := ctx.ShouldBindJSON(&person); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "body must be JSON with name and date_of_birth"})
		return
	}
	name := strings.TrimSpace(person.Name)
	if name == "" || len(name) > maxNameLength {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "name must be 1-200 characters"})
		return
	}
	dateOfBirth, err := time.Parse("2006-01-02", person.DateOfBirth)
	if err != nil || dateOfBirth.After(time.Now()) {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "date_of_birth must be a past date in YYYY-MM-DD format"})
		return
	}

	id, err := c.Store.AddPerson(ctx.Request.Context(), middleware.CallerCAN(ctx), name, dateOfBirth)
	if errors.Is(err, store.ErrDuplicate) {
		ctx.JSON(http.StatusConflict, gin.H{"error": "you already have a person with this name"})
		return
	}
	if err != nil {
		log.Printf("add person: %v", err)
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{"id": id, "name": name, "date_of_birth": person.DateOfBirth})
}
