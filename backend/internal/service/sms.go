package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"slices"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/service/balancer"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type IncomingItem struct {
	Phone   string
	Message string
	SimID   *uuid.UUID
}

type UpdateDeviceTookParams struct {
	SmsID    uuid.UUID
	UserID   uuid.UUID
	DeviceID uuid.UUID
	SimSlot  *int32
	SimID    *string
	Status   entity.SmsStatus
	Error    *string
}

type ListSmsParams struct {
	UserID                   uuid.UUID
	Page                     int32
	PageSize                 int32
	Search                   string
	FilterStatus             []string
	FilterDirection          string
	FilterCorrespondentPhone string
	FilterDevice             string
	DateFrom                 *time.Time
	DateTo                   *time.Time
	SortDesc                 bool
}

// DeviceLocator — «держит ли этот инстанс сокет устройства прямо сейчас».
// controller.Ws.Get уже отвечает ровно на этот вопрос — второй метод, отличающийся
// только формой ответа, не заводится.
type DeviceLocator interface {
	Get(deviceID uuid.UUID) (uuid.UUID, bool)
}

// SmsSender — часть sender.Ws, нужная сервису для отправки задачи на SMS.
type SmsSender interface {
	SendSmsTask(ctx context.Context, deviceID uuid.UUID, sms *entity.Sms) error
}

type SimFinder interface {
	GetByDeviceAndSlot(ctx context.Context, deviceID uuid.UUID, slot int32) (entity.Sim, error)
	GetByID(ctx context.Context, id uuid.UUID) (entity.Sim, error)
	// GetByUserIDAndPhoneNumber — резолюция from_phone_number (§0): альтернативный способ
	// адресации по номеру вместо sim_id, уже скоупленный по владельцу.
	GetByUserIDAndPhoneNumber(ctx context.Context, userID uuid.UUID, phoneNumber string) (entity.Sim, error)
}

// DeviceLookup — доступ к реальному текущему состоянию устройства (nullable-владелец),
// нужен UpdateDeviceTook, чтобы диспетчеризовать следующую SMS с учётом ТЕКУЩЕГО, а не
// зафиксированного на момент выпуска токена, владельца устройства.
type DeviceLookup interface {
	FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error)
	FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error)
}

type SmsRepository interface {
	Create(ctx context.Context, sms *entity.Sms) (*entity.Sms, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error)
	// UpdateStatus возвращает SMS уже с новым статусом: тело вебхука собирается из
	// результата записи, без повторного чтения.
	UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) (*entity.Sms, error)
	Delete(ctx context.Context, id, userID uuid.UUID) error
	List(ctx context.Context, params ListSmsParams) ([]*entity.Sms, error)
	// CountByStatus считает SMS по статусам с теми же фильтрами, что List, кроме
	// FilterStatus и пагинации.
	CountByStatus(ctx context.Context, params ListSmsParams) (map[string]int64, error)
	// UpdateDeviceTook возвращает обновлённую SMS. nil без ошибки — SMS этому устройству не
	// выдана, и запись ничего не изменила.
	UpdateDeviceTook(ctx context.Context, smsID, deviceID uuid.UUID, simTookID *uuid.UUID, status entity.SmsStatus, errMsg *string) (*entity.Sms, error)
	CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error)
	// CreateIncomingBatch возвращает созданные записи: вебхукам (Task 6) нужно по одному
	// событию sms:received на каждую, а не признак «что-то создалось».
	CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []IncomingItem) ([]*entity.Sms, error)

	// MarkHanded/UnmarkHanded/FindHandedForDevice — стадия 3 (§7), вне лока прохода
	// (как и DispatchStore.Claim, стадия 1): проставляют/снимают handed_at и находят
	// задачи, уже отданные конкретному телефону, для переотправки при его реконнекте (§16).
	MarkHanded(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error)
	UnmarkHanded(ctx context.Context, smsID, deviceID uuid.UUID) error
	FindHandedForDevice(ctx context.Context, deviceID uuid.UUID) ([]*entity.Sms, error)
	// FindClaimedUnhandedForDevice — зеркало FindHandedForDevice по другую сторону границы
	// handed_at (§7): зафиксированные за телефоном, но ещё не переданные ему задачи. То, что
	// доставляет инстанс-владелец сокета, получив сигнал dispatch.
	FindClaimedUnhandedForDevice(ctx context.Context, deviceID uuid.UUID) ([]*entity.Sms, error)
}

