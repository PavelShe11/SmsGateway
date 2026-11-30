package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

// fakeOtpRepo держит один OTP и считает попытки так же, как ConsumeOtpAttempt в SQL.
type fakeOtpRepo struct {
	OtpRepository
	otp      *entity.OtpSession
	attempts int
	deleted  bool
}

func (f *fakeOtpRepo) FindLatestByUserID(context.Context, uuid.UUID) (*entity.OtpSession, error) {
	if f.deleted {
		return nil, apperr.ErrNotFound
	}
	return f.otp, nil
}

func (f *fakeOtpRepo) ConsumeAttempt(_ context.Context, _ uuid.UUID, max int) (int, error) {
	if f.attempts >= max {
		return 0, apperr.ErrNotFound
	}
	f.attempts++
	return f.attempts, nil
}

func (f *fakeOtpRepo) DeleteByID(context.Context, uuid.UUID) error {
	f.deleted = true
	return nil
}

func TestVerifyCode_BurnsOtpAfterMaxFailedAttempts(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("123456"), bcrypt.MinCost)
	repo := &fakeOtpRepo{otp: &entity.OtpSession{ID: uuid.New(), CodeHash: string(hash), ExpiresAt: time.Now().Add(time.Minute)}}
	svc := NewAuthService(stubUserRepo{}, repo, nil, nil, zap.NewNop())

	for i := 0; i < otpMaxAttempts; i++ {
		if _, err := svc.VerifyCode(ctx, "a@b.c", "000000"); !errors.Is(err, apperr.ErrOTPInvalid) {
			t.Fatalf("attempt %d: got %v, want ErrOTPInvalid", i+1, err)
		}
	}
	if !repo.deleted {
		t.Fatal("OTP must be deleted after the last failed attempt, otherwise SendCode keeps refusing a new one")
	}
	if _, err := svc.VerifyCode(ctx, "a@b.c", "123456"); !errors.Is(err, apperr.ErrOTPInvalid) {
		t.Fatalf("correct code after exhaustion: got %v, want ErrOTPInvalid", err)
	}
}
