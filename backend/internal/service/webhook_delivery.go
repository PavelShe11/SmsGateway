package service

import (
	"context"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
)

type WebhookDeliveryStore interface {
	Claim(context.Context, int32) ([]entity.WebhookDelivery, error)
	FinishGroup(context.Context, []entity.WebhookDeliveryResult) (bool, error)
}

type WebhookDeliveryService struct {
	tx    Transactor
	store WebhookDeliveryStore
}

func NewWebhookDeliveryService(tx Transactor, store WebhookDeliveryStore) *WebhookDeliveryService {
	return &WebhookDeliveryService{tx: tx, store: store}
}

func (s *WebhookDeliveryService) Claim(ctx context.Context, limit int32) (rows []entity.WebhookDelivery, err error) {
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		var e error
		rows, e = s.store.Claim(ctx, limit)
		return e
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *WebhookDeliveryService) Complete(ctx context.Context, results []entity.WebhookDeliveryResult) error {
	type key struct {
		Webhook uuid.UUID
		Kind    string
		Entity  uuid.UUID
	}
	groups := make(map[key][]entity.WebhookDeliveryResult)
	order := make([]key, 0)
	for _, r := range results {
		k := key{r.Delivery.WebhookID, r.Delivery.EntityType, r.Delivery.EntityID}
		if _, found := groups[k]; !found {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	var result error
	for _, k := range order {
		// Одна группа = одна транзакция результата. Между разными группами
		// атомарность не нужна; ошибка одной не должна терять успех остальных.
		err := s.tx.Do(ctx, func(ctx context.Context) error {
			_, e := s.store.FinishGroup(ctx, groups[k])
			return e
		})
		result = errors.Join(result, err)
	}
	return result
}
