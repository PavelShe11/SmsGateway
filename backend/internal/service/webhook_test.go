package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type stubWebhookRepo struct {
	count     int64
	created   *entity.Webhook
	updated   *entity.Webhook
	updateErr error
}

func (s *stubWebhookRepo) FindAllByUserID(context.Context, uuid.UUID) ([]*entity.Webhook, error) {
	return nil, nil
}
func (s *stubWebhookRepo) CountByUserID(context.Context, uuid.UUID) (int64, error) {
	return s.count, nil
}
func (s *stubWebhookRepo) Create(_ context.Context, userID uuid.UUID, url string, events []string) (*entity.Webhook, error) {
	s.created = &entity.Webhook{UserID: userID, URL: url, Events: events}
	return s.created, nil
}
func (s *stubWebhookRepo) SetActive(context.Context, uuid.UUID, uuid.UUID, bool) error { return nil }
func (s *stubWebhookRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error          { return nil }

func newTestWebhookService(t *testing.T, repo WebhookRepository) *WebhookService {
	t.Helper()
	// allowPrivate=true: httptest живёт на loopback, и гард здесь не предмет теста.
	return NewWebhookService(repo, &http.Client{}, testSigningKey, zap.NewNop())
}

// Сервер, отдающий ровно тот токен, который сервис выведет для этой пары.
func serveToken(t *testing.T, svc *WebhookService, userID uuid.UUID) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("token: " + WebhookVerificationToken(testSigningKey, userID, srv.URL)))
	})
	return srv
}

func TestWebhookService_VerifyRejectsMissingToken(t *testing.T) {
	// TLS, а не NewServer: normalizeWebhookURL требует https, и plain httptest
	// URL был бы отвергнут до похода в сеть — тест проверял бы не то.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("nothing useful here"))
	}))
	defer srv.Close()
	svc := NewWebhookService(&stubWebhookRepo{}, srv.Client(), testSigningKey, zap.NewNop())

	ok, err := svc.Verify(context.Background(), testUserID, srv.URL)
	if err != nil {
		t.Fatalf("verify must not error on a wrong body: %v", err)
	}
	if ok {
		t.Fatal("verify must be false when the token is absent")
	}
}

// Create обязан проверить URL сам: между шагом 2 модалки и нажатием кнопки
// проходит произвольное время, и значение имеет только момент создания записи.
func TestWebhookService_CreateRefusesUnverifiedURL(t *testing.T) {
	repo := &stubWebhookRepo{}
	// TLS, а не NewServer: normalizeWebhookURL требует https (см. комментарий выше).
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	svc := NewWebhookService(repo, srv.Client(), testSigningKey, zap.NewNop())

	_, err := svc.Create(context.Background(), testUserID, srv.URL, []string{WebhookEventSmsCreated})
	if !errors.Is(err, apperr.ErrWebhookNotVerified) {
		t.Fatalf("want ErrWebhookNotVerified, got %v", err)
	}
	if repo.created != nil {
		t.Fatal("unverified url must not reach the repository")
	}
}

func TestWebhookService_CreateEnforcesLimitAndEvents(t *testing.T) {
	ctx := context.Background()

	full := &stubWebhookRepo{count: webhookLimit}
	svc := newTestWebhookService(t, full)
	if _, err := svc.Create(ctx, testUserID, testURL, []string{WebhookEventSmsCreated}); !errors.Is(err, apperr.ErrWebhookLimitReached) {
		t.Fatalf("want ErrWebhookLimitReached, got %v", err)
	}

	svc = newTestWebhookService(t, &stubWebhookRepo{})
	if _, err := svc.Create(ctx, testUserID, testURL, nil); !errors.Is(err, apperr.ErrWebhookNoEvents) {
		t.Fatalf("want ErrWebhookNoEvents, got %v", err)
	}
	if _, err := svc.Create(ctx, testUserID, testURL, []string{"sms:sent"}); !errors.Is(err, apperr.ErrWebhookUnknownEvent) {
		t.Fatalf("sms:sent was renamed to sms:created and must be rejected, got %v", err)
	}
}

// Нормализация нужна не для красоты: без неё "…/hook" и "…/hook#x" вывели бы
// разные токены и обошли бы UNIQUE (user_id, url).
func TestNormalizeWebhookURL(t *testing.T) {
	got, err := normalizeWebhookURL("  https://api.example.com/hook#frag  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "https://api.example.com/hook" {
		t.Fatalf("want fragment and spaces stripped, got %q", got)
	}
	for _, bad := range []string{"http://api.example.com/hook", "https://", "not a url at all", ""} {
		if _, err := normalizeWebhookURL(bad); !errors.Is(err, apperr.ErrWebhookInvalidURL) {
			t.Errorf("%q must be rejected, got %v", bad, err)
		}
	}
}

func (s *stubWebhookRepo) UpdateEvents(_ context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error) {
	s.updated = &entity.Webhook{ID: id, UserID: userID, Events: events}
	return s.updated, s.updateErr
}
func TestWebhookService_UpdateEvents(t *testing.T) {
	for _, tc := range []struct {
		name    string
		events  []string
		wantErr error
	}{
		{"missing", nil, apperr.ErrWebhookNoEvents}, {"empty", []string{}, apperr.ErrWebhookNoEvents},
		{"unknown", []string{"sms:sent"}, apperr.ErrWebhookUnknownEvent},
		{"valid", []string{WebhookEventSmsReceived, WebhookEventSmsCreated, WebhookEventSmsReceived}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubWebhookRepo{}
			svc := NewWebhookService(repo, nil, testSigningKey, zap.NewNop())
			id := uuid.New()
			got, err := svc.UpdateEvents(context.Background(), id, testUserID, tc.events)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error=%v want=%v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				if repo.updated != nil {
					t.Fatal("invalid events reached repo")
				}
				return
			}
			if got.ID != id || got.UserID != testUserID || !reflect.DeepEqual(got.Events, []string{WebhookEventSmsReceived, WebhookEventSmsCreated}) {
				t.Fatalf("update=%+v", got)
			}
		})
	}
	repo := &stubWebhookRepo{updateErr: errors.New("repository failed")}
	svc := newTestWebhookService(t, repo)
	if _, err := svc.UpdateEvents(context.Background(), uuid.New(), testUserID, []string{WebhookEventSmsReceived}); !errors.Is(err, repo.updateErr) {
		t.Fatalf("error=%v", err)
	}
}
func TestWebhookService_CreateNormalizesDuplicateEvents(t *testing.T) {
	repo := &stubWebhookRepo{}
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(WebhookVerificationToken(testSigningKey, testUserID, srv.URL)))
	}))
	defer srv.Close()
	svc := NewWebhookService(repo, srv.Client(), testSigningKey, zap.NewNop())
	got, err := svc.Create(context.Background(), testUserID, srv.URL, []string{WebhookEventSmsReceived, WebhookEventSmsCreated, WebhookEventSmsReceived})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Events, []string{WebhookEventSmsReceived, WebhookEventSmsCreated}) {
		t.Fatalf("events=%v", got.Events)
	}
}
