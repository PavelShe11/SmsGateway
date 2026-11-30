package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"math/big"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// Интерфейсы определяются здесь — сервис является их потребителем.

type UserRepository interface {
	FindByEmail(ctx context.Context, email string) (*entity.User, error)
	Create(ctx context.Context, email string) (*entity.User, error)
}

type OtpRepository interface {
	Create(ctx context.Context, userID uuid.UUID, codeHash string, expiresAt time.Time) (*entity.OtpSession, error)
	FindLatestByUserID(ctx context.Context, userID uuid.UUID) (*entity.OtpSession, error)
	ConsumeAttempt(ctx context.Context, id uuid.UUID, max int) (int, error)
	DeleteByID(ctx context.Context, id uuid.UUID) error
	DeleteByUserID(ctx context.Context, userID uuid.UUID) error
}

type SessionRepository interface {
	Create(ctx context.Context, userID uuid.UUID, tokenHash string, expiresAt time.Time) (*entity.Session, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*entity.Session, error)
	UpdateExpiry(ctx context.Context, id uuid.UUID, expiresAt time.Time) error
	DeleteByID(ctx context.Context, id uuid.UUID) error
}

type EmailSender interface {
	SendOTP(ctx context.Context, to, code string) error
}

// ──────────────────────────────────────────────────────────────────────────────

type AuthService struct {
	userRepo    UserRepository
	otpRepo     OtpRepository
	sessionRepo SessionRepository
	email       EmailSender
	log         *zap.Logger
}

func NewAuthService(
	userRepo UserRepository,
	otpRepo OtpRepository,
	sessionRepo SessionRepository,
	email EmailSender,
	log *zap.Logger,
) *AuthService {
	return &AuthService{
		userRepo:    userRepo,
		otpRepo:     otpRepo,
		sessionRepo: sessionRepo,
		email:       email,
		log:         log.Named("auth-service"),
	}
}

const (
	sessionTTL          = 30 * 24 * time.Hour
	sessionRefreshEvery = time.Hour
	otpMaxAttempts      = 5
)

func (s *AuthService) SendCode(ctx context.Context, email string) (time.Time, error) {
	logger.Ctx(ctx, s.log).Info("sending OTP code", zap.String("email", email))

	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if !errors.Is(err, apperr.ErrNotFound) {
			logger.Ctx(ctx, s.log).Error("failed to find user", zap.String("email", email), zap.Error(err))
			return time.Time{}, fmt.Errorf("find user: %w", err)
		}
		logger.Ctx(ctx, s.log).Info("user not found, creating new", zap.String("email", email))
		user, err = s.userRepo.Create(ctx, email)
		if err != nil {
			logger.Ctx(ctx, s.log).Error("failed to create user", zap.String("email", email), zap.Error(err))
			return time.Time{}, fmt.Errorf("create user: %w", err)
		}
	}

	existing, err := s.otpRepo.FindLatestByUserID(ctx, user.ID)
	if err == nil && time.Now().Before(existing.ExpiresAt) {
		logger.Ctx(ctx, s.log).Info("OTP still valid, skipping resend", zap.String("email", email))
		return existing.ExpiresAt, apperr.ErrOTPNotExpired
	}

	code, err := generateOTP()
	if err != nil {
		return time.Time{}, fmt.Errorf("generate otp: %w", err)
	}

	codeHash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return time.Time{}, fmt.Errorf("hash otp: %w", err)
	}

	if err := s.otpRepo.DeleteByUserID(ctx, user.ID); err != nil {
		return time.Time{}, fmt.Errorf("delete old otps: %w", err)
	}

	expiresAt := time.Now().Add(2 * time.Minute)
	if _, err := s.otpRepo.Create(ctx, user.ID, string(codeHash), expiresAt); err != nil {
		return time.Time{}, fmt.Errorf("save otp: %w", err)
	}

	if err := s.email.SendOTP(ctx, email, code); err != nil {
		logger.Ctx(ctx, s.log).Error("failed to send OTP email", zap.String("email", email), zap.Error(err))
		return time.Time{}, fmt.Errorf("send email: %w", err)
	}

	logger.Ctx(ctx, s.log).Info("OTP code sent successfully", zap.String("email", email))
	return expiresAt, nil
}

func (s *AuthService) VerifyCode(ctx context.Context, email, code string) (string, error) {
	logger.Ctx(ctx, s.log).Info("verifying OTP code", zap.String("email", email))

	user, otp, err := s.findActiveOtp(ctx, email)
	if err != nil {
		return "", err
	}
	if err := s.checkOtpCode(ctx, email, otp, code); err != nil {
		return "", err
	}

	_ = s.otpRepo.DeleteByUserID(ctx, user.ID)

	return s.createSession(ctx, email, user)
}

