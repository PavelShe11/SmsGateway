package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"testing"
	"time"
)

type whDeviceRepo struct {
	DeviceRepository
	devices map[uuid.UUID]*entity.Device
}

func (r *whDeviceRepo) LockForWebhook(ctx context.Context, id uuid.UUID) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("lock outside transaction")
	}
	if r.devices[id] == nil {
		return apperr.ErrNotFound
	}
	return nil
}
func (r *whDeviceRepo) FindWebhookInfo(_ context.Context, id uuid.UUID) (*entity.Device, error) {
	if r.devices[id] == nil {
		return nil, apperr.ErrNotFound
	}
	return whCopy(r.devices[id]), nil
}
func (r *whDeviceRepo) FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error) {
	return r.FindWebhookInfo(ctx, id)
}
func (r *whDeviceRepo) FindByID(ctx context.Context, id, user uuid.UUID) (*entity.Device, error) {
	d, err := r.FindWebhookInfo(ctx, id)
	if err != nil {
		return nil, err
	}
	if d.UserID == nil || *d.UserID != user {
		return nil, apperr.ErrNotFound
	}
	return d, nil
}
func (r *whDeviceRepo) FindUserIDByDeviceID(_ context.Context, id uuid.UUID) (*uuid.UUID, error) {
	if r.devices[id] == nil {
		return nil, apperr.ErrNotFound
	}
	return r.devices[id].UserID, nil
}
func (r *whDeviceRepo) UpdateSettings(_ context.Context, id, user uuid.UUID, active *bool, clear bool, sim *uuid.UUID, name *string, capacity, weight *int32) error {
	d := r.devices[id]
	if active != nil {
		d.IsActive = *active
	}
	if clear {
		d.DefaultSimID = nil
	} else if sim != nil {
		d.DefaultSimID = sim
	}
	if name != nil {
		d.Name = *name
	}
	if capacity != nil {
		d.QueueCapacity = *capacity
	}
	if weight != nil {
		d.BalancerWeight = *weight
	}
	return nil
}
func (r *whDeviceRepo) UpdateHeartbeat(_ context.Context, id uuid.UUID, battery int32, charging bool, agent, android *string) (bool, error) {
	d := r.devices[id]
	d.Battery = battery
	d.IsCharging = charging
	if agent != nil {
		d.AgentVersion = agent
	}
	if android != nil {
		d.AndroidVersion = android
	}
	return d.IsOnline, nil
}
func (r *whDeviceRepo) Create(_ context.Context, user uuid.UUID, short, android string) (*entity.Device, error) {
	id := uuid.New()
	r.devices[id] = &entity.Device{ID: id, UserID: &user, ShortID: short}
	return whCopy(r.devices[id]), nil
}
func (r *whDeviceRepo) ProvisionSettings(_ context.Context, id, user uuid.UUID, name string) error {
	r.devices[id].Name = name
	return nil
}
func (r *whDeviceRepo) SetOwner(_ context.Context, id uuid.UUID, user *uuid.UUID) error {
	r.devices[id].UserID = user
	return nil
}
func (r *whDeviceRepo) Delete(_ context.Context, id, user uuid.UUID) error {
	delete(r.devices, id)
	return nil
}

type whDeviceTx struct{ repo *whDeviceRepo }

func (tx whDeviceTx) Do(ctx context.Context, fn func(context.Context) error) error {
	snapshot := whCopy(tx.repo.devices)
	err := fn(context.WithValue(ctx, whTxKey{}, true))
	if err != nil {
		tx.repo.devices = snapshot
	}
	return err
}

type whDeviceEnqueuer struct {
	WebhookEnqueuer
	err     error
	events  []string
	changes [][2]*entity.Device
}

func (e *whDeviceEnqueuer) EnqueueDevice(ctx context.Context, _ uuid.UUID, event string, _ *entity.Device) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("enqueue outside transaction")
	}
	e.events = append(e.events, event)
	return e.err
}
func (e *whDeviceEnqueuer) EnqueueDeviceInfoIfChanged(ctx context.Context, _ uuid.UUID, before, after *entity.Device) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("info outside transaction")
	}
	e.changes = append(e.changes, [2]*entity.Device{whCopy(before), whCopy(after)})
	return e.err
}

