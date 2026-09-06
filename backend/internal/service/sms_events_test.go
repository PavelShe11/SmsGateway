package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyEventPublisher struct {
	published []struct {
		kind   string
		userID uuid.UUID
	}
}

func (s *spyEventPublisher) Publish(_ context.Context, kind string, userID uuid.UUID) error {
	s.published = append(s.published, struct {
		kind   string
		userID uuid.UUID
	}{kind, userID})
	return nil
}

func (s *spyEventPublisher) PublishWithData(_ context.Context, kind string, userID uuid.UUID, _ string) error {
	s.published = append(s.published, struct {
		kind   string
		userID uuid.UUID
	}{kind, userID})
	return nil
}

type fakeSmsRepoForDelete struct {
	SmsRepository
	err error
}

func (f *fakeSmsRepoForDelete) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return f.err
}

func TestDelete_PublishesSmsEventOnSuccess(t *testing.T) {
	events := &spyEventPublisher{}
	svc := NewSmsService(&fakeSmsRepoForDelete{}, nil, nil, nil, nil, nil, nil, events, zap.NewNop())
	userID := uuid.New()

	if err := svc.Delete(context.Background(), uuid.New(), userID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events.published) != 1 || events.published[0].kind != EventSms || events.published[0].userID != userID {
		t.Fatalf("got %+v", events.published)
	}
}

func TestDelete_DoesNotPublishOnRepoError(t *testing.T) {
	events := &spyEventPublisher{}
	svc := NewSmsService(&fakeSmsRepoForDelete{err: errors.New("db down")}, nil, nil, nil, nil, nil, nil, events, zap.NewNop())

	if err := svc.Delete(context.Background(), uuid.New(), uuid.New()); err == nil {
		t.Fatal("expected error to propagate")
	}
	if len(events.published) != 0 {
		t.Fatal("failed delete must not publish an event")
	}
}

type fakeSmsRepoForBatch struct {
	SmsRepository
}

func (f *fakeSmsRepoForBatch) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []IncomingItem) error {
	return nil
}

func TestCreateIncomingBatch_PublishesOnceRegardlessOfItemCount(t *testing.T) {
	events := &spyEventPublisher{}
	svc := NewSmsService(&fakeSmsRepoForBatch{}, nil, nil, nil, nil, nil, nil, events, zap.NewNop())
	userID := uuid.New()
	items := make([]IncomingItem, 50)

	if err := svc.CreateIncomingBatch(context.Background(), userID, uuid.New(), items); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events.published) != 1 {
		t.Fatalf("got %d events, want exactly 1 for the whole batch", len(events.published))
	}
}
