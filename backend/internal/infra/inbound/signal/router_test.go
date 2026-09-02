package signal

import (
	"context"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/service"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type spyHub struct{ kicked []uuid.UUID }

func (s *spyHub) Kick(id uuid.UUID) { s.kicked = append(s.kicked, id) }

type spyReconnector struct{ reconnected []uuid.UUID }

func (s *spyReconnector) SendReconnectCommand(id uuid.UUID) bool {
	s.reconnected = append(s.reconnected, id)
	return true
}

// spyDeliverer — фейк SmsDeliverer: запоминает, за каким устройством пришёл dispatch.
type spyDeliverer struct{ delivered []uuid.UUID }

func (s *spyDeliverer) DeliverToDevice(_ context.Context, deviceID uuid.UUID) {
	s.delivered = append(s.delivered, deviceID)
}

// spyDevicePusher — фейк DeviceConfigPusher: запоминает, за каким устройством пришёл config.
type spyDevicePusher struct{ pushed []uuid.UUID }

func (s *spyDevicePusher) PushConfig(_ context.Context, deviceID uuid.UUID) {
	s.pushed = append(s.pushed, deviceID)
}

func TestRouter_RoutesKickAndReconnect(t *testing.T) {
	hub, sender, sms, devices := &spyHub{}, &spyReconnector{}, &spyDeliverer{}, &spyDevicePusher{}
	r := NewRouter(RouterDeps{Hub: hub, Sender: sender, Sms: sms, Devices: devices, Log: zap.NewNop()})
	deviceID := uuid.New()

	r.Handle(context.Background(), postgres.SignalPayload{Kind: service.SignalKick, DeviceID: deviceID})
	r.Handle(context.Background(), postgres.SignalPayload{Kind: service.SignalReconnect, DeviceID: deviceID})
	r.Handle(context.Background(), postgres.SignalPayload{Kind: service.SignalDispatch, DeviceID: deviceID})
	r.Handle(context.Background(), postgres.SignalPayload{Kind: service.SignalConfig, DeviceID: deviceID})

	if len(hub.kicked) != 1 || hub.kicked[0] != deviceID {
		t.Fatalf("kick not routed: %v", hub.kicked)
	}
	if len(sender.reconnected) != 1 || sender.reconnected[0] != deviceID {
		t.Fatalf("reconnect not routed: %v", sender.reconnected)
	}
	if len(sms.delivered) != 1 || sms.delivered[0] != deviceID {
		t.Fatalf("dispatch not routed: %v", sms.delivered)
	}
	if len(devices.pushed) != 1 || devices.pushed[0] != deviceID {
		t.Fatalf("config not routed: %v", devices.pushed)
	}
}

// Неизвестный вид сигнала приезжает при выкатке новой версии рядом со старой —
// старый инстанс обязан его пережить, а не уронить слушателя.
func TestRouter_IgnoresUnknownKind(t *testing.T) {
	hub, sender := &spyHub{}, &spyReconnector{}
	r := NewRouter(RouterDeps{Hub: hub, Sender: sender, Log: zap.NewNop()})

	r.Handle(context.Background(), postgres.SignalPayload{Kind: "no-such-kind", DeviceID: uuid.New()})

	if len(hub.kicked) != 0 || len(sender.reconnected) != 0 {
		t.Fatal("unknown kind must route nowhere")
	}
}
