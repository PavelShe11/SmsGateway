package common

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ErrorResponse используется в Swagger-аннотациях для описания ошибок.
type ErrorResponse struct {
	Error string `json:"error" example:"unauthorized"`
}

func RespondUnauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
}

func RespondInvalidRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": msg})
}

func RespondInternalError(c *gin.Context) {
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}

func RespondTooManyRequests(c *gin.Context) {
	c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
}
