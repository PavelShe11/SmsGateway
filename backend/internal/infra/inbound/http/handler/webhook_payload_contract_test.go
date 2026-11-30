package handler

import (
	"encoding/json"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"reflect"
	"sort"
	"testing"
	"time"
)

func hookPtr[T any](v T) *T { return &v }
func hookKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func hookMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func TestWebhookPayload_SMSAllowlistAndRestUnchanged(t *testing.T) {
	s := &entity.Sms{ID: uuid.New(), UserID: uuid.New(), Message: "private", CorrespondentPhoneNumber: "+70000000000",
		Direction: entity.SmsDirectionOutgoing, Status: entity.SmsStatusSendError, Error: hookPtr("error"),
		RequestedDeviceID: hookPtr(uuid.New()), RequestedSimID: hookPtr(uuid.New()), AssignedDeviceID: hookPtr(uuid.New()),
		DeviceTookID: hookPtr(uuid.New()), DeviceTookName: hookPtr("gateway"), SimTookID: hookPtr(uuid.New()), SimTookSlot: hookPtr(int32(0)), CreatedAt: time.Now(), UpdatedAt: time.Now(), StatusAt: hookPtr(time.Date(2026, 11, 2, 17, 20, 8, 123000000, time.UTC))}
	hook := hookMap(t, postgres.SmsPayloadForTest(s))
	rest := hookMap(t, smsToResponse(s))
	want := []string{"id", "direction", "status", "created_at", "updated_at", "status_at", "error", "requested_device_id", "requested_sim_id", "assigned_device_id", "device_took_id", "device_took_name", "sim_took_id", "sim_took_slot"}
	sort.Strings(want)
	if !reflect.DeepEqual(hookKeys(hook), want) {
		t.Fatalf("wrong webhook keys: %v", hookKeys(hook))
	}
	if rest["message"] != "private" || rest["correspondent_phone_number"] != "+70000000000" {
		t.Fatal("REST contract was changed with webhook")
	}
	if hook["status_at"] != "2026-11-02T17:20:08.123Z" || rest["status_at"] != hook["status_at"] {
		t.Fatal("event time lost in webhook/REST")
	}
	for _, name := range []string{"message", "correspondent_phone_number"} {
		if _, ok := hook[name]; ok {
			t.Fatal("private key leaked: " + name)
		}
	}
	minimal := hookMap(t, postgres.SmsPayloadForTest(&entity.Sms{ID: uuid.New()}))
	if len(minimal) != 6 {
		t.Fatalf("nil optional fields should be omitted: %v", hookKeys(minimal))
	}
}
func TestWebhookPayload_DeviceAllowlistSimsNullsAndRestUnchanged(t *testing.T) {
	sim := uuid.New()
	d := &entity.Device{ID: uuid.New(), Name: "gateway", Status: entity.DeviceStatusSyncing, OnlineConnID: hookPtr(uuid.New()), ShortID: "ABC123", DefaultSimID: &sim, Battery: 99,
		AndroidID: hookPtr("private"), OnlineInstanceID: hookPtr("instance"), AgentVersion: hookPtr("1.0"), AndroidVersion: hookPtr("14"),
		SimList: []entity.SimInfo{{ID: sim.String(), Slot: 0, Operator: "operator", CarrierID: hookPtr(int32(1)), PhoneNumber: hookPtr("+70000000000")}}}
	hook := hookMap(t, postgres.DevicePayloadForTest(d))
	want := []string{"device_id", "short_id", "name", "status", "default_sim", "sim_list", "agent_version", "android_version"}
	sort.Strings(want)
	if !reflect.DeepEqual(hookKeys(hook), want) {
		t.Fatalf("wrong device keys: %v", hookKeys(hook))
	}
	if hook["default_sim"] != sim.String() {
		t.Fatal("default_sim must be UUID")
	}
	sims := hook["sim_list"].([]any)
	simData := sims[0].(map[string]any)
	if len(simData) != 5 || simData["phone_number"] != "+70000000000" {
		t.Fatal("SIM information should be preserved")
	}
	rest := hookMap(t, deviceToResponse(d))
	if rest["status"] != "syncing" || hook["status"] != rest["status"] {
		t.Fatal("readiness missing from REST/webhook")
	}
	if _, ok := rest["online_conn_id"]; ok {
		t.Fatal("connection leaked")
	}
	if rest["battery"] != float64(99) {
		t.Fatal("REST device fields were removed")
	}
	empty := hookMap(t, postgres.DevicePayloadForTest(&entity.Device{ID: uuid.New()}))
	if empty["default_sim"] != nil || empty["agent_version"] != nil || empty["android_version"] != nil {
		t.Fatal("missing nullable device values must remain null")
	}
	if len(empty["sim_list"].([]any)) != 0 {
		t.Fatal("no SIM should be []")
	}
}
