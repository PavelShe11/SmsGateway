package repo

import (
	"context"
	"encoding/json"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"testing"
	"time"
)

func whPtr[T any](v T) *T { return &v }
func deviceProjectionFixture() *entity.Device {
	sim := uuid.New()
	return &entity.Device{ID: uuid.New(), Name: "gateway", ShortID: "ABC123", DefaultSimID: &sim,
		AgentVersion: whPtr("1.0"), AndroidVersion: whPtr("14"), SimList: []entity.SimInfo{
			{ID: sim.String(), Slot: 0, Operator: "one", CarrierID: whPtr(int32(1)), PhoneNumber: whPtr("+70000000001")},
			{ID: uuid.NewString(), Slot: 1, Operator: "two"},
		}}
}
func TestWebhookDevice_OnlyAllowedChangesGenerateInfoUpdated(t *testing.T) {
	cases := []struct {
		name   string
		want   bool
		change func(*entity.Device)
	}{
		{"name", true, func(d *entity.Device) { d.Name = "renamed" }},
		{"short_id", true, func(d *entity.Device) { d.ShortID = "DEF456" }},
		{"default_sim", true, func(d *entity.Device) { d.DefaultSimID = nil }},
		{"agent_version", true, func(d *entity.Device) { d.AgentVersion = whPtr("2.0") }},
		{"android_version", true, func(d *entity.Device) { d.AndroidVersion = whPtr("15") }},
		{"sim_added", true, func(d *entity.Device) { d.SimList = append(d.SimList, entity.SimInfo{ID: uuid.NewString(), Slot: 2}) }},
		{"sim_removed", true, func(d *entity.Device) { d.SimList = d.SimList[:1] }},
		{"sim_slot", true, func(d *entity.Device) { d.SimList[0].Slot = 3 }},
		{"sim_operator", true, func(d *entity.Device) { d.SimList[0].Operator = "changed" }},
		{"sim_carrier", true, func(d *entity.Device) { d.SimList[0].CarrierID = whPtr(int32(2)) }},
		{"sim_phone", true, func(d *entity.Device) { d.SimList[0].PhoneNumber = whPtr("+70000000002") }},
		{"battery", false, func(d *entity.Device) { d.Battery = 90 }},
		{"charging", false, func(d *entity.Device) { d.IsCharging = true }},
		{"online", false, func(d *entity.Device) { d.IsOnline = true }},
		{"active", false, func(d *entity.Device) { d.IsActive = true }},
		{"queue", false, func(d *entity.Device) { d.Queue = 100 }},
		{"backlog", false, func(d *entity.Device) { d.Backlog = 100 }},
		{"capacity", false, func(d *entity.Device) { d.QueueCapacity = 100 }},
		{"weight", false, func(d *entity.Device) { d.BalancerWeight = 50 }},
		{"last_online", false, func(d *entity.Device) { d.LastOnlineAt = whPtr(time.Now()) }},
		{"android_id", false, func(d *entity.Device) { d.AndroidID = whPtr("private") }},
		{"instance_id", false, func(d *entity.Device) { d.OnlineInstanceID = whPtr("instance") }},
		{"created_at", false, func(d *entity.Device) { d.CreatedAt = time.Now() }},
		{"same_values", false, func(d *entity.Device) {}},
		{"sim_order_only", false, func(d *entity.Device) { d.SimList[0], d.SimList[1] = d.SimList[1], d.SimList[0] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newWHFixture(t, nil)
			f.hook([]string{"device:info_updated"}, true)
			before := deviceProjectionFixture()
			raw, err := json.Marshal(before)
			if err != nil {
				t.Fatal(err)
			}
			after := &entity.Device{}
			if err = json.Unmarshal(raw, after); err != nil {
				t.Fatal(err)
			}
			tc.change(after)
			enq := postgres.NewWebhookEnqueuer(postgres.NewTxDB(f.db))
			err = f.tx.Do(context.Background(), func(ctx context.Context) error { return enq.EnqueueDeviceInfoIfChanged(ctx, f.owner, before, after) })
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if tc.want {
				want = 1
			}
			whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE event='device:info_updated'`) == want, "unexpected info event")
		})
	}
}
func TestWebhookPayload_AllSmsEventsExcludeMessageAndCorrespondent(t *testing.T) {
	f := newWHFixture(t, nil)
	events := []string{"sms:created", "sms:status", "sms:received", "sms:deleted"}
	f.hook(events, true)
	enq := postgres.NewWebhookEnqueuer(postgres.NewTxDB(f.db))
	for _, event := range events {
		s := &entity.Sms{ID: uuid.New(), UserID: f.owner, Message: "private text", CorrespondentPhoneNumber: "+79999999999", Direction: entity.SmsDirectionOutgoing, Status: entity.SmsStatusDelivered, CreatedAt: time.Now(), UpdatedAt: time.Now()}
		if event == "sms:received" {
			s.Direction = entity.SmsDirectionIncoming
			s.Status = entity.SmsStatusReceived
		}
		if err := f.tx.Do(context.Background(), func(ctx context.Context) error { return enq.EnqueueSms(ctx, f.owner, event, s) }); err != nil {
			t.Fatal(err)
		}
	}
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries`) == 4, "all SMS event types should be queued")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE payload ? 'message' OR payload ? 'correspondent_phone_number'`) == 0, "private fields leaked")
}
func TestWebhookEnqueuer_RequiresServiceTransaction(t *testing.T) {
	f := newWHFixture(t, nil)
	enq := postgres.NewWebhookEnqueuer(postgres.NewTxDB(f.db))
	err := enq.EnqueueDevice(context.Background(), f.owner, "device:register", deviceProjectionFixture())
	whNeed(t, err != nil, "enqueue outside transaction should be rejected")
}