// PendingSms — SMS из очереди прохода вместе с ответами на вопросы о ТЕКУЩЕМ состоянии
// парка. Три добавленных поля вычисляет FindPendingSmsForUser (§6, §7), в таблице sms их
// нет: SIM могла переехать в другой телефон, а адресат — вообще перестать принадлежать
// владельцу SMS. В entity.Sms им не место — для всех прочих путей (Create, FindByID,
// List) они всегда пусты; читает их только eligibleFor.
type PendingSms struct {
	*entity.Sms

	// SimDeviceID — в каком телефоне запрошенная SIM стоит СЕЙЧАС, а не кому её выписали.
	SimDeviceID *uuid.UUID
	// DeviceLost/SimLost — адресат или SIM больше не принадлежат владельцу SMS, пожелание
	// стало неисполнимым, и SMS должна уехать любому кандидату (§19).
	DeviceLost bool
	SimLost    bool
}

// DispatchStore — доступ к БД для прохода. Отдельный интерфейс, а не методы SmsRepository:
// эти запросы обязаны идти в одной транзакции и под локом аккаунта. Транзакцию открывает
// DispatchService.runPass, лок берётся в ней первой строкой.
type DispatchStore interface {
	// Состояния стратегий — в той же транзакции и под тем же локом, что и всё остальное.
	// Встроен целиком: балансировщик получает st как StateStore и зовёт ровно ту пару
	// методов, что соответствует его таблице.
	balancer.StateStore

	// LockUser берёт pg_advisory_xact_lock(user_id). Лок снимается сам на COMMIT/ROLLBACK
	// (§7), поэтому «забыть отпустить» здесь нечего. Вне транзакции возвращает ошибку: там
	// лок снялся бы сразу и ничего не защитил.
	LockUser(ctx context.Context, userID uuid.UUID) error
	Candidates(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	PendingQueue(ctx context.Context, userID uuid.UUID, limit int32) ([]*PendingSms, error)
	Claim(ctx context.Context, smsID, deviceID uuid.UUID) (bool, error)
	Strategy(ctx context.Context, userID uuid.UUID) (string, error)
}

// DispatchTaskEnqueuer — постановка задачи на проход по аккаунту (§7). Триггер только
// ставит задачу; исполняет её воркер, возможно на другом инстансе.
type DispatchTaskEnqueuer interface {
	// Enqueue только вставляет задачу и участвует в транзакции вызывающего.
	Enqueue(ctx context.Context, userID uuid.UUID) error
	// Wake будит воркеры этого инстанса. Зовётся после коммита: разбуженный раньше воркер
	// задачу не увидит и уснёт до тикера.
	Wake()
}

// DeliveryScheduler — заявка «доставь зафиксированное этому устройству». Не блокируется
// и не возвращает ошибку: запись в сокет идёт в своём пуле, а не в горутине прохода.
type DeliveryScheduler interface {
	// ctx — контекст прохода: очередь берёт из него только сквозные метаданные, отмены не наследует.
	Trigger(ctx context.Context, deviceID uuid.UUID)
}

type SmsService struct {
	tx           Transactor
	smsRepo      SmsRepository
	sender       SmsSender
	simFinder    SimFinder
	deviceLookup DeviceLookup
	events       UserEventPublisher
	webhooks     WebhookEnqueuer
	tasks        DispatchTaskEnqueuer
	log          *zap.Logger
}

func NewSmsService(tx Transactor, smsRepo SmsRepository, sender SmsSender, simFinder SimFinder, deviceLookup DeviceLookup, events UserEventPublisher, webhooks WebhookEnqueuer, tasks DispatchTaskEnqueuer, log *zap.Logger) *SmsService {
	return &SmsService{tx: tx, smsRepo: smsRepo, sender: sender, simFinder: simFinder, deviceLookup: deviceLookup, events: events, webhooks: webhooks, tasks: tasks, log: log.Named("sms-service")}
}

// notifyUser сообщает панели пользователя, что состав или статусы его SMS
// изменились. Ошибка только логируется: операция уже состоялась, откатывать её
// из-за недоставленного уведомления нечего, а панель всё равно имеет ручное
// обновление и переподключение стрима.
func (s *SmsService) notifyUser(ctx context.Context, userID uuid.UUID) {
	if err := s.events.Publish(ctx, EventSms, userID); err != nil {
		logger.Ctx(ctx, s.log).Warn("publish sms event failed",
			zap.String("user_id", userID.String()), zap.Error(err))
	}
}

// emitWebhook ставит событие в очередь доставки вне транзакции. Ошибка логируется и не
// прерывает операцию — по той же причине, что и в notifyUser.
func (s *SmsService) emitWebhook(ctx context.Context, userID uuid.UUID, event string, sms *entity.Sms) {
	if err := s.enqueueWebhook(ctx, userID, event, sms); err != nil {
		logger.Ctx(ctx, s.log).Warn("enqueue webhook delivery failed",
			zap.String("event", event), zap.String("user_id", userID.String()), zap.Error(err))
	}
}

// enqueueWebhook ставит событие в очередь доставки и возвращает ошибку: внутри транзакции
// проглоченная ошибка недопустима (см. Transactor). webhooks == nil в тестах, которым
// доставка не важна, — тогда ставить нечего.
func (s *SmsService) enqueueWebhook(ctx context.Context, userID uuid.UUID, event string, sms *entity.Sms) error {
	if s.webhooks == nil {
		return nil
	}
	if err := s.webhooks.EnqueueSms(ctx, userID, event, sms); err != nil {
		return fmt.Errorf("enqueue webhook delivery: %w", err)
	}
	return nil
}

// Send создаёт новое исходящее SMS со статусом pending. fromPhoneNumber — альтернативный
// способ адресации: вместо requested_sim_id клиент присылает номер, и сервис сам находит
// SIM с этим номером среди SIM отправителя (взаимоисключающе с requested_device_id и
// requested_sim_id — резолюция такая же цель прохода, как и остальная валидация ниже, и
// не должна дублироваться HTTP-хендлером, который в неё не входит).
func (s *SmsService) Send(
	ctx context.Context,
	userID uuid.UUID,
	message, correspondentPhoneNumber string,
	requestedDeviceID *uuid.UUID,
	requestedSimID *uuid.UUID,
	fromPhoneNumber *string,
) (uuid.UUID, error) {
	if fromPhoneNumber != nil {
		if requestedDeviceID != nil || requestedSimID != nil {
			return uuid.Nil, apperr.ErrFromPhoneNumberConflict
		}
		sim, err := s.simFinder.GetByUserIDAndPhoneNumber(ctx, userID, *fromPhoneNumber)
		if err != nil {
			if errors.Is(err, apperr.ErrNotFound) {
				return uuid.Nil, apperr.ErrFromPhoneNumberNotFound
			}
			return uuid.Nil, err
		}
		requestedSimID = &sim.ID
	}

	if err := s.validateSendTarget(ctx, userID, requestedDeviceID, requestedSimID); err != nil {
		return uuid.Nil, err
	}

	sms := &entity.Sms{
		UserID:                   userID,
		Message:                  message,
		CorrespondentPhoneNumber: correspondentPhoneNumber,
		Direction:                entity.SmsDirectionOutgoing,
		Status:                   entity.SmsStatusPending,
		RequestedDeviceID:        requestedDeviceID,
		RequestedSimID:           requestedSimID,
	}
	var created *entity.Sms
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		var err error
		if created, err = s.smsRepo.Create(ctx, sms); err != nil {
			return err
		}
		// Триггер 1 (§5): создана SMS — появилась работа, задача на проход обязана встать.
		// Задача и вебхук — в той же транзакции: SMS без задачи на проход не существует.
		if err := s.enqueueTask(ctx, userID); err != nil {
			return err
		}
		return s.enqueueWebhook(ctx, userID, WebhookEventSmsCreated, created)
	})
	if err != nil {
		logger.Ctx(ctx, s.log).Error("failed to create sms", zap.Error(err))
		return uuid.Nil, err
	}
	// После коммита: разбуженный раньше воркер не увидел бы задачу, а панель перечитала
	// бы список без новой SMS.
	s.wakeDispatch()
	s.notifyUser(ctx, userID)

	return created.ID, nil
}

