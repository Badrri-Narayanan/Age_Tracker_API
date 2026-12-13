package middleware

import (
	"net/http"

	gin "github.com/gin-gonic/gin"
	cors "github.com/rs/cors/wrapper/gin"
)

// HandleCrossOriginRequest allows the browser UI to send the Authorization header, which cors.Default() does not permit.
func HandleCrossOriginRequest() gin.HandlerFunc {
	return cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodHead},
		AllowedHeaders: []string{"Accept", "Content-Type", "Authorization"},
	})
}