type whDeviceSignals struct {
	calls int
	inTx  bool
}

func (s *whDeviceSignals) Publish(ctx context.Context, _ string, _ uuid.UUID) error {
	s.calls++
	s.inTx = s.inTx || ctx.Value(whTxKey{}) == true
	return nil
}

type whDeviceSims struct {
	SimRepository
	repo *whDeviceRepo
}

func (s *whDeviceSims) GetByDeviceID(_ context.Context, id uuid.UUID) ([]entity.Sim, error) {
	out := []entity.Sim{}
	for _, v := range s.repo.devices[id].SimList {
		slot := int32(v.Slot)
		out = append(out, entity.Sim{ID: uuid.MustParse(v.ID), DeviceID: &id, Slot: &slot, Operator: v.Operator, CarrierID: v.CarrierID, PhoneNumber: v.PhoneNumber})
	}
	return out, nil
}
func (s *whDeviceSims) GetByPhoneNumber(ctx context.Context, phone string) (entity.Sim, error) {
	for id := range s.repo.devices {
		all, _ := s.GetByDeviceID(ctx, id)
		for _, v := range all {
			if v.PhoneNumber != nil && *v.PhoneNumber == phone {
				return v, nil
			}
		}
	}
	return entity.Sim{}, apperr.ErrNotFound
}
func (s *whDeviceSims) Upsert(ctx context.Context, id uuid.UUID, slot int32, operator string, carrier *int32, phone *string) (entity.Sim, error) {
	simID := uuid.New()
	if phone != nil {
		if old, err := s.GetByPhoneNumber(ctx, *phone); err == nil {
			simID = old.ID
		}
	}
	for _, d := range s.repo.devices {
		kept := []entity.SimInfo{}
		for _, v := range d.SimList {
			if v.ID != simID.String() {
				kept = append(kept, v)
			}
		}
		d.SimList = kept
	}
	s.repo.devices[id].SimList = append(s.repo.devices[id].SimList, entity.SimInfo{ID: simID.String(), Slot: int(slot), Operator: operator, CarrierID: carrier, PhoneNumber: phone})
	return entity.Sim{ID: simID, DeviceID: &id, Slot: &slot, Operator: operator, CarrierID: carrier, PhoneNumber: phone}, nil
}

type whDeviceSms struct {
	UnbindSmsRepository
	used bool
}