// validateSendTarget проверяет, что явно указанные устройство/SIM существуют и сейчас
// привязаны к этому аккаунту. Без проверки несуществующий ID падает FK-нарушением (500),
// а чужой — молча уезжает произвольному устройству отправителя (ветка "hold" в
// FindPendingSmsForDevice), т.е. SMS уходит не с того номера, что просил клиент.
func (s *SmsService) validateSendTarget(ctx context.Context, userID uuid.UUID, requestedDeviceID, requestedSimID *uuid.UUID) error {
	if requestedDeviceID != nil {
		owns, err := s.userOwnsDevice(ctx, userID, *requestedDeviceID)
		if err != nil {
			return err
		}
		if !owns {
			return apperr.ErrDeviceNotOwned
		}
	}
	if requestedSimID == nil {
		return nil
	}

	sim, err := s.simFinder.GetByID(ctx, *requestedSimID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return apperr.ErrSimNotOwned
		}
		return err
	}
	// Владение SIM транзитивно: sims.device_id -> devices.user_id (миграция 000016),
	// поэтому ничья SIM (sims.device_id IS NULL) не принадлежит никому.
	if sim.DeviceID == nil {
		return apperr.ErrSimNotOwned
	}
	if requestedDeviceID != nil {
		if *sim.DeviceID != *requestedDeviceID {
			return apperr.ErrSimNotOnDevice
		}
		return nil // владение этим устройством уже проверено выше
	}
	owns, err := s.userOwnsDevice(ctx, userID, *sim.DeviceID)
	if err != nil {
		return err
	}
	if !owns {
		return apperr.ErrSimNotOwned
	}
	return nil
}

