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
)

type whSmsRepo struct {
	SmsRepository
	rows map[uuid.UUID]*entity.Sms
}

func (r *whSmsRepo) LockForWebhook(ctx context.Context, id, user uuid.UUID) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("outside transaction")
	}
	_, err := r.FindByID(ctx, id, user)
	return err
}
func (r *whSmsRepo) FindByID(_ context.Context, id, user uuid.UUID) (*entity.Sms, error) {
	s := r.rows[id]
	if s == nil || s.UserID != user {
		return nil, apperr.ErrSmsNotFound
	}
	return whCopy(s), nil
}
func (r *whSmsRepo) Delete(ctx context.Context, id, user uuid.UUID) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("outside transaction")
	}
	delete(r.rows, id)
	return nil
}
func (r *whSmsRepo) CreateIncoming(ctx context.Context, user, device uuid.UUID, sim *uuid.UUID, phone, message string) (*entity.Sms, error) {
	if ctx.Value(whTxKey{}) != true {
		return nil, errors.New("outside transaction")
	}
	row := &entity.Sms{ID: uuid.New(), UserID: user, Direction: entity.SmsDirectionIncoming, Status: entity.SmsStatusReceived, Message: message, CorrespondentPhoneNumber: phone}
	r.rows[row.ID] = row
	return row, nil
}
func (r *whSmsRepo) CreateIncomingBatch(ctx context.Context, user, device uuid.UUID, items []IncomingItem) ([]*entity.Sms, error) {
	out := []*entity.Sms{}
	for _, item := range items {
		row, err := r.CreateIncoming(ctx, user, device, nil, item.Phone, item.Message)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

type whSmsTx struct{ repo *whSmsRepo }

func (tx whSmsTx) Do(ctx context.Context, fn func(context.Context) error) error {
	old := whCopy(tx.repo.rows)
	err := fn(context.WithValue(ctx, whTxKey{}, true))
	if err != nil {
		tx.repo.rows = old
	}
	return err
}

type whSmsEnqueuer struct {
	WebhookEnqueuer
	err    error
	events []string
	ids    []uuid.UUID
}

func (e *whSmsEnqueuer) EnqueueSms(ctx context.Context, _ uuid.UUID, event string, s *entity.Sms) error {
	if ctx.Value(whTxKey{}) != true {
		return errors.New("event outside transaction")
	}
	e.events = append(e.events, event)
	e.ids = append(e.ids, s.ID)
	return e.err
}
func TestSmsWebhook_DeleteAndIncomingAreAtomicWithQueue(t *testing.T) {
	for _, op := range []string{"delete", "incoming", "incoming_batch"} {
		for _, fail := range []bool{false, true} {
			name := op
			if fail {
				name += "_rollback"
			}
			t.Run(name, func(t *testing.T) {
				user, id := uuid.New(), uuid.New()
				repo := &whSmsRepo{rows: map[uuid.UUID]*entity.Sms{id: {ID: id, UserID: user, Status: entity.SmsStatusDelivered}}}
				enq := &whSmsEnqueuer{}
				cause := errors.New("queue failed")
				if fail {
					enq.err = cause
				}
				svc := NewSmsService(whSmsTx{repo}, repo, nil, nil, nil, enq, nil, zap.NewNop())
				var err error
				switch op {
				case "delete":
					err = svc.Delete(context.Background(), id, user)
				case "incoming":
					_, err = svc.CreateIncoming(context.Background(), user, uuid.New(), nil, "+70000000000", "private")
				case "incoming_batch":
					err = svc.CreateIncomingBatch(context.Background(), user, uuid.New(), []IncomingItem{{Phone: "+70000000000", Message: "a"}, {Phone: "+70000000001", Message: "b"}})
				}
				if fail {
					if !errors.Is(err, cause) || len(repo.rows) != 1 || repo.rows[id] == nil {
						t.Fatal("error swallowed or mutation escaped rollback")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				wantRows, wantEvents := 0, 1
				if op == "incoming" {
					wantRows = 2
				}
				if op == "incoming_batch" {
					wantRows = 3
					wantEvents = 2
				}
				if len(repo.rows) != wantRows || len(enq.events) != wantEvents {
					t.Fatal("incorrect mutations/events")
				}
				for _, event := range enq.events {
					want := "sms:received"
					if op == "delete" {
						want = "sms:deleted"
					}
					if event != want {
						t.Fatal("wrong event type")
					}
				}
				if op == "delete" && enq.ids[0] != id {
					t.Fatal("delete lost snapshot identity")
				}
			})
		}
	}
}
func TestWebhookEventCatalog_ContainsExactlySevenNames(t *testing.T) {
	want := []string{"sms:created", "sms:received", "sms:status", "sms:deleted", "device:register", "device:info_updated", "device:deleted"}
	if len(webhookEvents) != len(want) {
		t.Fatal("unexpected event catalog size")
	}
	for _, event := range want {
		if _, ok := webhookEvents[event]; !ok {
			t.Fatal("missing event " + event)
		}
	}
	if _, ok := webhookEvents["device:delete"]; ok {
		t.Fatal("old event should not remain accepted")
	}
}

// Shared test helpers for webhook transaction fixtures.
type whTxKey struct{}

func whCopy[T any](in T) T {
	raw, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	var out T
	if err = json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