func (s whDeviceSms) ApplyUnbindStrategy(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (s whDeviceSms) DeviceHasAnySms(context.Context, uuid.UUID) (bool, error) { return s.used, nil }

type whDeviceUser struct{}

func (whDeviceUser) GetUnbindStrategy(context.Context, uuid.UUID) (string, error) {
	return "reassign", nil
}

type whDeviceBinding struct {
	BindingSessionRepository
	user uuid.UUID
}

func (b whDeviceBinding) LockUnbound(context.Context, uuid.UUID) (*entity.DeviceBindingSession, error) {
	return &entity.DeviceBindingSession{ID: uuid.New(), UserID: b.user, ExpiresAt: time.Now().Add(time.Minute)}, nil
}
func (whDeviceBinding) MarkBound(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type whDeviceSessions struct{ DeviceSessionRepository }

func (whDeviceSessions) Upsert(context.Context, uuid.UUID, uuid.UUID, string) (*entity.DeviceSession, error) {
	return &entity.DeviceSession{}, nil
}
func whDeviceService(t *testing.T) (*DeviceService, *whDeviceRepo, *whDeviceEnqueuer, *whDeviceSignals, uuid.UUID, uuid.UUID) {
	t.Helper()
	user, id := uuid.New(), uuid.New()
	repo := &whDeviceRepo{devices: map[uuid.UUID]*entity.Device{id: {ID: id, UserID: &user, Name: "before", ShortID: "ABC123", IsOnline: true, QueueCapacity: 30}}}
	enq := &whDeviceEnqueuer{}
	signals := &whDeviceSignals{}
	svc := NewDeviceService(DeviceDeps{Tx: whDeviceTx{repo}, DeviceRepo: repo, SimRepo: &whDeviceSims{repo: repo}, SmsRepo: whDeviceSms{}, UserRepo: whDeviceUser{}, BindingRepo: whDeviceBinding{user: user}, SessionRepo: whDeviceSessions{}, Signals: signals, Webhooks: enq, Log: zap.NewNop()})
	return svc, repo, enq, signals, user, id
}
func TestDeviceWebhook_PublicEditAndHeartbeatProvideBeforeAfter(t *testing.T) {
	t.Run("edit_name", func(t *testing.T) {
		svc, _, enq, signals, user, id := whDeviceService(t)
		name := "after"
		if _, err := svc.EditDevice(context.Background(), id, user, nil, nil, &name, nil, nil); err != nil {
			t.Fatal(err)
		}
		if len(enq.changes) != 1 || enq.changes[0][0].Name != "before" || enq.changes[0][1].Name != "after" {
			t.Fatal("incorrect edit snapshots")
		}
		if signals.calls != 1 || signals.inTx {
			t.Fatal("config published before commit")
		}
	})
	t.Run("heartbeat_version", func(t *testing.T) {
		svc, _, enq, _, _, id := whDeviceService(t)
		version := "2.0"
		if _, err := svc.UpdateHeartbeat(context.Background(), id, 90, true, nil, &version, nil); err != nil {
			t.Fatal(err)
		}
		if len(enq.changes) != 1 || enq.changes[0][0].AgentVersion != nil || enq.changes[0][1].AgentVersion == nil || *enq.changes[0][1].AgentVersion != version {
			t.Fatal("heartbeat bypassed info detection")
		}
	})
}
func TestDeviceWebhook_SimMoveUpdatesSourceAndDestination(t *testing.T) {
	svc, repo, enq, _, user, target := whDeviceService(t)
	source, simID := uuid.New(), uuid.New()
	phone := "+70000000000"
	repo.devices[source] = &entity.Device{ID: source, UserID: &user, Name: "source", SimList: []entity.SimInfo{{ID: simID.String(), Slot: 0, Operator: "operator", PhoneNumber: &phone}}}
	if _, err := svc.ClaimSimForIncomingSms(context.Background(), target, entity.SimInfo{Slot: 0, Operator: "operator", PhoneNumber: &phone}); err != nil {
		t.Fatal(err)
	}
	if len(enq.changes) != 2 {
		t.Fatal("both devices need before/after snapshots")
	}
	if len(repo.devices[source].SimList) != 0 || len(repo.devices[target].SimList) != 1 {
		t.Fatal("SIM did not move")
	}
}
func TestDeviceWebhook_QueueErrorsRollbackAndDoNotPublishSignals(t *testing.T) {
	for _, op := range []string{"edit", "heartbeat", "bind", "delete", "unbind"} {
		t.Run(op, func(t *testing.T) {
			svc, repo, enq, signals, user, id := whDeviceService(t)
			cause := errors.New("enqueue failed")
			enq.err = cause
			if op == "unbind" {
				svc.smsRepo = whDeviceSms{used: true}
			}
			snapshot := whCopy(repo.devices)
			var err error
			switch op {
			case "edit":
				name := "changed"
				_, err = svc.EditDevice(context.Background(), id, user, nil, nil, &name, nil, nil)
			case "heartbeat":
				version := "2.0"
				_, err = svc.UpdateHeartbeat(context.Background(), id, 90, true, nil, &version, nil)
			case "bind":
				_, _, _, err = svc.BindDeviceByID(context.Background(), uuid.New(), "new", "")
			default:
				err = svc.UnbindDevice(context.Background(), id, user)
			}
			if !errors.Is(err, cause) {
				t.Fatalf("error swallowed for %s: %v", op, err)
			}
			before, _ := json.Marshal(snapshot)
			after, _ := json.Marshal(repo.devices)
			if string(before) != string(after) {
				t.Fatal("mutation escaped rollback")
			}
			if signals.calls != 0 {
				t.Fatal("signal escaped rollback")
			}
		})
	}
}
