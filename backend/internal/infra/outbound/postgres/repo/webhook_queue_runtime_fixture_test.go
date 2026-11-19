package repo

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"time"
)

func (f *whFixture) queue() *service.WebhookDeliveryService {
	return service.NewWebhookDeliveryService(f.tx, NewWebhookPacketRepo(postgres.NewTxDB(f.db)))
}
func (f *whFixture) claim() []entity.WebhookDelivery {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := f.queue().Claim(ctx, 20)
	if err != nil {
		f.t.Fatal(err)
	}
	return rows
}
func (f *whFixture) complete(rows []entity.WebhookDelivery, success bool, delay time.Duration) {
	f.t.Helper()
	status := int32(503)
	if success {
		status = 204
	}
	results := make([]entity.WebhookDeliveryResult, 0, len(rows))
	for _, d := range rows {
		results = append(results, entity.WebhookDeliveryResult{Delivery: d, Success: success, Status: &status, RetryIn: delay})
	}
	if err := f.queue().Complete(context.Background(), results); err != nil {
		f.t.Fatal(err)
	}
}
