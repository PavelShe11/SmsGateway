package service

import (
	"context"
	"testing"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeSessionRepoForValidate struct {
	SessionRepository
	sess    *entity.Session
	updated chan time.Time
}

func (f *fakeSessionRepoForValidate) FindByTokenHash(context.Context, string) (*entity.Session, error) {
	return f.sess, nil
}

func (f *fakeSessionRepoForValidate) UpdateExpiry(_ context.Context, _ uuid.UUID, expiresAt time.Time) error {
	f.updated <- expiresAt
	return nil
}

func TestValidateSession_RefreshesExpiryOnlyWhenStale(t *testing.T) {
	for name, tc := range map[string]struct {
		remaining   time.Duration
		wantRefresh bool
	}{
		"fresh": {sessionTTL - time.Minute, false},
		"stale": {sessionTTL - 2*sessionRefreshEvery, true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &fakeSessionRepoForValidate{
				sess:    &entity.Session{ID: uuid.New(), UserID: uuid.New(), ExpiresAt: time.Now().Add(tc.remaining)},
				updated: make(chan time.Time, 1),
			}
			svc := NewAuthService(nil, nil, repo, nil, zap.NewNop())

			if _, err := svc.ValidateSession(context.Background(), "token"); err != nil {
				t.Fatalf("ValidateSession: %v", err)
			}

			select {
			case got := <-repo.updated:
				if !tc.wantRefresh {
					t.Fatalf("unexpected refresh to %v", got)
				}
				if time.Until(got) < sessionTTL-time.Minute {
					t.Fatalf("refreshed to %v, want ~now+%v", got, sessionTTL)
				}
			case <-time.After(200 * time.Millisecond):
				if tc.wantRefresh {
					t.Fatal("expiry was not refreshed")
				}
			}
		})
	}
}
