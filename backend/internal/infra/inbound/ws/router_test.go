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
	calledWith uuid.UUID
}

func (f *fakeHeartbeatDeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) error {
	f.calledWith = deviceID
	return nil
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
