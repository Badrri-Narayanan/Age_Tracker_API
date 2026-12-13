package server

import (
	"fmt"
	"net/http"

	"main/auth"
	"main/controller"
	"main/middleware"
	"main/store"

	"github.com/gin-gonic/gin"
)

func NewRouter(s store.Store, tokens *auth.TokenManager, port string) *gin.Engine {
	router := gin.Default()
	router.Use(middleware.HandleCrossOriginRequest())

	router.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, fmt.Sprintf("The server is up and running at port %v", port))
	})

	authController := &controller.AuthController{Store: s, Tokens: tokens}
	router.POST("/auth/register", authController.Register)
	router.POST("/auth/login", authController.Login)

	peopleController := &controller.PeopleController{Store: s}
	customer := router.Group("/customers/:can", middleware.RequireAuth(tokens), middleware.RequireOwnCAN())
	customer.GET("/people", peopleController.List)
	customer.POST("/people", peopleController.Add)

	return router
}
