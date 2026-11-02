package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type event struct {
	ID       string          `json:"delivery_id"`
	Event    string          `json:"event"`
	CreateAt time.Time       `json:"create_at"`
	Payload  json.RawMessage `json:"payload"`
}
type group struct {
	Type   string  `json:"type"`
	ID     string  `json:"entity_id"`
	Events []event `json:"events"`
}
type packet struct {
	Entities []group `json:"entities"`
}
type record struct {
	Webhook string `json:"webhook"`
	Packet  packet `json:"packet"`
}

func eventPriority(e string) int {
	switch e {
	case "sms:created", "sms:received", "device:register":
		return 1
	case "sms:status", "device:info_updated":
		return 2
	case "sms:deleted", "device:deleted":
		return 3
	default:
		return 0
	}
}

type receiver struct {
	mu                                    sync.Mutex
	secrets                               map[string]string
	seen                                  map[string]bool
	file                                  *os.File
	requests, unique, duplicates, invalid int64
}

func (s *receiver) reset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	raw, err := os.ReadFile("/data/secrets.json")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	secrets := map[string]string{}
	if err = json.Unmarshal(raw, &secrets); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.file.Truncate(0); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if _, err = s.file.Seek(0, 0); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	s.secrets = secrets
	s.seen = map[string]bool{}
	s.requests = 0
	s.unique = 0
	s.duplicates = 0
	s.invalid = 0
	w.WriteHeader(204)
}
func (s *receiver) stats(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int64{"requests": s.requests, "unique_events": s.unique, "duplicates": s.duplicates, "invalid": s.invalid})
}
func (s *receiver) receive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	delay, err := time.ParseDuration(strings.TrimPrefix(r.URL.Path, "/delay/"))
	if err != nil {
		http.Error(w, "bad delay", 400)
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read failed", 400)
		return
	}
	id := r.Header.Get("X-Webhook-Id")
	ts := r.Header.Get("X-Webhook-Timestamp")
	s.mu.Lock()
	secret, found := s.secrets[id]
	s.mu.Unlock()
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(raw)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	body := packet{}
	valid := found && hmac.Equal([]byte(expected), []byte(r.Header.Get("X-Webhook-Signature"))) && json.Unmarshal(raw, &body) == nil
	count := 0
	for _, g := range body.Entities {
		if g.ID == "" || (g.Type != "sms" && g.Type != "device") || len(g.Events) == 0 {
			valid = false
		}
		for i, e := range g.Events {
			count++
			if eventPriority(e.Event) == 0 || !strings.HasPrefix(e.Event, g.Type+":") {
				valid = false
			}
			if i > 0 {
				prev := g.Events[i-1]
				if e.CreateAt.Before(prev.CreateAt) || (e.CreateAt.Equal(prev.CreateAt) && eventPriority(e.Event) < eventPriority(prev.Event)) {
					valid = false
				}
			}
			if e.ID == "" || e.Event == "" || e.CreateAt.IsZero() {
				valid = false
			}
			if g.Type == "sms" {
				fields := map[string]json.RawMessage{}
				if json.Unmarshal(e.Payload, &fields) != nil {
					valid = false
				}
				if _, ok := fields["message"]; ok {
					valid = false
				}
				if _, ok := fields["correspondent_phone_number"]; ok {
					valid = false
				}
			}
		}
	}
	if count < 1 {
		valid = false
	}
	if !valid {
		s.mu.Lock()
		s.invalid++
		s.mu.Unlock()
		http.Error(w, "bad packet or signature", 400)
		return
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		return
	case <-timer.C:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Сначала надёжно сохраняется весь пакет, затем подтверждается HTTP.
	encoded, err := json.Marshal(record{id, body})
	if err != nil {
		http.Error(w, "encode failed", 500)
		return
	}
	if _, err = s.file.Write(append(encoded, '\n')); err != nil {
		http.Error(w, "write failed", 500)
		return
	}
	if err = s.file.Sync(); err != nil {
		http.Error(w, "sync failed", 500)
		return
	}
	s.requests++
	for _, g := range body.Entities {
		for _, e := range g.Events {
			key := id + "/" + e.ID
			if s.seen[key] {
				s.duplicates++
			} else {
				s.seen[key] = true
				s.unique++
			}
		}
	}
	w.WriteHeader(204)
}
func main() {
	file, err := os.OpenFile("/data/received.jsonl", os.O_CREATE|os.O_RDWR|os.O_APPEND, 0600)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	s := &receiver{file: file, secrets: map[string]string{}, seen: map[string]bool{}}
	http.HandleFunc("/reset", s.reset)
	http.HandleFunc("/stats", s.stats)
	http.HandleFunc("/delay/", s.receive)
	fmt.Println("webhook load receiver :8080; reset before each run")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
