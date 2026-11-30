package signal

import (
	"context"
	"encoding/json"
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

// spyDeliverer — фейк DeliveryScheduler: запоминает, по какому устройству dispatch
// превратился в заявку на доставку.
type spyDeliverer struct{ delivered []uuid.UUID }

func (s *spyDeliverer) ScheduleDelivery(_ context.Context, deviceID uuid.UUID) {
	s.delivered = append(s.delivered, deviceID)
}

// spyDevicePusher — фейк DeviceConfigPusher: запоминает, за каким устройством пришёл config.
type spyDevicePusher struct{ pushed []uuid.UUID }

func (s *spyDevicePusher) PushConfig(_ context.Context, deviceID uuid.UUID) {
	s.pushed = append(s.pushed, deviceID)
}

func TestRouter_RoutesKickAndReconnect(t *testing.T) {
	hub, sender, sms, devices := &spyHub{}, &spyReconnector{}, &spyDeliverer{}, &spyDevicePusher{}
	r := NewRouter(RouterDeps{Hub: hub, Sender: sender, Deliveries: sms, Devices: devices, Log: zap.NewNop()})
	deviceID := uuid.New()

	send := func(kind string) {
		payload, _ := json.Marshal(postgres.SignalPayload{Kind: kind, DeviceID: deviceID})
		r.Handle(context.Background(), payload)
	}
	send(service.SignalKick)
	send(service.SignalReconnect)
	send(service.SignalDispatch)
	send(service.SignalConfig)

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

	payload, _ := json.Marshal(postgres.SignalPayload{Kind: "no-such-kind", DeviceID: uuid.New()})
	r.Handle(context.Background(), payload)

	if len(hub.kicked) != 0 || len(sender.reconnected) != 0 {
		t.Fatal("unknown kind must route nowhere")
	}
}

func TestRouter_SkipsInvalidPayload(t *testing.T) {
	hub := &spyHub{}
	r := NewRouter(RouterDeps{Hub: hub, Sender: &spyReconnector{}, Deliveries: &spyDeliverer{}, Devices: &spyDevicePusher{}, Log: zap.NewNop()})

	r.Handle(context.Background(), []byte("not json"))

	if len(hub.kicked) != 0 {
		t.Fatal("invalid payload must not route anywhere")
	}
}