func (s *SmsService) userOwnsDevice(ctx context.Context, userID, deviceID uuid.UUID) (bool, error) {
	owner, err := s.deviceLookup.FindUserIDByDeviceID(ctx, deviceID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return owner != nil && *owner == userID, nil
}

// GetByID возвращает SMS по ID (с проверкой принадлежности пользователю).
func (s *SmsService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Sms, error) {
	sms, err := s.smsRepo.FindByID(ctx, id, userID)
	if err != nil {
		return nil, err
	}
	return sms, nil
}

// UpdateStatus обновляет статус SMS.
func (s *SmsService) UpdateStatus(ctx context.Context, id, userID uuid.UUID, status entity.SmsStatus, errMsg *string) error {
	currentSms, err := s.smsRepo.FindByID(ctx, id, userID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("failed to get sms for status check", zap.Error(err))
		return err
	}
	if currentSms.Status == status {
		return nil
	}
	if !entity.CanTransition(currentSms.Status, status) {
		return apperr.ErrInvalidSmsStatus
	}
	if status == entity.SmsStatusCanceled {
		if err := s.canCancel(ctx, currentSms); err != nil {
			return err
		}
	}
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		updated, err := s.smsRepo.UpdateStatus(ctx, id, userID, status, errMsg)
		if err != nil {
			return err
		}
		return s.enqueueWebhook(ctx, userID, WebhookEventSmsStatus, updated)
	})
	if err != nil {
		return err
	}
	s.notifyUser(ctx, userID)
	return nil
}

// canCancel — граница §14. Проставленный handed_at означает, что телефон о задаче,
// вероятно, уже знает, и об отмене не узнает: отменять на сервере нечего, останется
// только расхождение состояний.
//
// Исключение §19: отвязанное устройство новых задач не получает, а если всё-таки
// отправит старую, отчёт придёт по draining-сессии и будет виден — риска дубля нет.
// Без этого исключения потерянная или уничтоженная SIM держала бы SMS вечно, а ручного
// выхода не было бы вовсе.
func (s *SmsService) canCancel(ctx context.Context, sms *entity.Sms) error {
	if sms.HandedAt == nil || sms.AssignedDeviceID == nil {
		return nil
	}
	owner, err := s.deviceLookup.FindUserIDByDeviceID(ctx, *sms.AssignedDeviceID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil // устройства больше нет вовсе — держать SMS не за кого
		}
		return err
	}
	if owner == nil || *owner != sms.UserID {
		return nil
	}
	return apperr.ErrSmsAlreadyHanded
}