// findActiveOtp находит пользователя и его последний неистёкший код. Неизвестный email и
// отсутствие кода отдаются как ErrOTPInvalid: по ответу нельзя узнать, есть ли аккаунт.
func (s *AuthService) findActiveOtp(ctx context.Context, email string) (*entity.User, *entity.OtpSession, error) {
	user, err := s.userRepo.FindByEmail(ctx, email)
	if errors.Is(err, apperr.ErrNotFound) {
		logger.Ctx(ctx, s.log).Warn("verify failed: user not found", zap.String("email", email))
		return nil, nil, apperr.ErrOTPInvalid
	}
	if err != nil {
		return nil, nil, err
	}

	otp, err := s.otpRepo.FindLatestByUserID(ctx, user.ID)
	if errors.Is(err, apperr.ErrNotFound) {
		logger.Ctx(ctx, s.log).Warn("verify failed: no OTP found", zap.String("email", email))
		return nil, nil, apperr.ErrOTPInvalid
	}
	if err != nil {
		return nil, nil, err
	}

	if time.Now().After(otp.ExpiresAt) {
		logger.Ctx(ctx, s.log).Warn("verify failed: OTP expired", zap.String("email", email))
		return nil, nil, apperr.ErrOTPExpired
	}
	return user, otp, nil
}

// checkOtpCode списывает попытку и сверяет код. Попытка списывается до bcrypt атомарным
// UPDATE: параллельные запросы не проскочат предел.
func (s *AuthService) checkOtpCode(ctx context.Context, email string, otp *entity.OtpSession, code string) error {
	attempt, err := s.otpRepo.ConsumeAttempt(ctx, otp.ID, otpMaxAttempts)
	if errors.Is(err, apperr.ErrNotFound) {
		logger.Ctx(ctx, s.log).Warn("verify failed: OTP attempts exhausted", zap.String("email", email))
		return apperr.ErrOTPInvalid
	}
	if err != nil {
		return err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(otp.CodeHash), []byte(code)); err != nil {
		logger.Ctx(ctx, s.log).Warn("verify failed: invalid OTP code", zap.String("email", email))
		// Исчерпанный код удаляется: иначе SendCode увидит неистёкший OTP и до конца срока
		// не выдаст новый. По id, а не по user_id — код, запрошенный тем временем, не трогаем.
		if attempt >= otpMaxAttempts {
			if err := s.otpRepo.DeleteByID(ctx, otp.ID); err != nil {
				return err
			}
		}
		return apperr.ErrOTPInvalid
	}
	return nil
}

func (s *AuthService) createSession(ctx context.Context, email string, user *entity.User) (string, error) {
	token, err := generateToken()
	if err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}

	tokenHash := HashSHA256(token)
	expiresAt := time.Now().Add(sessionTTL)

	if _, err := s.sessionRepo.Create(ctx, user.ID, tokenHash, expiresAt); err != nil {
		logger.Ctx(ctx, s.log).Error("failed to create session", zap.String("email", email), zap.Error(err))
		return "", fmt.Errorf("create session: %w", err)
	}

	logger.Ctx(ctx, s.log).Info("session created successfully", zap.String("email", email), zap.String("user_id", user.ID.String()))
	return token, nil
}

func (s *AuthService) Logout(ctx context.Context, sessionToken string) error {
	logger.Ctx(ctx, s.log).Info("user logout")

	tokenHash := HashSHA256(sessionToken)
	sess, err := s.sessionRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		return nil
	}
	return s.sessionRepo.DeleteByID(ctx, sess.ID)
}

func (s *AuthService) ValidateSession(ctx context.Context, sessionToken string) (*entity.Session, error) {
	tokenHash := HashSHA256(sessionToken)
	sess, err := s.sessionRepo.FindByTokenHash(ctx, tokenHash)
	if errors.Is(err, apperr.ErrNotFound) {
		logger.Ctx(ctx, s.log).Debug("session validation failed: not found")
		return nil, apperr.ErrSessionExpired
	}
	if err != nil {
		return nil, err
	}

	if time.Now().After(sess.ExpiresAt) {
		logger.Ctx(ctx, s.log).Debug("session validation failed: expired", zap.String("user_id", sess.UserID.String()))
		return nil, apperr.ErrSessionExpired
	}

	// Продление — вне запроса и не чаще раза в sessionRefreshEvery: скользящему окну в
	// 30 дней точность до запроса не нужна, а UPDATE с коммитом на каждом обращении
	// панели — это запись в WAL в горячем пути авторизации.
	if time.Until(sess.ExpiresAt) < sessionTTL-sessionRefreshEvery {
		go func() {
			if err := s.sessionRepo.UpdateExpiry(context.Background(), sess.ID, time.Now().Add(sessionTTL)); err != nil {
				logger.Ctx(ctx, s.log).Warn("update session expiry failed", zap.Error(err))
			}
		}()
	}

	return sess, nil
}

// ── helpers ────────────────────────────────────────────────────────────────

func HashSHA256(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func generateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
