package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type apiKeyActivityRepo struct {
	ApiKeyRepository
	mu         sync.Mutex
	key        *entity.ApiKey
	findErr    error
	calls      int
	writeErr   error
	deadline   time.Duration
	block      bool
	contextErr error
}

func (r *apiKeyActivityRepo) FindByKeyHash(context.Context, string) (*entity.ApiKey, error) {
	return r.key, r.findErr
}

func (r *apiKeyActivityRepo) UpdateLastUsedAt(ctx context.Context, id uuid.UUID) error {
	r.mu.Lock()
	r.calls++
	deadline, ok := ctx.Deadline()
	if ok {
		r.deadline = time.Until(deadline)
	}
	r.mu.Unlock()
	if r.block {
		<-ctx.Done()
		r.mu.Lock()
		r.contextErr = ctx.Err()
		r.mu.Unlock()
		return ctx.Err()
	}
	return r.writeErr
}

func (r *apiKeyActivityRepo) state() (int, time.Duration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls, r.deadline, r.contextErr
}

func TestValidateApiKey_LastUsedInterval(t *testing.T) {
	cases := []struct {
		name      string
		age       time.Duration
		empty     bool
		inactive  bool
		findErr   error
		writeErr  error
		wantErr   error
		wantCalls int
	}{
		{name: "never used", empty: true, wantCalls: 1},
		{name: "fresh", age: time.Hour},
		{name: "just before boundary", age: 4*time.Hour - time.Nanosecond},
		{name: "at boundary", age: 4 * time.Hour, wantCalls: 1},
		{name: "stale", age: 5 * time.Hour, wantCalls: 1},
		{name: "future timestamp", age: -time.Hour},
		{name: "inactive", empty: true, inactive: true, wantErr: apperr.ErrApiKeyInactive},
		{name: "unknown", findErr: apperr.ErrNotFound, wantErr: apperr.ErrNotFound},
		{name: "database unavailable", findErr: apperr.ErrDBUnavailable, wantErr: apperr.ErrDBUnavailable},
		{name: "write failed", empty: true, writeErr: errors.New("write failed"), wantCalls: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				key := &entity.ApiKey{ID: uuid.New(), IsActive: !tc.inactive}
				if !tc.empty {
					used := time.Now().Add(-tc.age)
					key.LastUsedAt = &used
				}
				r := &apiKeyActivityRepo{key: key, findErr: tc.findErr, writeErr: tc.writeErr}
				svc := NewApiKeyService(r, zap.NewNop())
				got, err := svc.ValidateApiKey(context.Background(), "token")
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				if tc.wantErr == nil && got != key {
					t.Fatal("successful validation did not return key")
				}
				synctest.Wait()
				calls, deadline, _ := r.state()
				if calls != tc.wantCalls {
					t.Fatalf("updates = %d, want %d", calls, tc.wantCalls)
				}
				if calls > 0 && deadline != 5*time.Second {
					t.Fatalf("update timeout = %v, want 5s", deadline)
				}
			})
		})
	}
}

func TestValidateApiKey_LastUsedUpdateTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &apiKeyActivityRepo{
			key:   &entity.ApiKey{ID: uuid.New(), IsActive: true},
			block: true,
		}
		svc := NewApiKeyService(r, zap.NewNop())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		// Отмена исходного запроса не отменяет фоновую запись немедленно.
		if _, err := svc.ValidateApiKey(ctx, "token"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		calls, _, contextErr := r.state()
		if calls != 1 || contextErr != nil {
			t.Fatal("background update should still be waiting")
		}
		time.Sleep(5 * time.Second)
		synctest.Wait()
		_, _, contextErr = r.state()
		if !errors.Is(contextErr, context.DeadlineExceeded) {
			t.Fatalf("background error = %v", contextErr)
		}
	})
}