// Delete удаляет SMS.
func (s *SmsService) Delete(ctx context.Context, id, userID uuid.UUID) error {
	// Снимок берётся заранее: после DELETE отдавать в теле вебхука уже нечего,
	// а именно этот случай дозапросом по REST у клиента не закрывается.
	snapshot, err := s.smsRepo.FindByID(ctx, id, userID)
	if err != nil {
		return err
	}
	if err := s.smsRepo.Delete(ctx, id, userID); err != nil {
		return err
	}
	s.emitWebhook(ctx, userID, WebhookEventSmsDeleted, snapshot)
	s.notifyUser(ctx, userID)
	return nil
}

// List возвращает страницу SMS. Общее число записей выборки берётся из CountByStatus: отдельный COUNT(*)
// повторял бы его полный проход по SMS пользователя.
func (s *SmsService) List(ctx context.Context, params ListSmsParams) ([]*entity.Sms, error) {
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize < 1 {
		params.PageSize = 20
	}
	return s.smsRepo.List(ctx, params)
}

// CountByStatus возвращает счётчики SMS по статусам в рамках фильтров списка.
func (s *SmsService) CountByStatus(ctx context.Context, params ListSmsParams) (map[string]int64, error) {
	return s.smsRepo.CountByStatus(ctx, params)
}

func (s *SmsService) UpdateDeviceTook(ctx context.Context, params UpdateDeviceTookParams) error {
	simTookID, skip, err := s.checkDeviceReport(ctx, params)
	if err != nil || skip {
		return err
	}
	var owner *uuid.UUID
	if freesSeat(params.Status) {
		owner = s.deviceOwner(ctx, params.DeviceID)
	}

	applied := false
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		updated, err := s.smsRepo.UpdateDeviceTook(ctx, params.SmsID, params.DeviceID, simTookID, params.Status, params.Error)
		if err != nil || updated == nil {
			// updated == nil — SMS этому устройству не выдана: писать и оповещать нечего.
			return err
		}
		applied = true
		if err := s.enqueueWebhook(ctx, params.UserID, WebhookEventSmsStatus, updated); err != nil {
			return err
		}
		if owner == nil {
			return nil
		}
		return s.enqueueTask(ctx, *owner)
	})
	if err != nil || !applied {
		return err
	}
	// После коммита — по той же причине, что и в Send.
	if owner != nil {
		s.wakeDispatch()
	}
	s.notifyUser(ctx, params.UserID)
	return nil
}

// DeviceReport — отчёт устройства о статусе одной SMS в пачке. Пользователь и устройство
// общие на всю пачку и передаются в UpdateDeviceTookBatch отдельно.
type DeviceReport struct {
	SmsID   uuid.UUID
	SimSlot *int32
	SimID   *string
	Status  entity.SmsStatus
	Error   *string
}

// UpdateDeviceTookBatch применяет пачку отчётов одного устройства одной транзакцией: один
// коммит, одна задача на проход, одно пробуждение воркера и одно уведомление панели вместо
// них на каждую SMS. Вебхуки по-прежнему по одному на SMS — вебхук везёт сущность.
//
// errs[i] — исход i-го отчёта: nil — применён (или писать нечего), иначе то, что вернул бы
// UpdateDeviceTook. Доменный отказ одного отчёта (недопустимый переход, чужой sim) пачку не
// валит. Недоступная БД — отказ всей пачки, err != nil: ничего не записано, повтор безопасен.
//
// Непредвиденная ошибка записи откатывает пачку целиком, и тогда отчёты повторяются по
// одному: иначе отравленный отчёт навсегда застопорил бы очередь агента, повторяющего ту же
// пачку.
func (s *SmsService) UpdateDeviceTookBatch(ctx context.Context, userID, deviceID uuid.UUID, reports []DeviceReport) ([]error, error) {
	errs := make([]error, len(reports))
	todo, err := s.checkDeviceReportBatch(ctx, userID, deviceID, reports, errs)
	if err != nil {
		return nil, err
	}
	if len(todo) == 0 {
		return errs, nil
	}

	var owner *uuid.UUID
	if slices.ContainsFunc(todo, func(it deviceReportItem) bool { return freesSeat(it.params.Status) }) {
		owner = s.deviceOwner(ctx, deviceID)
	}
	applied, enqueue, err := s.writeDeviceReportBatch(ctx, userID, deviceID, todo, owner)
	if errors.Is(err, apperr.ErrDBUnavailable) || (err != nil && ctx.Err() != nil) {
		// БД недоступна или клиент ушёл: повтор по одному не поможет, упал бы на каждом отчёте.
		return nil, err
	}
	if err != nil {
		s.retryDeviceReportBatchOneByOne(ctx, deviceID, todo, errs, err)
		return errs, nil
	}
	// После коммита — по той же причине, что и в Send.
	if enqueue {
		s.wakeDispatch()
	}
	if applied > 0 {
		s.notifyUser(ctx, userID)
	}
	return errs, nil
}

