package webhook

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.5", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", // метаданные облака — главный приз при SSRF
		"100.64.0.1",      // CGNAT, единственный диапазон вне stdlib
		"0.0.0.0", "::1", "fc00::1", "fe80::1",
	}
	for _, s := range blocked {
		if !isBlockedIP(net.ParseIP(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111"} {
		if isBlockedIP(net.ParseIP(s)) {
			t.Errorf("%s must be allowed", s)
		}
	}
}

// Проверка стоит в Dialer.Control, то есть срабатывает на адресе, к которому
// идёт connect. Тест это и подтверждает: сервер жив и ответил бы, но запрос
// до него не доходит.
func TestNewClient_BlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if _, err := NewClient(false).Get(srv.URL); err == nil {
		t.Fatal("request to loopback must be refused by the guard")
	}
	resp, err := NewClient(true).Get(srv.URL)
	if err != nil {
		t.Fatalf("with allowPrivate=true the same request must go through: %v", err)
	}
	resp.Body.Close()
}

// Редирект не ходим: иначе публичный URL, отвечающий 302 на приватный адрес,
// обошёл бы гард — новый connect гард уже не увидел бы в рамках того же запроса.
func TestNewClient_DoesNotFollowRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, &http.Request{}, "http://10.0.0.5/internal", http.StatusFound)
	}))
	defer srv.Close()

	resp, err := NewClient(true).Get(srv.URL)
	if err != nil {
		t.Fatalf("redirect must be returned as a response, not an error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("want 302 returned as-is, got %d", resp.StatusCode)
	}
}
