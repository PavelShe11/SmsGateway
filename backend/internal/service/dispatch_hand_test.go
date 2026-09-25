package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// --- fakes for hand/resendHanded/DispatchForDevice (Task 7, стадия 3, §7/§16). ---

// callOrder — общий журнал вызовов repo/sender, нужен только для того, чтобы проверить
// ПОРЯДОК между двумя разными фейками, а не факт вызова каждого по отдельности.
type callOrder struct{ calls []string }

func (o *callOrder) record(s string) { o.calls = append(o.calls, s) }

// handRepo — фейковый SmsRepository для hand/resendHanded. Реализует все методы
// интерфейса (иначе не компилируется), но для этих тестов значимы только три новых —
// остальные этим путям не нужны и не вызываются.
type handRepo struct {
	order *callOrder

	markResult  bool // по умолчанию true через newHandRepo — пометка наша
	markErr     error
	markCalls   []uuid.UUID // sms.ID из каждого вызова MarkHanded
	unmarked    bool
	unmarkErr   error
	handed      []*entity.Sms
	findHandedN int
}

func newHandRepo() *handRepo { return &handRepo{markResult: true} }

func (r *handRepo) MarkHanded(_ context.Context, smsID, _ uuid.UUID) (bool, error) {
	r.markCalls = append(r.markCalls, smsID)
	if r.order != nil {
		r.order.record("mark:" + smsID.String())
	}
	return r.markResult, r.markErr
}

func (r *handRepo) UnmarkHanded(context.Context, uuid.UUID, uuid.UUID) error {
	r.unmarked = true
	return r.unmarkErr
}

func (r *handRepo) FindHandedForDevice(context.Context, uuid.UUID) ([]*entity.Sms, error) {
	r.findHandedN++
	return r.handed, nil
}

func (r *handRepo) FindClaimedUnhandedForDevice(context.Context, uuid.UUID) ([]*entity.Sms, error) {
	panic("not used")
}

func (r *handRepo) Create(context.Context, *entity.Sms) (*entity.Sms, error) { panic("not used") }
func (r *handRepo) FindByID(context.Context, uuid.UUID, uuid.UUID) (*entity.Sms, error) {
	panic("not used")
}
func (r *handRepo) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, entity.SmsStatus, *string) error {
	panic("not used")
}
func (r *handRepo) Delete(context.Context, uuid.UUID, uuid.UUID) error { panic("not used") }
func (r *handRepo) List(context.Context, ListSmsParams) ([]*entity.Sms, int64, error) {
	panic("not used")
}
func (r *handRepo) CountByStatus(context.Context, uuid.UUID) (map[string]int64, error) {
	panic("not used")
}
func (r *handRepo) FindPendingForDevice(context.Context, uuid.UUID, uuid.UUID) (*entity.Sms, error) {
	panic("not used")
}
func (r *handRepo) ClaimForDevice(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	panic("not used")
}
func (r *handRepo) UpdateDeviceTook(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, entity.SmsStatus, *string) error {
	panic("not used")
}
func (r *handRepo) CreateIncoming(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, string, string) (*entity.Sms, error) {
	panic("not used")
}
func (r *handRepo) CreateIncomingBatch(context.Context, uuid.UUID, uuid.UUID, []IncomingItem) ([]*entity.Sms, error) {
	panic("not used")
}

// handSender — фейковый SmsSender: считает вызовы, умеет падать всегда или на конкретной
// по счёту попытке, и, если задан order, пишет в общий журнал вместе с handRepo.
type handSender struct {
	order  *callOrder
	fail   bool
	failAt int // 0 = никогда не падает по счётчику; иначе падает РОВНО на failAt-й попытке
	calls  int
}

func (s *handSender) SendSmsTask(_ uuid.UUID, sms *entity.Sms) error {
	s.calls++
	if s.order != nil {
		s.order.record("send:" + sms.ID.String())
	}
	if s.fail || (s.failAt != 0 && s.calls == s.failAt) {
		return errors.New("send failed")
	}
	return nil
}

func newHandTestService(repo SmsRepository, sender SmsSender) *SmsService {
	return NewSmsService(repo, nil, sender, nil, nil, nil, nil, noopEventPublisher{}, nil, zap.NewNop())
}