// deviceReportItem — отчёт, прошедший чтения до транзакции и ждущий записи.
type deviceReportItem struct {
	idx       int // позиция в исходной пачке: туда ляжет исход
	params    UpdateDeviceTookParams
	simTookID *uuid.UUID
}

// checkDeviceReportBatch — чтения до транзакции по каждому отчёту пачки. Доменный отказ и
// «писать нечего» кладутся в errs[i], в todo попадают только отчёты к записи. err — отказ всей
// пачки: БД недоступна или клиент ушёл (таймаут, обрыв), читать и писать дальше некому.
func (s *SmsService) checkDeviceReportBatch(ctx context.Context, userID, deviceID uuid.UUID, reports []DeviceReport, errs []error) (todo []deviceReportItem, err error) {
	for i, r := range reports {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := UpdateDeviceTookParams{SmsID: r.SmsID, UserID: userID, DeviceID: deviceID, SimSlot: r.SimSlot, SimID: r.SimID, Status: r.Status, Error: r.Error}
		simTookID, skip, err := s.checkDeviceReport(ctx, p)
		if errors.Is(err, apperr.ErrDBUnavailable) {
			return nil, err
		}
		if err != nil || skip {
			errs[i] = err
			continue
		}
		todo = append(todo, deviceReportItem{i, p, simTookID})
	}
	return todo, nil
}

// writeDeviceReportBatch пишет отчёты одной транзакцией. applied — сколько строк изменено,
// enqueue — поставлена ли задача на проход, то есть будить ли воркер после коммита. При err
// оба значения не имеют смысла: транзакция откатилась.
func (s *SmsService) writeDeviceReportBatch(ctx context.Context, userID, deviceID uuid.UUID, todo []deviceReportItem, owner *uuid.UUID) (applied int, enqueue bool, err error) {
	// Строки блокируются в одном порядке: параллельная пачка или отмена из панели не сцепятся.
	slices.SortFunc(todo, func(a, b deviceReportItem) int { return bytes.Compare(a.params.SmsID[:], b.params.SmsID[:]) })
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		for _, it := range todo {
			updated, err := s.smsRepo.UpdateDeviceTook(ctx, it.params.SmsID, deviceID, it.simTookID, it.params.Status, it.params.Error)
			if err != nil {
				return err
			}
			if updated == nil {
				continue // SMS этому устройству не выдана: писать и оповещать нечего
			}
			applied++
			enqueue = enqueue || (owner != nil && freesSeat(it.params.Status))
			if err := s.enqueueWebhook(ctx, userID, WebhookEventSmsStatus, updated); err != nil {
				return err
			}
		}
		if enqueue {
			return s.enqueueTask(ctx, *owner)
		}
		return nil
	})
	return applied, enqueue, err
}

// retryDeviceReportBatchOneByOne: непредвиденная ошибка записи откатила пачку целиком.
// Отчёты повторяются по одному, каждый в своей транзакции: ошибка достаётся только
// отравленному, а не всей очереди агента, которая иначе повторяла бы ту же пачку вечно.
func (s *SmsService) retryDeviceReportBatchOneByOne(ctx context.Context, deviceID uuid.UUID, todo []deviceReportItem, errs []error, cause error) {
	logger.Ctx(ctx, s.log).Error("device report batch rolled back, retrying one by one",
		zap.String("device_id", deviceID.String()), zap.Int("reports", len(todo)), zap.Error(cause))
	for _, it := range todo {
		errs[it.idx] = s.UpdateDeviceTook(ctx, it.params)
	}
}

