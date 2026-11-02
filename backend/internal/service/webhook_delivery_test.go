package service

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"testing"
)

type whQueueTx struct{ calls int }

func (tx *whQueueTx) Do(ctx context.Context, fn func(context.Context) error) error {
	tx.calls++
	return fn(context.WithValue(ctx, whTxKey{}, true))
}

type whQueueStore struct {
	rows         []entity.WebhookDelivery
	claimErr     error
	failedEntity uuid.UUID
	finished     [][]entity.WebhookDeliveryResult
}

func (s *whQueueStore) Claim(ctx context.Context, _ int32) ([]entity.WebhookDelivery, error) {
	if ctx.Value(whTxKey{}) != true {
		return nil, errors.New("missing transaction")
	}
	return s.rows, s.claimErr
}
func (s *whQueueStore) FinishGroup(ctx context.Context, rows []entity.WebhookDeliveryResult) (bool, error) {
	if ctx.Value(whTxKey{}) != true {
		return false, errors.New("missing transaction")
	}
	s.finished = append(s.finished, rows)
	if rows[0].Delivery.EntityID == s.failedEntity {
		return false, errors.New("save failed")
	}
	return true, nil
}
func TestWebhookDeliveryService_ClaimErrorReturnsNoPartialWork(t *testing.T) {
	cause := errors.New("db failed")
	tx := &whQueueTx{}
	store := &whQueueStore{rows: []entity.WebhookDelivery{{ID: uuid.New()}}, claimErr: cause}
	rows, err := NewWebhookDeliveryService(tx, store).Claim(context.Background(), 20)
	if !errors.Is(err, cause) || len(rows) != 0 || tx.calls != 1 {
		t.Fatal("claim leaked partial result or escaped transaction")
	}
}
func TestWebhookDeliveryService_GroupFailureDoesNotLoseOtherResults(t *testing.T) {
	hook, a, b := uuid.New(), uuid.New(), uuid.New()
	tx := &whQueueTx{}
	store := &whQueueStore{failedEntity: a}
	rows := []entity.WebhookDeliveryResult{
		{Delivery: entity.WebhookDelivery{WebhookID: hook, EntityType: "sms", EntityID: a}},
		{Delivery: entity.WebhookDelivery{WebhookID: hook, EntityType: "sms", EntityID: b}},
		{Delivery: entity.WebhookDelivery{WebhookID: hook, EntityType: "sms", EntityID: b}},
	}
	err := NewWebhookDeliveryService(tx, store).Complete(context.Background(), rows)
	if err == nil || tx.calls != 2 || len(store.finished) != 2 || len(store.finished[1]) != 2 {
		t.Fatal("independent group lost or transaction boundary wrong")
	}
}
