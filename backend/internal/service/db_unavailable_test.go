package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type stubApiKeyRepo struct {
	ApiKeyRepository
	err error
}

func (r stubApiKeyRepo) FindByKeyHash(context.Context, string) (*entity.ApiKey, error) {
	return nil, r.err
}

type stubSessionRepo struct {
	SessionRepository
	err error
}

func (r stubSessionRepo) FindByTokenHash(context.Context, string) (*entity.Session, error) {
	return nil, r.err
}

// stubUserRepo находит пользователя, если err == nil.
type stubUserRepo struct {
	UserRepository
	err error
}

func (r stubUserRepo) FindByEmail(context.Context, string) (*entity.User, error) {
	if r.err != nil {
		return nil, r.err
	}
	return &entity.User{ID: uuid.New()}, nil
}

type stubOtpRepo struct {
	OtpRepository
	err error
}

func (r stubOtpRepo) FindLatestByUserID(context.Context, uuid.UUID) (*entity.OtpSession, error) {
	return nil, r.err
}

type stubBindingRepo struct {
	BindingSessionRepository
	err error
}

func (r stubBindingRepo) LockUnbound(context.Context, uuid.UUID) (*entity.DeviceBindingSession, error) {
	return nil, r.err
}

// Сервис различает «не найдено» и недоступную БД: первое переводит в свою доменную ошибку,
// второе пробрасывает — иначе хендлер ответил бы 401/404 вместо 503.
func TestServices_RepoErrorsMapping(t *testing.T) {
	ctx, log := context.Background(), zap.NewNop()
	dbDown := fmt.Errorf("%w: failed to connect", apperr.ErrDBUnavailable)
	for name, tc := range map[string]struct {
		call     func(repoErr error) error
		notFound error // во что сервис превращает apperr.ErrNotFound
	}{
		"ValidateApiKey": {func(e error) error {
			_, err := NewApiKeyService(stubApiKeyRepo{err: e}, log).ValidateApiKey(ctx, "key")
			return err
		}, apperr.ErrNotFound},
		"ValidateSession": {func(e error) error {
			_, err := NewAuthService(nil, nil, stubSessionRepo{err: e}, nil, log).ValidateSession(ctx, "token")
			return err
		}, apperr.ErrSessionExpired},
		"VerifyCode/user": {func(e error) error {
			_, err := NewAuthService(stubUserRepo{err: e}, nil, nil, nil, log).VerifyCode(ctx, "a@b.c", "123456")
			return err
		}, apperr.ErrOTPInvalid},
		"VerifyCode/otp": {func(e error) error {
			_, err := NewAuthService(stubUserRepo{}, stubOtpRepo{err: e}, nil, nil, log).VerifyCode(ctx, "a@b.c", "123456")
			return err
		}, apperr.ErrOTPInvalid},
		"BindDeviceByID": {func(e error) error {
			_, _, _, err := NewDeviceService(DeviceDeps{Tx: passTx{}, BindingRepo: stubBindingRepo{err: e}, Log: log}).BindDeviceByID(ctx, uuid.New(), "phone", "")
			return err
		}, apperr.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			if err := tc.call(dbDown); !errors.Is(err, apperr.ErrDBUnavailable) {
				t.Errorf("db down: got %v, want apperr.ErrDBUnavailable", err)
			}
			if err := tc.call(apperr.ErrNotFound); !errors.Is(err, tc.notFound) {
				t.Errorf("not found: got %v, want %v", err, tc.notFound)
			}
		})
	}
}