// --- hand: тесты ---

// Порядок «сначала пометка, потом запись» закрывает окно, в котором параллельный проход
// увидел бы handed_at IS NULL и отдал SMS второму телефону (§7).
func TestHand_MarksHandedBeforeSocketWrite(t *testing.T) {
	order := &callOrder{}
	repo := newHandRepo()
	repo.order = order
	sender := &handSender{order: order}
	svc := newHandTestService(repo, sender)
	sms := &entity.Sms{ID: uuid.New()}

	svc.hand(context.Background(), uuid.New(), sms)

	want := []string{"mark:" + sms.ID.String(), "send:" + sms.ID.String()}
	if !reflect.DeepEqual(order.calls, want) {
		t.Fatalf("handed_at должен ставиться ДО записи в сокет, got %v", order.calls)
	}
}

// Запись не удалась — телефон задачу не получил, бронь снова пересматриваема.
func TestHand_UnmarksOnSendFailure(t *testing.T) {
	repo := newHandRepo()
	svc := newHandTestService(repo, &handSender{fail: true})

	svc.hand(context.Background(), uuid.New(), &entity.Sms{ID: uuid.New()})

	if !repo.unmarked {
		t.Fatal("после неудачной записи пометка должна сниматься")
	}
}

// Пометку успел поставить кто-то другой — значит и в сокет пишет он: наш hand должен
// молча выйти, не трогая ни сокет, ни чужую пометку.
func TestHand_SkipsWriteWhenAlreadyMarked(t *testing.T) {
	repo := newHandRepo()
	repo.markResult = false
	sender := &handSender{}
	svc := newHandTestService(repo, sender)

	svc.hand(context.Background(), uuid.New(), &entity.Sms{ID: uuid.New()})

	if sender.calls != 0 {
		t.Fatal("если пометка не наша, писать в сокет не наше дело")
	}
	if repo.unmarked {
		t.Fatal("снимать чужую пометку тоже не наше дело")
	}
}

// Ошибка самой пометки (БД недоступна и т.п.) должна останавливать доставку, не доходя
// до сокета — иначе задача уйдёт телефону без гарантии, что handed_at вообще проставлен.
func TestHand_StopsOnMarkError(t *testing.T) {
	repo := newHandRepo()
	repo.markErr = errors.New("db down")
	sender := &handSender{}
	svc := newHandTestService(repo, sender)

	svc.hand(context.Background(), uuid.New(), &entity.Sms{ID: uuid.New()})

	if sender.calls != 0 {
		t.Fatal("ошибка пометки должна останавливать доставку до записи в сокет")
	}
}

// --- resendHanded: тесты ---

// Переотправка не переигрывает выдачу — шлётся только task:send_sms по всем найденным
// задачам, без обращения к стратегии или гейту (§7, «Переотправка при реконнекте»).
func TestResendHanded_SendsEveryHandedTask(t *testing.T) {
	repo := newHandRepo()
	repo.handed = []*entity.Sms{{ID: uuid.New()}, {ID: uuid.New()}}
	sender := &handSender{}
	svc := newHandTestService(repo, sender)

	svc.resendHanded(context.Background(), uuid.New())

	if sender.calls != 2 {
		t.Fatalf("должны переотправиться обе задачи, got %d", sender.calls)
	}
}

// На первой же неудаче останавливаемся: порядок FIFO важнее полноты попытки.
func TestResendHanded_StopsOnFirstFailure(t *testing.T) {
	repo := newHandRepo()
	repo.handed = []*entity.Sms{{ID: uuid.New()}, {ID: uuid.New()}, {ID: uuid.New()}}
	sender := &handSender{failAt: 2}
	svc := newHandTestService(repo, sender)

	svc.resendHanded(context.Background(), uuid.New())

	if sender.calls != 2 {
		t.Fatalf("после неудачи вторая попытка должна быть последней, got %d", sender.calls)
	}
}

