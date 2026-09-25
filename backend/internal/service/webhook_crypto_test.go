package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

var (
	testSigningKey = []byte("test-signing-key")
	testUserID     = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testURL        = "https://api.example.com/hooks/sms"
)

// Детерминированность — то, на что опирается обещание «пересоздал вебхук на тот
// же URL, конфиг приёмника трогать не надо».
func TestWebhookCredentials_AreDeterministic(t *testing.T) {
	if got, want := WebhookVerificationToken(testSigningKey, testUserID, testURL),
		WebhookVerificationToken(testSigningKey, testUserID, testURL); got != want {
		t.Fatalf("token must be stable, got %q and %q", got, want)
	}
	if got, want := WebhookSigningSecret(testSigningKey, testUserID, testURL),
		WebhookSigningSecret(testSigningKey, testUserID, testURL); got != want {
		t.Fatalf("secret must be stable, got %q and %q", got, want)
	}
}

// Пользователь выкладывает токен в открытый доступ по своему URL. Совпадай он с
// секретом хоть частично — публикация токена раскрывала бы подпись.
func TestWebhookCredentials_TokenDoesNotRevealSecret(t *testing.T) {
	token := WebhookVerificationToken(testSigningKey, testUserID, testURL)
	secret := WebhookSigningSecret(testSigningKey, testUserID, testURL)
	if strings.Contains(secret, token) || strings.Contains(token, strings.TrimPrefix(secret, "whsec_")) {
		t.Fatal("token and secret must not share material")
	}
}

func TestWebhookCredentials_DifferByUserAndURL(t *testing.T) {
	other := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	if WebhookVerificationToken(testSigningKey, testUserID, testURL) ==
		WebhookVerificationToken(testSigningKey, other, testURL) {
		t.Fatal("token must depend on user_id")
	}
	if WebhookVerificationToken(testSigningKey, testUserID, testURL) ==
		WebhookVerificationToken(testSigningKey, testUserID, testURL+"/other") {
		t.Fatal("token must depend on url")
	}
}

// Заголовки входят в подпись именно затем, чтобы их подмена её ломала: приёмник
// роутит по event и дедуплицирует по delivery, то есть принимает на них решения.
func TestSignWebhookPayload_CoversHeaders(t *testing.T) {
	const (
		secret = "whsec_test"
		ts     = "1790249472"
		event  = "sms:status"
		id     = "5e9a1c72-8b40-4f16-a3d9-71c2e08f4b13"
	)
	body := []byte(`{"id":"3a81f4c6"}`)
	base := SignWebhookPayload(secret, ts, event, id, body)

	for name, got := range map[string]string{
		"timestamp": SignWebhookPayload(secret, "1790249999", event, id, body),
		"event":     SignWebhookPayload(secret, ts, "sms:deleted", id, body),
		"delivery":  SignWebhookPayload(secret, ts, event, "00000000-0000-0000-0000-000000000000", body),
		"body":      SignWebhookPayload(secret, ts, event, id, []byte(`{"id":"tampered"}`)),
		"secret":    SignWebhookPayload("whsec_other", ts, event, id, body),
	} {
		if got == base {
			t.Fatalf("signature must change when %s changes", name)
		}
	}
}