// checkDeviceReport — чтения до транзакции: сим, текущий статус и допустимость перехода.
// skip — статус уже такой, писать нечего.
func (s *SmsService) checkDeviceReport(ctx context.Context, p UpdateDeviceTookParams) (simTookID *uuid.UUID, skip bool, err error) {
	simTookID, err = s.resolveSimTookID(ctx, p.DeviceID, p.SimSlot, p.SimID)
	if err != nil {
		return nil, false, err
	}
	currentSms, err := s.smsRepo.FindByID(ctx, p.SmsID, p.UserID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("failed to get sms for status check", zap.Error(err))
		return nil, false, err
	}
	if currentSms.Status == p.Status {
		return nil, true, nil
	}
	if !entity.CanTransition(currentSms.Status, p.Status) {
		return nil, false, apperr.ErrInvalidSmsStatus
	}
	return simTookID, false, nil
}

// freesSeat — отчёт освобождает место у устройства и потому будит проход (триггер 2, §5):
// место освобождает только отчёт об окончании работы телефона над SMS. processing места не
// освобождает — и pending, и processing входят в занятые (§2), отчёт лишь подтверждает, что
// задача дошла. delivered/delivery_error тоже: место сервер освободил раньше, на sent, а
// ответ оператора мест не прибавляет.
func freesSeat(status entity.SmsStatus) bool {
	return status == entity.SmsStatusSent || status == entity.SmsStatusSendError
}

// deviceOwner — владелец устройства, которому ставится задача на проход. Область прохода —
// весь парк, а не отчитавшееся устройство: изменение локально, но широкий проход здесь самое
// дешёвое самолечение, он разбирает состояние «у соседа есть места, а работа стоит» (§5).
// nil — владельца не нашли, проход пропускается. Читается до транзакции: это чтение, и
// держать ради него транзакцию незачем.
func (s *SmsService) deviceOwner(ctx context.Context, deviceID uuid.UUID) *uuid.UUID {
	owner, err := s.deviceLookup.FindUserIDByDeviceID(ctx, deviceID)
	if err != nil || owner == nil {
		logger.Ctx(ctx, s.log).Warn("device owner lookup failed, skipping dispatch",
			zap.String("device_id", deviceID.String()), zap.Error(err))
		return nil
	}
	return owner
}

func (s *SmsService) resolveSimTookID(ctx context.Context, deviceID uuid.UUID, simSlot *int32, simID *string) (*uuid.UUID, error) {
	if simSlot != nil {
		sim, err := s.simFinder.GetByDeviceAndSlot(ctx, deviceID, *simSlot)
		if err != nil {
			return nil, nil
		}
		return &sim.ID, nil
	}
	if simID != nil && *simID != "" {
		parsed, err := uuid.Parse(*simID)
		if err != nil {
			return nil, apperr.ErrInvalidSimID
		}
		return &parsed, nil
	}
	return nil, nil
}

// CreateIncoming создаёт запись входящего SMS.
func (s *SmsService) CreateIncoming(ctx context.Context, userID, deviceID uuid.UUID, simID *uuid.UUID, phone, message string) (*entity.Sms, error) {
	sms, err := s.smsRepo.CreateIncoming(ctx, userID, deviceID, simID, phone, message)
	if err != nil {
		return nil, err
	}
	s.emitWebhook(ctx, userID, WebhookEventSmsReceived, sms)
	s.notifyUser(ctx, userID)
	return sms, nil
}

// CreateIncomingBatch создаёт несколько входящих SMS за раз.
//
// Панели уходит одно событие на весь батч (уведомление идемпотентно, и полусотня
// входящих не должна превращаться в полсотню перечитываний), вебхукам — по одному
// на SMS: схлопывание здесь означало бы потерю сообщений, потому что вебхук везёт
// сущность, а не «перечитай всё».
func (s *SmsService) CreateIncomingBatch(ctx context.Context, userID, deviceID uuid.UUID, items []IncomingItem) error {
	created, err := s.smsRepo.CreateIncomingBatch(ctx, userID, deviceID, items)
	if err != nil {
		return err
	}
	for _, sms := range created {
		s.emitWebhook(ctx, userID, WebhookEventSmsReceived, sms)
	}
	s.notifyUser(ctx, userID)
	return nil
}