// handed_at при неудачной ПЕРЕотправке не снимается: телефон, возможно, задачу уже
// получил в прошлый раз, и возврат в общий подбор означал бы риск дубля (§16).
func TestResendHanded_KeepsMarkOnFailure(t *testing.T) {
	repo := newHandRepo()
	repo.handed = []*entity.Sms{{ID: uuid.New()}}
	svc := newHandTestService(repo, &handSender{fail: true})

	svc.resendHanded(context.Background(), uuid.New())

	if repo.unmarked {
		t.Fatal("при переотправке пометка не снимается — она защищает от дубля")
	}
}

// --- DispatchForDevice: тесты ---

// passStore — минимальный DispatchStore+DispatchTx: для этого теста важен не подбор,
// а сам факт, что до прохода дошло, и МОМЕНТ этого факта относительно переотправки.
// Candidates отдаёт пустой список — runPass выходит сразу же после записи события.
type passStore struct{ order *callOrder }

func (s *passStore) WithUserLock(_ context.Context, _ uuid.UUID, fn func(DispatchStore) error) error {
	return fn(s)
}
func (s *passStore) Candidates(context.Context, uuid.UUID) ([]*entity.Device, error) {
	if s.order != nil {
		s.order.record("pass")
	}
	return nil, nil
}
func (s *passStore) PendingQueue(context.Context, uuid.UUID, int32) ([]*PendingSms, error) {
	return nil, nil
}
func (s *passStore) Claim(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return false, nil }
func (s *passStore) Strategy(context.Context, uuid.UUID) (string, error)       { return "", nil }

func (s *passStore) LoadRotation(context.Context, uuid.UUID) (balancer.Rotation, error) {
	return balancer.Rotation{}, nil
}
func (s *passStore) SaveRotation(context.Context, uuid.UUID, balancer.Rotation) error { return nil }
func (s *passStore) LoadNativeWeight(context.Context, uuid.UUID) (balancer.NativeWeight, error) {
	return balancer.NativeWeight{}, nil
}
func (s *passStore) SaveNativeWeight(context.Context, uuid.UUID, balancer.NativeWeight) error {
	return nil
}
func (s *passStore) LoadSmoothWeights(context.Context, uuid.UUID) (balancer.SmoothWeights, error) {
	return nil, nil
}
func (s *passStore) SaveSmoothWeights(context.Context, uuid.UUID, balancer.SmoothWeights) error {
	return nil
}

// Переотправка идёт ДО подбора новых: старые задачи созданы раньше (FIFO, §7).
func TestDispatchForDevice_ResendsBeforeNewPass(t *testing.T) {
	order := &callOrder{}
	repo := newHandRepo()
	handed := &entity.Sms{ID: uuid.New()}
	repo.handed = []*entity.Sms{handed}
	sender := &handSender{order: order}
	store := &passStore{order: order}
	userID := uuid.New()
	svc := NewSmsService(repo, nil, sender, nil, nil, store, nil, noopEventPublisher{}, nil, zap.NewNop())

	svc.DispatchForDevice(context.Background(), &entity.Device{ID: uuid.New(), UserID: &userID})

	want := []string{"send:" + handed.ID.String(), "pass"}
	if !reflect.DeepEqual(order.calls, want) {
		t.Fatalf("переотправка должна идти до подбора новых SMS, got %v", order.calls)
	}
}

// Отвязанному устройству новых задач не даём — только дослать статус уже взятого (§19).
// Ни резенда, ни прохода быть не должно вовсе.
func TestDispatchForDevice_UnboundGetsNothing(t *testing.T) {
	repo := newHandRepo()
	repo.handed = []*entity.Sms{{ID: uuid.New()}} // будь путь открыт — было бы что слать
	sender := &handSender{}
	store := &passStore{}
	svc := NewSmsService(repo, nil, sender, nil, nil, store, nil, noopEventPublisher{}, nil, zap.NewNop())

	svc.DispatchForDevice(context.Background(), &entity.Device{ID: uuid.New(), UserID: nil})

	if sender.calls != 0 {
		t.Fatal("отвязанному устройству задач слать не должны вовсе")
	}
	if repo.findHandedN != 0 {
		t.Fatal("для отвязанного устройства resendHanded не должен вызываться")
	}
}
