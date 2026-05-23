package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/shared"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AuthService — интерфейс, нужный обработчикам авторизации.
// *service.AuthService удовлетворяет ему неявно.
type AuthService interface {
	SendCode(ctx context.Context, email string) error
	VerifyCode(ctx context.Context, email, code string) (sessionToken string, err error)
	Logout(ctx context.Context, sessionToken string) error
}

type AuthHandler struct {
	svc AuthService
	log *zap.Logger
}

func NewAuthHandler(svc AuthService, log *zap.Logger) *AuthHandler {
	return &AuthHandler{
		svc: svc,
		log: log.Named("auth-handler"),
	}
}

// ── Request / Response structs ────────────────────────────────────────────────

type sendCodeRequest struct {
	Email string `json:"email" binding:"required,email" example:"user@example.com"`
}

type verifyCodeRequest struct {
	Email string `json:"email" binding:"required,email" example:"user@example.com"`
	Code  string `json:"code" binding:"required,len=6" example:"123456"`
}

// ── Handlers ──────────────────────────────────────────────────────────────────

// SendCode godoc
//
//	@Summary		Запрос OTP-кода
//	@Description	Отправляет 6-значный OTP-код на email. Если аккаунт не существует — создаётся автоматически.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		sendCodeRequest	true	"Email пользователя"
//	@Success		200
//	@Failure		400	{object}	shared.ErrorResponse
//	@Failure		429	{object}	shared.ErrorResponse	"OTP ещё не истёк"
//	@Failure		500	{object}	shared.ErrorResponse
//	@Router			/auth/send-code [post]
func (h *AuthHandler) SendCode(c *gin.Context) {
	var req sendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid send-code request", zap.Error(err))
		shared.RespondInvalidRequest(c, "email is required")
		return
	}
	if err := h.svc.SendCode(c.Request.Context(), req.Email); err != nil {
		if errors.Is(err, apperr.ErrOTPNotExpired) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "OTP code already sent, please wait until it expires"})
			return
		}
		h.log.Error("send-code failed", zap.String("email", req.Email), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}
	c.Status(http.StatusOK)
}

// VerifyCode godoc
//
//	@Summary		Подтверждение OTP-кода
//	@Description	Проверяет OTP-код и создаёт сессию. Cookie session устанавливается автоматически.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	verifyCodeRequest	true	"Email и OTP-код"
//	@Success		200		"Сессия создана, cookie session установлен"
//	@Failure		400		{object}	shared.ErrorResponse
//	@Failure		401		{object}	shared.ErrorResponse	"Неверный или истёкший код"
//	@Failure		500		{object}	shared.ErrorResponse
//	@Router			/auth/verify-code [post]
func (h *AuthHandler) VerifyCode(c *gin.Context) {
	var req verifyCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.log.Warn("invalid verify-code request", zap.Error(err))
		shared.RespondInvalidRequest(c, "email and 6-digit code are required")
		return
	}

	token, err := h.svc.VerifyCode(c.Request.Context(), req.Email, req.Code)
	if err != nil {
		if errors.Is(err, apperr.ErrOTPExpired) || errors.Is(err, apperr.ErrOTPInvalid) {
			shared.RespondUnauthorized(c)
			return
		}
		h.log.Error("verify-code failed", zap.String("email", req.Email), zap.Error(err))
		shared.RespondInternalError(c)
		return
	}

	secure := isSecureRequest(c.Request)
	sameSite := http.SameSiteLaxMode
	if secure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "session",
		Value:    token,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
	c.Status(http.StatusOK)
}

// Logout godoc
//
//	@Summary		Выход
//	@Description	Удаляет сессию из БД и очищает cookie session.
//	@Tags			Auth
//	@Success		204
//	@Failure		401	{object}	shared.ErrorResponse
//	@Security		sessionAuth
//	@Router			/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	token, _ := c.Cookie("session")
	_ = h.svc.Logout(c.Request.Context(), token)
	secure := isSecureRequest(c.Request)
	sameSite := http.SameSiteLaxMode
	if secure {
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "session",
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
	c.Status(http.StatusNoContent)
}

// isSecureRequest возвращает true если запрос пришёл по HTTPS.
// Проверяет TLS напрямую и заголовок X-Forwarded-Proto (для reverse proxy).
func isSecureRequest(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}
