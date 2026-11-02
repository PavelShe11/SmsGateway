package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"testing"
)

func TestReceiveValidatesAndPersistsPacket(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "received")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := &receiver{file: f, secrets: map[string]string{"hook": "secret"}, seen: map[string]bool{}}
	send := func(body string) int {
		req := httptest.NewRequest("POST", "/delay/0s", bytes.NewBufferString(body))
		req.Header.Set("X-Webhook-Id", "hook")
		req.Header.Set("X-Webhook-Timestamp", "123")
		mac := hmac.New(sha256.New, []byte("secret"))
		mac.Write([]byte("123." + body))
		req.Header.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		out := httptest.NewRecorder()
		s.receive(out, req)
		return out.Code
	}
	valid := `{"entities":[{"type":"sms","entity_id":"id","events":[{"delivery_id":"delivery","event":"sms:created","create_at":"2026-01-01T00:00:00Z","payload":{"id":"id"}}]}]}`
	invalid := `{"entities":[{"type":"sms","entity_id":"id","events":[{"delivery_id":"delivery","event":"sms:created","create_at":"2026-01-01T00:00:00Z","payload":{"message":"private"}}]}]}`
	if code := send(valid); code != 204 {
		t.Fatalf("valid packet: %d", code)
	}
	if code := send(valid); code != 204 {
		t.Fatalf("duplicate packet: %d", code)
	}
	if code := send(invalid); code != 400 {
		t.Fatalf("private payload: %d", code)
	}
	if s.requests != 2 || s.unique != 1 || s.duplicates != 1 || s.invalid != 1 {
		t.Fatalf("unexpected stats: %+v", s)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil || bytes.Count(data, []byte("\n")) != 2 {
		t.Fatalf("persisted records: %q, %v", data, err)
	}
}
