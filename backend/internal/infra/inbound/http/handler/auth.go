package handler

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"net/http"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// AuthService — интерфейс, нужный обработчикам авторизации.
// *service.AuthService удовлетворяет ему неявно.
type AuthService interface {
	SendCode(ctx context.Context, email string) (expiresAt time.Time, err error)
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

// isRequestSecure определяет, пришёл ли конкретный запрос по HTTPS — по заголовку X-Forwarded-Proto
// (конвенция, которую выставляет любой reverse-proxy: Traefik, Nginx, ingress) с фолбэком на TLS
// самого соединения. Какие схемы вообще доходят до приложения — решает proxy, а не сервис, поэтому
// схема определяется на каждый запрос заново, а не берётся из конфига, зафиксированного при старте.
func isRequestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return r.Header.Get("X-Forwarded-Proto") == "https"
}

type sendCodeRequest struct {
	Email string `json:"email" binding:"required,email" example:"user@example.com"`
}

type verifyCodeRequest struct {
	Email string `json:"email" binding:"required,email" example:"user@example.com"`
	Code  string `json:"code" binding:"required,len=6" example:"123456"`
}

// SendCode godoc
//
//	@Summary		Запрос OTP-кода
//	@Description	Отправляет 6-значный OTP-код на email. Если аккаунт не существует — создаётся автоматически.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		sendCodeRequest	true	"Email пользователя"
//	@Success		200
//	@Failure		400	{object}	common.ErrorResponse
//	@Failure		429	{object}	common.ErrorResponse	"OTP ещё не истёк"
//	@Failure		500	{object}	common.ErrorResponse
//	@Router			/auth/send-code [post]
func (h *AuthHandler) SendCode(c *gin.Context) {
	var req sendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("invalid send-code request", zap.Error(err))
		common.RespondInvalidRequest(c, "email is required")
		return
	}
	expiresAt, err := h.svc.SendCode(c.Request.Context(), req.Email)
	if err != nil && !errors.Is(err, apperr.ErrOTPNotExpired) {
		logger.Ctx(c.Request.Context(), h.log).Error("send-code failed", zap.String("email", req.Email), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"expires_at": expiresAt.Unix()})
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
//	@Failure		400		{object}	common.ErrorResponse
//	@Failure		401		{object}	common.ErrorResponse	"Неверный или истёкший код"
//	@Failure		500		{object}	common.ErrorResponse
//	@Router			/auth/verify-code [post]
func (h *AuthHandler) VerifyCode(c *gin.Context) {
	var req verifyCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Ctx(c.Request.Context(), h.log).Warn("invalid verify-code request", zap.Error(err))
		common.RespondInvalidRequest(c, "email and 6-digit code are required")
		return
	}

	token, err := h.svc.VerifyCode(c.Request.Context(), req.Email, req.Code)
	if err != nil {
		if errors.Is(err, apperr.ErrOTPExpired) || errors.Is(err, apperr.ErrOTPInvalid) {
			common.RespondUnauthorized(c)
			return
		}
		logger.Ctx(c.Request.Context(), h.log).Error("verify-code failed", zap.String("email", req.Email), zap.Error(err))
		common.RespondUnexpectedError(c, err)
		return
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "session",
		Value:    token,
		MaxAge:   int((30 * 24 * time.Hour).Seconds()),
		Path:     "/",
		HttpOnly: true,
		Secure:   isRequestSecure(c.Request),
		SameSite: http.SameSiteLaxMode,
	})
	c.Status(http.StatusOK)
}

// Logout godoc
//
//	@Summary		Выход
//	@Description	Удаляет сессию из БД и очищает cookie session.
//	@Tags			Auth
//	@Success		204
//	@Failure		401	{object}	common.ErrorResponse
//	@Security		sessionAuth
//	@Router			/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	if _, ok := c.Get("session_id"); !ok {
		common.RespondUnauthorized(c)
		return
	}

	token, _ := c.Cookie("session")
	_ = h.svc.Logout(c.Request.Context(), token)
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "session",
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		Secure:   isRequestSecure(c.Request),
		SameSite: http.SameSiteLaxMode,
	})
	c.Status(http.StatusNoContent)
}
