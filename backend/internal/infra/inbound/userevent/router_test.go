package userevent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyBus struct {
	published []struct {
		userID uuid.UUID
		kind   string
	}
}

func (s *spyBus) Publish(userID uuid.UUID, kind string) {
	s.published = append(s.published, struct {
		userID uuid.UUID
		kind   string
	}{userID, kind})
}

func TestRouter_PublishesParsedPayload(t *testing.T) {
	bus := &spyBus{}
	r := NewRouter(bus, zap.NewNop())
	userID := uuid.New()
	payload, _ := json.Marshal(postgres.UserEventPayload{Kind: "sms", UserID: userID})

	r.Handle(context.Background(), payload)

	if len(bus.published) != 1 || bus.published[0].userID != userID || bus.published[0].kind != "sms" {
		t.Fatalf("got %+v", bus.published)
	}
}

func TestRouter_SkipsInvalidPayload(t *testing.T) {
	bus := &spyBus{}
	r := NewRouter(bus, zap.NewNop())

	r.Handle(context.Background(), []byte("not json"))

	if len(bus.published) != 0 {
		t.Fatal("invalid payload must not publish")
	}
}
