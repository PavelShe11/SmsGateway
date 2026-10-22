package common

import (
	"errors"
	"net/http"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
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

// RespondUnexpectedError — ответ на ошибку, которую хендлер не разобрал как доменную:
// недоступная БД — 503 (клиент повторит запрос позже), всё остальное — 500.
func RespondUnexpectedError(c *gin.Context, err error) {
	if errors.Is(err, apperr.ErrDBUnavailable) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "service unavailable"})
		return
	}
	RespondInternalError(c)
}

// RespondTooManyRequests — 429 с Retry-After в секундах: без него клиент повторяет наугад.
func RespondTooManyRequests(c *gin.Context, retryAfter string) {
	c.Header("Retry-After", retryAfter)
	c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
}
