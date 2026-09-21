package ws

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeHeartbeatDeviceService struct {
	calledWith  uuid.UUID
	staleOwners []uuid.UUID // Task 5: настраивается тестом, по умолчанию nil
}

func (f *fakeHeartbeatDeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) ([]uuid.UUID, error) {
	f.calledWith = deviceID
	return f.staleOwners, nil
}

// fakeSmsDispatcherForHeartbeat — свой мини-фейк в пакете ws: пакет ws не видит
// fakeSmsDispatcher из пакета handler.
type fakeSmsDispatcherForHeartbeat struct {
	dispatchedFor []uuid.UUID
}

func (f *fakeSmsDispatcherForHeartbeat) DispatchForUser(ctx context.Context, userID uuid.UUID) {
	f.dispatchedFor = append(f.dispatchedFor, userID)
}

func TestWsRouter_HandleHeartbeat_CallsDeviceService(t *testing.T) {
	svc := &fakeHeartbeatDeviceService{}
	r := &Router{deviceSvc: svc, log: zap.NewNop()}

	deviceID := uuid.New()
	data, _ := json.Marshal(map[string]any{"battery": 80, "is_charging": true})

	r.handleHeartbeat(context.Background(), deviceID, data)

	if svc.calledWith != deviceID {
		t.Fatalf("expected UpdateHeartbeat called for %s", deviceID)
	}
}

// Триггер 6b (docs/sms-dispatch-design.md §5): каждый бывший владелец, который
// UpdateHeartbeat вернул в staleOwners, должен получить DispatchForUser.
func TestWsRouter_HandleHeartbeat_DispatchesForStaleOwners(t *testing.T) {
	staleOwner := uuid.New()
	svc := &fakeHeartbeatDeviceService{staleOwners: []uuid.UUID{staleOwner}}
	dispatcher := &fakeSmsDispatcherForHeartbeat{}
	r := &Router{deviceSvc: svc, smsSvc: dispatcher, log: zap.NewNop()}

	data, _ := json.Marshal(map[string]any{"battery": 80, "is_charging": true})
	r.handleHeartbeat(context.Background(), uuid.New(), data)

	if len(dispatcher.dispatchedFor) != 1 || dispatcher.dispatchedFor[0] != staleOwner {
		t.Fatalf("expected DispatchForUser called for %s, got %v", staleOwner, dispatcher.dispatchedFor)
	}
}
