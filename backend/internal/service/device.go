package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type DeviceRepository interface {
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error)
	FindByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error)
	// FindByIDRaw возвращает устройство без фильтра по владельцу — нужен для auth-путей,
	// где текущий владелец сессии ещё неизвестен на момент лукапа.
	FindByIDRaw(ctx context.Context, id uuid.UUID) (*entity.Device, error)
	UpdateSettings(ctx context.Context, id, userID uuid.UUID, isActive *bool, clearDefaultSim bool, defaultSimID *uuid.UUID, name *string, queueCapacity *int32, balancerWeight *int32) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	Create(ctx context.Context, userID uuid.UUID, shortID, androidID string) (*entity.Device, error)
	// ProvisionSettings заводит настройки пары (устройство, пользователь), если их ещё
	// нет; существующие оставляет нетронутыми — на этом держится восстановление.
	ProvisionSettings(ctx context.Context, deviceID, userID uuid.UUID, name string) error
	FindByAndroidID(ctx context.Context, androidID string) (*entity.Device, error)
	FindUserIDByDeviceID(ctx context.Context, deviceID uuid.UUID) (*uuid.UUID, error)
	SetOwner(ctx context.Context, deviceID uuid.UUID, userID *uuid.UUID) error
	UpdateHeartbeat(ctx context.Context, id uuid.UUID, battery int32, isCharging bool, agentVersion, androidVersion *string) (bool, error)
	SetOnline(ctx context.Context, id, connID uuid.UUID, instanceID string) error
	SetOffline(ctx context.Context, id, connID uuid.UUID) (bool, error)
}

type DeviceSessionRepository interface {
	Upsert(ctx context.Context, deviceID, userID uuid.UUID, tokenHash string) (*entity.DeviceSession, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*entity.DeviceSession, error)
}

// UnbindStrategyReader — только чтение выбранной пользователем стратегии для pending SMS
// при отвязке устройства (см. Task 6 / UnbindDevice). Реализуется тем же *repo.UserRepo,
// что и UnbindStrategyRepository в service/user.go.
type UnbindStrategyReader interface {
	GetUnbindStrategy(ctx context.Context, userID uuid.UUID) (string, error)
}

