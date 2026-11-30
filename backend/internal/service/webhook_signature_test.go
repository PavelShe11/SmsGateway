package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// В service/webhook_crypto_test.go заменить только прежний тест
// TestSignWebhookPayload_CoversHeaders; тесты вывода credentials сохранить.
func TestSignWebhookPayload_CoversTimestampAndExactPacketBytes(t *testing.T) {
	secret := "whsec_test"
	ts := "1793534760"
	body := []byte(`{"entities":[{"type":"sms","entity_id":"e","events":[{"delivery_id":"d","event":"sms:status","create_at":"2026-11-01T12:00:00Z","payload":{}}]}]}`)
	base := SignWebhookPayload(secret, ts, body)
	for name, signature := range map[string]string{
		"entity_id":   SignWebhookPayload(secret, ts, bytes.ReplaceAll(body, []byte(`"entity_id":"e"`), []byte(`"entity_id":"other"`))),
		"create_at":   SignWebhookPayload(secret, ts, bytes.ReplaceAll(body, []byte("12:00:00Z"), []byte("12:00:01Z"))),
		"payload":     SignWebhookPayload(secret, ts, bytes.ReplaceAll(body, []byte(`"payload":{}`), []byte(`"payload":{"error":"changed"}`))),
		"timestamp":   SignWebhookPayload(secret, "1793534761", body),
		"secret":      SignWebhookPayload("whsec_other", ts, body),
		"event":       SignWebhookPayload(secret, ts, bytes.ReplaceAll(body, []byte("sms:status"), []byte("sms:deleted"))),
		"delivery_id": SignWebhookPayload(secret, ts, bytes.ReplaceAll(body, []byte(`"delivery_id":"d"`), []byte(`"delivery_id":"other"`))),
		"whitespace":  SignWebhookPayload(secret, ts, append(append([]byte(nil), body...), ' ')),
	} {
		if signature == base {
			t.Fatal("signature does not cover " + name)
		}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if base != want {
		t.Fatal("packet signature formula mismatch")
	}
}
