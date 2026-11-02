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