type BindingSessionRepository interface {
	Create(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*entity.DeviceBindingSession, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entity.DeviceBindingSession, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type SimRepository interface {
	Upsert(ctx context.Context, deviceID uuid.UUID, slot int32, operator string, carrierID *int32, phoneNumber *string) (entity.Sim, error)
	GetByDeviceID(ctx context.Context, deviceID uuid.UUID) ([]entity.Sim, error)
	GetByPhoneNumber(ctx context.Context, phoneNumber string) (entity.Sim, error)
	Release(ctx context.Context, id, expectedDeviceID uuid.UUID) (bool, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// UnbindSmsRepository — retention/strategy-операции над SMS при отвязке: отдельно для
// адресованных устройству (sms.device_id/device_took_id) и для адресованных конкретной
// SIM (sms.sim_id/sim_took_id). Один интерфейс, а не два симметричных: потребитель
// ровно один — DeviceService, и в DI обе половины приходят одним и тем же *repo.SmsRepo,
// так что делить тут нечего.
type UnbindSmsRepository interface {
	DeviceHasAnySms(ctx context.Context, deviceID uuid.UUID) (bool, error)
	ApplyUnbindStrategy(ctx context.Context, deviceID, userID uuid.UUID, strategy string) error
	SimHasAnySms(ctx context.Context, simID uuid.UUID) (bool, error)
	ApplySimUnbindStrategy(ctx context.Context, simID, userID uuid.UUID, strategy string) error
	// FindStaleAnchorOwners — бывшие владельцы, чей device-якорь (§19) указывает на
	// deviceID, кроме excludeUserID (нового владельца). Единственный потребитель —
	// триггер 6a: BindDeviceByID зовёт это ТОЛЬКО при переиспользовании существующей
	// строки devices.
	FindStaleAnchorOwners(ctx context.Context, deviceID, excludeUserID uuid.UUID) ([]uuid.UUID, error)
	// FindStaleSimAnchorOwners — зеркально FindStaleAnchorOwners, но по requested_sim_id.
	// Единственный потребитель — триггер 6b: syncSims зовёт это только для SIM, которых
	// не было на устройстве в предыдущем heartbeat-цикле.
	FindStaleSimAnchorOwners(ctx context.Context, simID, excludeUserID uuid.UUID) ([]uuid.UUID, error)
}

// DeviceConnectionNotifier — часть sender.Ws, нужная сервису чтобы отправить
// актуальный конфиг и состояние устройству сразу после подключения.
type DeviceConnectionNotifier interface {
	SendConfig(deviceID, userID uuid.UUID, panelURL, version, name string, queueCapacity int32)
	SendDeviceState(deviceID uuid.UUID, isActive bool)
}

type DeviceService struct {
	deviceRepo  DeviceRepository
	bindingRepo BindingSessionRepository
	simRepo     SimRepository
	smsRepo     UnbindSmsRepository
	signals     SignalPublisher
	notifier    DeviceConnectionNotifier
	sessionRepo DeviceSessionRepository
	userRepo    UnbindStrategyReader
	locator     DeviceLocator
	events      UserEventPublisher
	webhooks    WebhookEnqueuer
	instanceID  string
	panelURL    string
	version     string
	log         *zap.Logger
}

// DeviceDeps — зависимости DeviceService. Структурой, а не позиционными аргументами:
// их одиннадцать, тесты подставляют осмысленными лишь одну-две, а остальные nil — в
// позиционном вызове это вырождается в цепочку nil, где перепутанный порядок компилятор
// уже не ловит.
type DeviceDeps struct {
	DeviceRepo  DeviceRepository
	BindingRepo BindingSessionRepository
	SimRepo     SimRepository
	SmsRepo     UnbindSmsRepository
	Signals     SignalPublisher
	Notifier    DeviceConnectionNotifier
	SessionRepo DeviceSessionRepository
	UserRepo    UnbindStrategyReader
	// Locator — «держит ли этот инстанс сокет устройства прямо сейчас», нужен PushConfig,
	// чтобы не писать в чужой сокет при исполнении сигнала config (тот же интерфейс, что и
	// у SmsService, объявлен один раз в service/sms.go).
	Locator DeviceLocator
	// Events — публикация device-события пользователю на изменения, заметные в панели:
	// онлайн/офлайн, настройки, привязка/отвязка (см. service/event.go).
	Events UserEventPublisher
	// Webhooks — постановка device:register/device:delete в очередь доставки (Task 6).
	Webhooks WebhookEnqueuer
	// InstanceID — идентичность текущего инстанса backend'а, пишется вместе с
	// online_conn_id в SetOnline, чтобы по устройству можно было узнать, какой инстанс
	// держит его WS-сокет прямо сейчас.
	InstanceID string
	// PanelURL/Version — то, что сервис пушит устройству вместе с конфигом (Connect,
	// EditDevice). Берутся из config.Config при сборке DI, а не прокидываются как
	// параметры метода: это зависимость сервиса от окружения, а не от вызывающего handler'а.
	PanelURL string
	Version  string
	Log      *zap.Logger
}

func NewDeviceService(d DeviceDeps) *DeviceService {
	return &DeviceService{
		deviceRepo:  d.DeviceRepo,
		bindingRepo: d.BindingRepo,
		simRepo:     d.SimRepo,
		smsRepo:     d.SmsRepo,
		signals:     d.Signals,
		notifier:    d.Notifier,
		sessionRepo: d.SessionRepo,
		userRepo:    d.UserRepo,
		locator:     d.Locator,
		events:      d.Events,
		webhooks:    d.Webhooks,
		instanceID:  d.InstanceID,
		panelURL:    d.PanelURL,
		version:     d.Version,
		log:         d.Log.Named("device-service"),
	}
}

// notifyUser публикует device-событие для панели пользователя. Fire-and-forget — как и
// прочие уведомления в этом сервисе (см. signals.Publish выше): ошибка логируется и не
// прерывает уже состоявшуюся операцию.
func (s *DeviceService) notifyUser(ctx context.Context, userID uuid.UUID) {
	if err := s.events.Publish(ctx, EventDevice, userID); err != nil {
		logger.Ctx(ctx, s.log).Warn("publish device event failed",
			zap.String("user_id", userID.String()), zap.Error(err))
	}
}

// emitWebhook ставит событие в очередь доставки. Ошибка логируется и не
// прерывает операцию — по той же причине, что и в notifyUser. webhooks == nil в
// тестах, которым доставка не важна — тогда ставить нечего.
func (s *DeviceService) emitWebhook(ctx context.Context, userID uuid.UUID, event string, device *entity.Device) {
	if s.webhooks == nil {
		return
	}
	if err := s.webhooks.EnqueueDevice(ctx, userID, event, device); err != nil {
		logger.Ctx(ctx, s.log).Warn("enqueue webhook delivery failed",
			zap.String("event", event), zap.String("user_id", userID.String()), zap.Error(err))
	}
}

// notifyBound уведомляет ровно тот диалог привязки, что открыл эту сессию: kind несёт
// sessionID, а не общий EventDevice, поэтому доставляется точечно, а не всем открытым
// диалогам привязки пользователя разом. Раскрытия чужих sessionID нет: EventBus всё
// равно доставляет только подписчикам этого userID, а подписаться под чужим userID
// нельзя — Stream берёт userID из cookie сессии, а не из URL/kind (см. events.go).
// Вызывается ТОЛЬКО из веток успеха BindDeviceByID — ветка истечения сессии этот
// хелпер не зовёт, поэтому диалог не закрывается по истечении, только по факту
// реальной привязки.
func (s *DeviceService) notifyBound(ctx context.Context, sessionID, userID, deviceID uuid.UUID) {
	payload, err := json.Marshal(struct {
		DeviceID string `json:"deviceId"`
	}{DeviceID: deviceID.String()})
	if err != nil {
		logger.Ctx(ctx, s.log).Warn("marshal bound event payload failed", zap.Error(err))
		return
	}
	if err := s.events.PublishWithData(ctx, "bound:"+sessionID.String(), userID, string(payload)); err != nil {
		logger.Ctx(ctx, s.log).Warn("publish bound event failed",
			zap.String("session_id", sessionID.String()), zap.Error(err))
	}
}

func (s *DeviceService) ListDevices(ctx context.Context, userID uuid.UUID) ([]*entity.Device, error) {
	return s.deviceRepo.FindAllByUserID(ctx, userID)
}

func (s *DeviceService) GetByID(ctx context.Context, id, userID uuid.UUID) (*entity.Device, error) {
	return s.deviceRepo.FindByID(ctx, id, userID)
}

// Границы ёмкости очереди (§2 docs/sms-dispatch-design.md). Дублируют CHECK в миграции
// намеренно: пользователь должен получить понятную ошибку с текстом, а не 500 от
// нарушения constraint'а.
const (
	minQueueCapacity = 1
	maxQueueCapacity = 200

	minBalancerWeight = 1
	maxBalancerWeight = 100
)

// EditDevice — defaultSimID: nil значит "не менять", "" значит "сбросить в авто",
// непустая строка — новый sim_id (должен быть валидным UUID). Строковый wire-формат
// разбирается здесь, а не в handler'е — та же граница ответственности, что и у
// resolveSimTookID для sim_id в SmsService.
// EditDevice возвращает dispatchNeeded — признак того, что изменение освободило парку
// места и требует прохода диспетчеризации (триггеры 4 и 5, §5 docs/sms-dispatch-design.md).
// Сам проход отсюда не запускается: SmsService — сервис того же слоя, и звать его вправе
// только вызывающая сторона этажом выше (см. DeviceSmsDispatcher в handler/devices.go).
func (s *DeviceService) EditDevice(ctx context.Context, id, userID uuid.UUID, isActive *bool, defaultSimID *string, name *string, queueCapacity *int32, balancerWeight *int32) (bool, error) {
	if queueCapacity != nil && (*queueCapacity < minQueueCapacity || *queueCapacity > maxQueueCapacity) {
		return false, apperr.ErrInvalidQueueCapacity
	}
	// Ноль запрещён намеренно: исключение устройства делает is_active (§2, §4).
	if balancerWeight != nil && (*balancerWeight < minBalancerWeight || *balancerWeight > maxBalancerWeight) {
		return false, apperr.ErrInvalidBalancerWeight
	}

	var clear bool
	var simID *uuid.UUID
	if defaultSimID != nil {
		if *defaultSimID == "" {
			clear = true
		} else {
			parsed, err := uuid.Parse(*defaultSimID)
			if err != nil {
				return false, apperr.ErrInvalidSimID
			}
			simID = &parsed
		}
	}

	// Оба триггера срабатывают на ПЕРЕХОДЕ, а не на самом факте присланного поля (§5):
	// повторное включение активного телефона исполнителей не добавляет, снижение ёмкости
	// мест не освобождает. Прежнее состояние читается только когда есть что сравнивать —
	// переименованию лишний SELECT ни к чему.
	var dispatchNeeded bool
	if isActive != nil || queueCapacity != nil {
		before, err := s.deviceRepo.FindByID(ctx, id, userID)
		if err != nil {
			return false, err
		}
		activating := isActive != nil && *isActive && !before.IsActive
		capacityGrew := queueCapacity != nil && *queueCapacity > before.QueueCapacity
		dispatchNeeded = activating || capacityGrew
	}

	if err := s.deviceRepo.UpdateSettings(ctx, id, userID, isActive, clear, simID, name, queueCapacity, balancerWeight); err != nil {
		return false, err
	}
	s.notifyUser(ctx, userID)

	// PATCH мог прийти на инстанс, который сокетом устройства не владеет: конфиг и
	// device_state уходят через сигнал, а не в свой notifier напрямую — иначе телефон,
	// подключённый к соседнему инстансу, ничего бы не получил. Отдельного сигнала на
	// каждое поле нет: телефон принимает оба события независимо, и лишнее — это одно
	// сообщение в сокет, а не ветка в протоколе.
	if isActive != nil || queueCapacity != nil || name != nil {
		if err := s.signals.Publish(ctx, SignalConfig, id); err != nil {
			logger.Ctx(ctx, s.log).Warn("publish config signal failed",
				zap.String("device_id", id.String()), zap.Error(err))
		}
	}
	// balancerWeight намеренно не уходит устройству ни через SendConfig, ни через
	// SendDeviceState: это настройка сервера, до мобильного приложения она не доходит
	// вовсе (§4 docs/sms-dispatch-design.md).
	return dispatchNeeded, nil
}

// PushConfig — исполнение сигнала config на инстансе-владельце сокета. Значения
// перечитываются из БД, а не едут в сигнале: пока нотификация летит, панель могла
// прислать второй PATCH, и свежая строка вернее копии, снятой до записи.
func (s *DeviceService) PushConfig(ctx context.Context, deviceID uuid.UUID) {
	if _, local := s.locator.Get(deviceID); !local {
		return
	}
	device, err := s.deviceRepo.FindByIDRaw(ctx, deviceID)
	if err != nil || device.UserID == nil {
		return // отвязано или исчезло, пока сигнал летел
	}
	s.notifier.SendConfig(device.ID, *device.UserID, s.panelURL, s.version, device.Name, device.QueueCapacity)
	s.notifier.SendDeviceState(device.ID, device.IsActive)
}

func (s *DeviceService) releaseSim(ctx context.Context, simID, fromDeviceID, userID uuid.UUID, strategy string) error {
	released, err := s.simRepo.Release(ctx, simID, fromDeviceID)
	if err != nil {
		return err
	}
	if !released {
		return nil // уже переехала на другое устройство параллельным heartbeat
	}

	if err := s.smsRepo.ApplySimUnbindStrategy(ctx, simID, userID, strategy); err != nil {
		logger.Ctx(ctx, s.log).Error("apply sim unbind strategy failed", zap.String("sim_id", simID.String()), zap.Error(err))
		return err
	}

	used, err := s.smsRepo.SimHasAnySms(ctx, simID)
	if err != nil {
		return err
	}
	if !used {
		return s.simRepo.Delete(ctx, simID)
	}
	return nil
}

// UnbindDevice отвязывает устройство от аккаунта (переименован из DeleteDevice — операция
// почти всегда отвязка, а не физическое удаление, имя должно говорить правду о том, что
// реально происходит; см. также docs/plans/2026-07-23-device-unbind-sessions.md Task 6 для
// истории решения "удалять физически или отвязывать"). Все SIM, которые сейчас на этом
// устройстве, каскадно освобождаются той же стратегией — устройство может сломаться и
// никогда больше не прислать heartbeat, поэтому явная отвязка — единственный
// детерминированный способ освободить их для другого аккаунта (см. Architecture плана).
func (s *DeviceService) UnbindDevice(ctx context.Context, deviceID, userID uuid.UUID) error {
	// Снимок берётся до отвязки: обеим веткам ниже (физическое удаление и просто
	// снятие владельца) нужно тело для device:delete, а после мутации строка либо
	// исчезла, либо принадлежит уже другому запросу.
	snapshot, err := s.deviceRepo.FindByID(ctx, deviceID, userID)
	if err != nil {
		return err
	}

	strategy, err := s.userRepo.GetUnbindStrategy(ctx, userID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("get unbind strategy failed, defaulting to reassign", zap.Error(err))
		strategy = "reassign"
	}
	if err := s.smsRepo.ApplyUnbindStrategy(ctx, deviceID, userID, strategy); err != nil {
		logger.Ctx(ctx, s.log).Error("apply unbind strategy failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return err
	}

	sims, err := s.simRepo.GetByDeviceID(ctx, deviceID)
	if err != nil {
		logger.Ctx(ctx, s.log).Error("list sims for device unbind failed", zap.String("device_id", deviceID.String()), zap.Error(err))
		return err
	}
	for _, sim := range sims {
		if err := s.releaseSim(ctx, sim.ID, deviceID, userID, strategy); err != nil {
			logger.Ctx(ctx, s.log).Error("release sim on device unbind failed", zap.String("sim_id", sim.ID.String()), zap.Error(err))
		}
	}

	used, err := s.smsRepo.DeviceHasAnySms(ctx, deviceID)
	if err != nil {
		return err
	}

	if !used {
		if err := s.deviceRepo.Delete(ctx, deviceID, userID); err != nil {
			return err
		}
		if err := s.signals.Publish(ctx, SignalKick, deviceID); err != nil {
			logger.Ctx(ctx, s.log).Warn("publish kick signal failed",
				zap.String("device_id", deviceID.String()), zap.Error(err))
		}
		s.emitWebhook(ctx, userID, WebhookEventDeviceDelete, snapshot)
		s.notifyUser(ctx, userID)
		return nil
	}

	if err := s.deviceRepo.SetOwner(ctx, deviceID, nil); err != nil {
		return err
	}
	if err := s.signals.Publish(ctx, SignalKick, deviceID); err != nil {
		logger.Ctx(ctx, s.log).Warn("publish kick signal failed",
			zap.String("device_id", deviceID.String()), zap.Error(err))
	}
	s.emitWebhook(ctx, userID, WebhookEventDeviceDelete, snapshot)
	s.notifyUser(ctx, userID)
	return nil
}

// CreateBindingSession открывает сессию привязки устройства, действительную 10 минут.
func (s *DeviceService) CreateBindingSession(ctx context.Context, userID uuid.UUID) (*entity.DeviceBindingSession, error) {
	expiresAt := time.Now().Add(10 * time.Minute)
	return s.bindingRepo.Create(ctx, userID, expiresAt)
}

const legacyBuggyAndroidID = "9774d56d682e549c"

// BindDeviceByID валидирует сессию привязки по UUID. Если передан android_id и по нему уже
// есть физическая строка devices — переиспользует её (одна запись на физическое железо,
// см. docs/plans/2026-07-23-device-unbind-sessions.md), выпуская новую device_sessions запись
// для текущего аккаунта, иначе создаёт новую строку devices.
func (s *DeviceService) BindDeviceByID(ctx context.Context, bindingID uuid.UUID, name, androidID string) (*entity.Device, string, []uuid.UUID, error) {
	session, err := s.bindingRepo.FindByID(ctx, bindingID)
	if err != nil {
		return nil, "", nil, apperr.ErrNotFound
	}
	if time.Now().After(session.ExpiresAt) {
		_ = s.bindingRepo.Delete(ctx, session.ID)
		return nil, "", nil, apperr.ErrNotFound
	}

	if androidID != "" && androidID != legacyBuggyAndroidID {
		existing, err := s.deviceRepo.FindByAndroidID(ctx, androidID)
		if err == nil {
			// Устройство уже привязано к ДРУГОМУ аккаунту — бинд запрещён (защита от угона).
			// Разрешено, только если оно ничьё (user_id IS NULL, уже отвязано) либо это тот же
			// аккаунт (re-pair/переустановка). Чужой ненулевой владелец → ошибка.
			if existing.UserID != nil && *existing.UserID != session.UserID {
				return nil, "", nil, apperr.ErrDeviceBoundToAnotherAccount
			}
			// Триггер 6a (docs/sms-dispatch-design.md §5, §19) — ЭКСКЛЮЗИВНО для этой ветки:
			// только переиспользуемая строка devices может нести чужой device-якорь, у
			// свежесозданной (ветка ниже) истории нет. УСЛОВНО: пустой список — не ошибка, а
			// нормальный исход, когда таких SMS не нашлось.
			staleOwners, err := s.smsRepo.FindStaleAnchorOwners(ctx, existing.ID, session.UserID)
			if err != nil {
				logger.Ctx(ctx, s.log).Warn("find stale anchor owners failed, skipping trigger 6a",
					zap.String("device_id", existing.ID.String()), zap.Error(err))
			}
			device, plainToken, err := s.attachSession(ctx, existing, session.UserID, name)
			if err != nil {
				return nil, "", nil, err
			}
			_ = s.bindingRepo.Delete(ctx, session.ID)
			s.emitWebhook(ctx, session.UserID, WebhookEventDeviceRegister, device)
			s.notifyUser(ctx, session.UserID)
			s.notifyBound(ctx, session.ID, session.UserID, device.ID)
			return device, plainToken, staleOwners, nil
		}
		if !errors.Is(err, apperr.ErrNotFound) {
			return nil, "", nil, err
		}
	}

	shortID, err := generateShortID()
	if err != nil {
		return nil, "", nil, err
	}
	created, err := s.deviceRepo.Create(ctx, session.UserID, shortID, androidID)
	if err != nil {
		return nil, "", nil, err
	}
	device, plainToken, err := s.attachSession(ctx, created, session.UserID, name)
	if err != nil {
		return nil, "", nil, err
	}

	_ = s.bindingRepo.Delete(ctx, session.ID)
	s.emitWebhook(ctx, session.UserID, WebhookEventDeviceRegister, device)
	s.notifyUser(ctx, session.UserID)
	s.notifyBound(ctx, session.ID, session.UserID, device.ID)

	return device, plainToken, nil, nil
}

// attachSession делает уже существующую физическую строку devices активной для userID:
// сессия для (device, userID) апсертится (новый токен выдаётся всегда), devices.user_id
// переставляется на текущего владельца, настройки пары заводятся или восстанавливаются.
func (s *DeviceService) attachSession(ctx context.Context, device *entity.Device, userID uuid.UUID, name string) (*entity.Device, string, error) {
	plainToken, err := s.createSession(ctx, device.ID, userID)
	if err != nil {
		return nil, "", err
	}
	if err := s.deviceRepo.SetOwner(ctx, device.ID, &userID); err != nil {
		return nil, "", err
	}
	// Если аккаунт уже владел этим телефоном, его прежняя строка настроек цела и
	// ON CONFLICT DO NOTHING её сохранит — это и есть восстановление. Для нового
	// владельца строки нет, и она заводится из его слепка.
	if err := s.deviceRepo.ProvisionSettings(ctx, device.ID, userID, name); err != nil {
		return nil, "", err
	}
	// Перечитываем: у пришедшей сюда сущности настройки либо чужие (её читал
	// FindByAndroidID до смены владельца), либо нулевые (её создал CreateDevice).
	fresh, err := s.deviceRepo.FindByID(ctx, device.ID, userID)
	if err != nil {
		return nil, "", err
	}
	return fresh, plainToken, nil
}

func (s *DeviceService) createSession(ctx context.Context, deviceID, userID uuid.UUID) (string, error) {
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	plainToken := hex.EncodeToString(tokenBytes)
	hash := sha256.Sum256([]byte(plainToken))
	tokenHash := hex.EncodeToString(hash[:])
	if _, err := s.sessionRepo.Upsert(ctx, deviceID, userID, tokenHash); err != nil {
		return "", err
	}
	return plainToken, nil
}

// FindByToken аутентифицирует устройство по plaintext device_token. Возвращает физическое
// устройство (UserID = текущий активный владелец, может быть nil) и сессию (UserID
// фиксирован на момент выпуска токена — именно он используется для авторизации PATCH).
func (s *DeviceService) FindByToken(ctx context.Context, token string) (*entity.Device, *entity.DeviceSession, error) {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	session, err := s.sessionRepo.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		return nil, nil, err
	}
	device, err := s.deviceRepo.FindByIDRaw(ctx, session.DeviceID)
	if err != nil {
		return nil, nil, err
	}
	return device, session, nil
}

// UpdateHeartbeat обновляет статус устройства и синхронизирует его SIM: claim/reject/move
// для присланных карт (см. syncSims), затем диффует результат против прежнего состояния,
// чтобы обнаружить физически вынутые SIM и освободить их (releaseSim, Task 2). Панель читает
// актуальный список SIM напрямую из таблицы sims (живой подзапрос в FindDeviceByID и т.п.),
// поэтому здесь ничего кэшировать в devices не нужно — источник истины один.
func (s *DeviceService) UpdateHeartbeat(ctx context.Context, deviceID uuid.UUID, battery int32, isCharging bool, simList []entity.SimInfo, agentVersion, androidVersion *string) ([]uuid.UUID, error) {
	userID, err := s.deviceRepo.FindUserIDByDeviceID(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	var staleOwners []uuid.UUID
	if userID != nil {
		// Устройство отвязано (userID == nil) — SIM синк пропускаем: их уже освободила отвязка.
		staleOwners, err = s.syncSims(ctx, deviceID, *userID, simList)
		if err != nil {
			logger.Ctx(ctx, s.log).Error("sim sync failed", zap.Error(err))
		}
	}
	online, err := s.deviceRepo.UpdateHeartbeat(ctx, deviceID, battery, isCharging, agentVersion, androidVersion)
	if err != nil {
		return nil, err
	}
	if !online {
		// Heartbeat пришёл по живому сокету, а в БД устройство offline: строку сняли мимо
		// этого соединения (pg_cron счёл инстанс мёртвым) либо Connect не записался.
		// В online ведёт один путь — Connect, поэтому сокет рвётся, и агент входит заново.
		if err := s.signals.Publish(ctx, SignalKick, deviceID); err != nil {
			logger.Ctx(ctx, s.log).Warn("publish kick signal failed",
				zap.String("device_id", deviceID.String()), zap.Error(err))
		}
	}
	// userID — из реестра сокетов, а не из userID выше: heartbeat пришёл по сокету этого
	// инстанса, значит устройство в реестре уже есть, и лишний запрос в БД не нужен.
	if id, ok := s.locator.Get(deviceID); ok {
		s.notifyUser(ctx, id)
	}
	return staleOwners, nil
}

// syncSims разбирает присланный heartbeat-список SIM устройства deviceID (владелец —
// userID): для каждой карты решает claim/reject/move, затем для карт, которые раньше
// числились за этим устройством, а в новом списке пропали — освобождает их (releaseSim).
//
// ponytail: claim не транзакционный — при одновременном heartbeat от двух устройств за
// одну и ту же SIM возможна гонка "кто записал последним". Ущерб ограничен одним
// 30-секундным циклом heartbeat (следующий цикл сам себя исправляет), не постоянной
// потерей владения. Апгрейд — SELECT ... FOR UPDATE по phone_number перед решением, если
// станет критично на практике.
func (s *DeviceService) syncSims(ctx context.Context, deviceID, userID uuid.UUID, simList []entity.SimInfo) ([]uuid.UUID, error) {
	before, err := s.simRepo.GetByDeviceID(ctx, deviceID)
	if err != nil {
		return nil, err
	}

	confirmed, staleOwners := s.confirmSims(ctx, deviceID, userID, simList, before)

	var strategy string
	for _, old := range before {
		if confirmed[old.ID] {
			continue
		}
		if strategy == "" {
			strategy, err = s.userRepo.GetUnbindStrategy(ctx, userID)
			if err != nil {
				logger.Ctx(ctx, s.log).Error("get unbind strategy failed for sim release, defaulting to reassign", zap.Error(err))
				strategy = "reassign"
			}
		}
		if err := s.releaseSim(ctx, old.ID, deviceID, userID, strategy); err != nil {
			logger.Ctx(ctx, s.log).Error("release sim failed", zap.String("sim_id", old.ID.String()), zap.Error(err))
		}
	}

	return staleOwners, nil
}

// confirmSims claim-ит/апсертит каждую присланную heartbeat'ом SIM (см. claimOrUpsertSim)
// и возвращает, какие из них подтверждены (для диффа на release в syncSims) и кого
// будить — триггер 6b (docs/sms-dispatch-design.md §5): только для SIM, которой не было
// на этом устройстве в прошлом цикле (сравнение с before) — уже стоявшая здесь SIM
// ничего не меняет и не должна будить чужой аккаунт повторно на каждый heartbeat.
//
// confirmed — SIM реально подтверждены ЭТИМ heartbeat'ом (успешный Upsert). Диф против
// before в syncSims строится по этому множеству, а не повторным чтением БД: SIM, которая
// просто отсутствует в simList, никаким Upsert'ом не трогается и осталась бы с тем же
// device_id при повторном GetByDeviceID — диф не заметил бы её пропажу.
func (s *DeviceService) confirmSims(ctx context.Context, deviceID, userID uuid.UUID, simList []entity.SimInfo, before []entity.Sim) (map[uuid.UUID]bool, []uuid.UUID) {
	beforeIDs := make(map[uuid.UUID]bool, len(before))
	for _, sim := range before {
		beforeIDs[sim.ID] = true
	}

	confirmed := make(map[uuid.UUID]bool, len(simList))
	var staleOwners []uuid.UUID
	for _, sim := range simList {
		upserted, err := s.claimOrUpsertSim(ctx, deviceID, userID, sim)
		if err != nil {
			logger.Ctx(ctx, s.log).Warn("upsert sim failed", zap.Int("slot", sim.Slot), zap.Error(err))
			continue
		}
		if upserted == nil {
			continue // чужая SIM, заявка отклонена — запись не трогаем
		}
		confirmed[upserted.ID] = true
		if beforeIDs[upserted.ID] {
			continue // уже стояла здесь прошлый цикл — не триггер 6b
		}
		owners, err := s.smsRepo.FindStaleSimAnchorOwners(ctx, upserted.ID, userID)
		if err != nil {
			logger.Ctx(ctx, s.log).Warn("find stale sim anchor owners failed, skipping trigger 6b",
				zap.String("sim_id", upserted.ID.String()), zap.Error(err))
			continue
		}
		staleOwners = append(staleOwners, owners...)
	}
	return confirmed, staleOwners
}

// claimOrUpsertSim решает claim/reject для одной присланной карты и, если она не чужая,
// апсертит её под этим устройством. Общая часть между heartbeat-синком (syncSims, полный
// снимок SIM устройства) и точечным резолвом одной SMS (ClaimSimForIncomingSms) — сама
// claim/reject-логика одинакова, различается только то, что вызывающий код делает с
// остальными SIM устройства (диффует и освобождает пропавшие, либо не трогает вовсе).
// Возвращает nil, nil, если заявка на чужой номер отклонена.
func (s *DeviceService) claimOrUpsertSim(ctx context.Context, deviceID, userID uuid.UUID, sim entity.SimInfo) (*entity.Sim, error) {
	if sim.PhoneNumber != nil && *sim.PhoneNumber != "" {
		if existing, err := s.simRepo.GetByPhoneNumber(ctx, *sim.PhoneNumber); err == nil &&
			existing.DeviceID != nil && *existing.DeviceID != deviceID {
			ownerID, err := s.deviceRepo.FindUserIDByDeviceID(ctx, *existing.DeviceID)
			if err != nil {
				logger.Ctx(ctx, s.log).Warn("resolve current sim owner failed, skipping claim", zap.Error(err))
				return nil, nil
			}
			if ownerID != nil && *ownerID != userID {
				// Чужая SIM — заявка безусловно отклоняется, запись не трогаем.
				logger.Ctx(ctx, s.log).Warn("rejected foreign sim claim",
					zap.String("phone_number", *sim.PhoneNumber),
					zap.String("claiming_device_id", deviceID.String()))
				return nil, nil
			}
		}
	}

	upserted, err := s.simRepo.Upsert(ctx, deviceID, int32(sim.Slot), sim.Operator, sim.CarrierID, sim.PhoneNumber)
	if err != nil {
		return nil, err
	}
	return &upserted, nil
}

// ClaimSimForIncomingSms резолвит SIM устройства по снимку (slot/operator/carrier/номер),
// присланному вместе с конкретной входящей SMS — тем же claim/reject, что и heartbeat.
// В отличие от heartbeat-синка снимок приходит "из первых рук" в момент получения SMS, а не
// раз в 30 секунд, поэтому не зависит от промежуточного окна устаревания таблицы sims.
// Возвращает nil, nil, если резолвить не удалось (устройство отвязано, SIM чужая) —
// вызывающий код уже трактует отсутствующий sim_took_id как "неизвестно".
func (s *DeviceService) ClaimSimForIncomingSms(ctx context.Context, deviceID uuid.UUID, sim entity.SimInfo) (*uuid.UUID, error) {
	userID, err := s.deviceRepo.FindUserIDByDeviceID(ctx, deviceID)
	if err != nil || userID == nil {
		return nil, err
	}
	upserted, err := s.claimOrUpsertSim(ctx, deviceID, *userID, sim)
	if err != nil || upserted == nil {
		return nil, err
	}
	return &upserted.ID, nil
}

// Disconnect снимает устройство с онлайна, если сокет с этим connID всё ещё за ним
// числится. Возврат false означает, что телефон уже переподключился — здесь и на
// этом инстансе делать больше нечего (в частности, панели сообщать не о чем: онлайн
// не менялся). userID приходит параметром, а не из locator: к моменту вызова реестр
// сокетов уже очищен вызывающим (controller.Disconnect выше по стеку), так что
// locator.Get здесь ничего не нашёл бы, а у вызывающего userID сессии уже под рукой.
func (s *DeviceService) Disconnect(ctx context.Context, deviceID, connID, userID uuid.UUID) (bool, error) {
	changed, err := s.deviceRepo.SetOffline(ctx, deviceID, connID)
	if err != nil || !changed {
		return changed, err
	}
	s.notifyUser(ctx, userID)
	return true, nil
}

// Connect помечает устройство онлайн и сразу пушит ему актуальные конфиг и
// device_state. WHY здесь, а не в WS-слое: "что происходит при подключении
// устройства" — это бизнес-решение, а не протокольная механика; sender.Ws
// остаётся чистым outbound-адаптером, ничего не решающим самостоятельно.
func (s *DeviceService) Connect(ctx context.Context, device *entity.Device, userID, connID uuid.UUID) error {
	if err := s.deviceRepo.SetOnline(ctx, device.ID, connID, s.instanceID); err != nil {
		return err
	}
	s.notifier.SendConfig(device.ID, userID, s.panelURL, s.version, device.Name, device.QueueCapacity)
	s.notifier.SendDeviceState(device.ID, device.IsActive)
	s.notifyUser(ctx, userID)
	return nil
}

const shortIDCharset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"

func generateShortID() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	result := make([]byte, 6)
	for i := range b {
		result[i] = shortIDCharset[int(b[i])%len(shortIDCharset)]
	}
	return string(result), nil
}
