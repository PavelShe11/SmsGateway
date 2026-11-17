package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type callOrder struct{ calls []string }

func (o *callOrder) record(s string) { o.calls = append(o.calls, s) }

// Base stub for SmsService tests that do not access persistence.
type handRepo struct{ SmsRepository }

func newHandRepo() *handRepo { return &handRepo{} }

// handSender — фейковый SmsSender: считает вызовы, умеет падать всегда или на конкретной
// по счёту попытке, и, если задан order, пишет в общий журнал вместе с handRepo.
type handSender struct {
	order  *callOrder
	fail   bool
	failAt int // 0 = никогда не падает по счётчику; иначе падает РОВНО на failAt-й попытке
	calls  int
}

func (s *handSender) SendSmsTask(_ context.Context, _, _ uuid.UUID, sms *entity.Sms) error {
	s.calls++
	if s.order != nil {
		s.order.record("send:" + sms.ID.String())
	}
	if s.fail || (s.failAt != 0 && s.calls == s.failAt) {
		return errors.New("send failed")
	}
	return nil
}

func TestDeliveryPreservesReservationOnWriteFailure(t *testing.T) {
	repo := &deliveryRepoFake{list: []*entity.Sms{{ID: uuid.New()}, {ID: uuid.New()}}, reserved: true}
	sender := &handSender{fail: true}
	loc := &deliveryLocatorFake{}
	svc := NewDeliveryService(passTx{}, repo, loc, sender, zap.NewNop())
	svc.DeliverToDevice(context.Background(), uuid.New())
	if sender.calls != 1 || repo.reserveCalls != 1 || loc.closed != 1 {
		t.Fatalf("must stop FIFO and close exact generation: %d %d %d", sender.calls, repo.reserveCalls, loc.closed)
	}
}

func (*handRepo) LockForWebhook(context.Context, uuid.UUID, uuid.UUID) error { return nil }
