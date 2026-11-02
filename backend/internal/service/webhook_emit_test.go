package service

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyEnqueuer struct {
	sms []struct {
		event string
		id    uuid.UUID
	}
	device []struct {
		event string
		id    uuid.UUID
	}
}

func (s *spyEnqueuer) EnqueueSms(_ context.Context, _ uuid.UUID, event string, sms *entity.Sms) error {
	s.sms = append(s.sms, struct {
		event string
		id    uuid.UUID
	}{event, sms.ID})
	return nil
}

func (s *spyEnqueuer) EnqueueDevice(_ context.Context, _ uuid.UUID, event string, d *entity.Device) error {
	s.device = append(s.device, struct {
		event string
		id    uuid.UUID
	}{event, d.ID})
	return nil
}

// enqueuerSmsRepo — минимальный SmsRepository с in-memory хранилищем: два теста ниже
// реально читают/удаляют/создают записи (Delete снимает снимок ДО удаления,
// CreateIncomingBatch отдаёт созданные записи наружу), а не обрываются раньше, как
// фейки в sms_events_test.go.
type enqueuerSmsRepo struct {
	SmsRepository
	byID map[uuid.UUID]*entity.Sms
}

func newEnqueuerSmsRepo() *enqueuerSmsRepo {
	return &enqueuerSmsRepo{byID: map[uuid.UUID]*entity.Sms{}}
}

func (r *enqueuerSmsRepo) seedOutgoing(t *testing.T, status entity.SmsStatus) *entity.Sms {
	t.Helper()
	sms := &entity.Sms{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		Direction: entity.SmsDirectionOutgoing,
		Status:    status,
	}
	r.byID[sms.ID] = sms
	return sms
}

func (r *enqueuerSmsRepo) FindByID(_ context.Context, id, _ uuid.UUID) (*entity.Sms, error) {
	sms, ok := r.byID[id]
	if !ok {
		return nil, apperr.ErrSmsNotFound
	}
	return sms, nil
}

func (r *enqueuerSmsRepo) Delete(_ context.Context, id, _ uuid.UUID) error {
	delete(r.byID, id)
	return nil
}

func (r *enqueuerSmsRepo) CreateIncomingBatch(_ context.Context, userID, _ uuid.UUID, items []IncomingItem) ([]*entity.Sms, error) {
	created := make([]*entity.Sms, len(items))
	for i, item := range items {
		sms := &entity.Sms{
			ID:                       uuid.New(),
			UserID:                   userID,
			Direction:                entity.SmsDirectionIncoming,
			Status:                   entity.SmsStatusReceived,
			CorrespondentPhoneNumber: item.Phone,
			Message:                  item.Message,
		}
		r.byID[sms.ID] = sms
		created[i] = sms
	}
	return created, nil
}

// newSmsServiceWithEnqueuer — хелпер по образцу sms_events_test.go: собирает SmsService
// с минимально достаточным фейковым репозиторием и заданным WebhookEnqueuer, остальные
// зависимости этим двум тестам не нужны.
func newSmsServiceWithEnqueuer(t *testing.T, enq WebhookEnqueuer) (*SmsService, *enqueuerSmsRepo) {
	t.Helper()
	repo := newEnqueuerSmsRepo()
	svc := NewSmsService(passTx{}, repo, nil, nil, nil, enq, nil, zap.NewNop())
	return svc, repo
}

// Тело sms:deleted — единственное, которое нельзя восстановить дозапросом, и
// снимок обязан быть взят ДО удаления строки.
func TestSmsService_Delete_EmitsSnapshotBeforeRemoval(t *testing.T) {
	spy := &spyEnqueuer{}
	svc, repo := newSmsServiceWithEnqueuer(t, spy)
	sms := repo.seedOutgoing(t, entity.SmsStatusDelivered)

	if err := svc.Delete(context.Background(), sms.ID, sms.UserID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(spy.sms) != 1 || spy.sms[0].event != WebhookEventSmsDeleted {
		t.Fatalf("want one sms:deleted event, got %+v", spy.sms)
	}
	if spy.sms[0].id != sms.ID {
		t.Fatal("snapshot must carry the deleted sms, not an empty entity")
	}
}

// Пачка входящих даёт панели одно событие, а вебхукам — по одному на SMS:
// схлопывание здесь означало бы потерю сообщений.
func TestSmsService_CreateIncomingBatch_EmitsPerMessage(t *testing.T) {
	spy := &spyEnqueuer{}
	svc, _ := newSmsServiceWithEnqueuer(t, spy)

	items := []IncomingItem{{Phone: "+79000000001", Message: "a"}, {Phone: "+79000000002", Message: "b"}}
	if err := svc.CreateIncomingBatch(context.Background(), uuid.New(), uuid.New(), items); err != nil {
		t.Fatalf("batch: %v", err)
	}
	if len(spy.sms) != len(items) {
		t.Fatalf("want %d sms:received events, got %d", len(items), len(spy.sms))
	}
}

func (r *enqueuerSmsRepo) LockForWebhook(ctx context.Context, id, user uuid.UUID) error {
	_, err := r.FindByID(ctx, id, user)
	return err
}
func (*spyEnqueuer) EnqueueDeviceInfoIfChanged(context.Context, uuid.UUID, *entity.Device, *entity.Device) error {
	return nil
}
