package service

import (
	"context"
	"github.com/PavelShe11/SmsGateway/backend/utils/logger"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Виды событий. Значение передаётся в поле event каждого элемента пакета, поэтому имена
// здесь часть внешнего контракта и меняются только с версией API.
//
// sms:created, а не sms:sent: "sent" уже занят статусом в жизненном цикле SMS, и
// событие с таким именем приезжало бы к клиенту вместе с телом, где status =
// pending, — прямое противоречие в одном запросе.
const (
	WebhookEventSmsCreated        = "sms:created"
	WebhookEventSmsStatus         = "sms:status"
	WebhookEventSmsDeleted        = "sms:deleted"
	WebhookEventSmsReceived       = "sms:received"
	WebhookEventDeviceRegister    = "device:register"
	WebhookEventDeviceDeleted     = "device:deleted"
	WebhookEventDeviceInfoUpdated = "device:info_updated"
	WebhookEventDeviceDelete      = WebhookEventDeviceDeleted
)

var webhookEvents = map[string]struct{}{
	WebhookEventSmsCreated:        {},
	WebhookEventSmsStatus:         {},
	WebhookEventSmsDeleted:        {},
	WebhookEventSmsReceived:       {},
	WebhookEventDeviceRegister:    {},
	WebhookEventDeviceDeleted:     {},
	WebhookEventDeviceInfoUpdated: {},
}

// webhookLimit — потолок подписок на аккаунт. Ограничение не про место в базе:
// каждая подписка это исходящие запросы, которые мы делаем от имени аккаунта.
const webhookLimit = 10

// verifyBodyLimit — сколько байт ответа читаем при проверке домена. Токен
// занимает 64 байта; всё, что сверх, читать незачем, а вот отдать нам гигабайт
// в ответ на GET чужой сервер вполне может.
const verifyBodyLimit = 64 << 10

// WebhookEnqueuer — постановка события в очередь доставки. Записи SMS (Send,
// UpdateStatus, UpdateDeviceTook) зовут его внутри своей транзакции: событие ставится
// вместе с изменением или не ставится вовсе. Остальные операции зовут его после записи
// и ошибку только логируют.
//
// Два метода вместо одного с any: сериализация сущности в тело вебхука — забота
// адаптера, но какую именно сущность он получит, должно быть видно в сигнатуре.
type WebhookEnqueuer interface {
	EnqueueSms(ctx context.Context, userID uuid.UUID, event string, sms *entity.Sms) error
	EnqueueDevice(ctx context.Context, userID uuid.UUID, event string, device *entity.Device) error
	EnqueueDeviceInfoIfChanged(context.Context, uuid.UUID, *entity.Device, *entity.Device) error
}

type WebhookRepository interface {
	FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Webhook, error)
	CountByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	Create(ctx context.Context, userID uuid.UUID, url string, events []string) (*entity.Webhook, error)
	UpdateEvents(ctx context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error)
	SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

type WebhookService struct {
	repo       WebhookRepository
	client     *http.Client
	signingKey []byte
	log        *zap.Logger
}

func NewWebhookService(repo WebhookRepository, client *http.Client, signingKey []byte, log *zap.Logger) *WebhookService {
	return &WebhookService{repo: repo, client: client, signingKey: signingKey, log: log.Named("webhook-service")}
}

func (s *WebhookService) List(ctx context.Context, userID uuid.UUID) ([]*entity.Webhook, error) {
	return s.repo.FindAllByUserID(ctx, userID)
}

// Credentials отдаёт пару значений для шага 2 модалки. Ничего не создаёт и не
// сохраняет: оба значения выводятся из (userID, url) и существуют ровно столько,
// сколько живёт запрос.
func (s *WebhookService) Credentials(userID uuid.UUID, rawURL string) (token, secret string, err error) {
	normalized, err := normalizeWebhookURL(rawURL)
	if err != nil {
		return "", "", err
	}
	return WebhookVerificationToken(s.signingKey, userID, normalized),
		WebhookSigningSecret(s.signingKey, userID, normalized), nil
}

// Verify отвечает строго да/нет. Причина отказа наружу не выносится намеренно:
// различая "домен не резолвится", "таймаут" и "не 200", ответ становится
// индикатором состояния чужого порта, а сам факт отказа пользователю на своём
// домене починить не мешает. Настоящая причина уходит в лог.
func (s *WebhookService) Verify(ctx context.Context, userID uuid.UUID, rawURL string) (bool, error) {
	normalized, err := normalizeWebhookURL(rawURL)
	if err != nil {
		return false, err
	}
	want := WebhookVerificationToken(s.signingKey, userID, normalized)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
	if err != nil {
		return false, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		logger.Ctx(ctx, s.log).Info("webhook verification request failed",
			zap.String("user_id", userID.String()), zap.String("url", normalized), zap.Error(err))
		return false, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		logger.Ctx(ctx, s.log).Info("webhook verification bad status",
			zap.String("user_id", userID.String()), zap.String("url", normalized),
			zap.Int("status", resp.StatusCode))
		return false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, verifyBodyLimit))
	if err != nil {
		logger.Ctx(ctx, s.log).Info("webhook verification body read failed",
			zap.String("user_id", userID.String()), zap.String("url", normalized), zap.Error(err))
		return false, nil
	}
	// Содержит, а не равно: пользователь кладёт токен в JSON, в HTML или просто
	// с переводом строки, и требовать побайтового равенства значило бы ловить
	// его на форматировании, а не на владении доменом.
	if !strings.Contains(string(body), want) {
		logger.Ctx(ctx, s.log).Info("webhook verification token mismatch",
			zap.String("user_id", userID.String()), zap.String("url", normalized))
		return false, nil
	}
	return true, nil
}

// Create проверяет URL заново, а не верит фронту: между шагом 2 модалки и
// нажатием «Создать вебхук» проходит произвольное время, и единственный момент,
// в который владение доменом что-то значит, — момент создания записи.
func (s *WebhookService) Create(ctx context.Context, userID uuid.UUID, rawURL string, events []string) (*entity.Webhook, error) {
	normalized, err := normalizeWebhookURL(rawURL)
	if err != nil {
		return nil, err
	}
	if err := validateWebhookEvents(events); err != nil {
		return nil, err
	}
	events = normalizeWebhookEvents(events)

	count, err := s.repo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count >= webhookLimit {
		return nil, apperr.ErrWebhookLimitReached
	}

	verified, err := s.Verify(ctx, userID, normalized)
	if err != nil {
		return nil, err
	}
	if !verified {
		return nil, apperr.ErrWebhookNotVerified
	}

	return s.repo.Create(ctx, userID, normalized, events)
}

func validateWebhookEvents(events []string) error {
	if len(events) == 0 {
		return apperr.ErrWebhookNoEvents
	}
	for _, event := range events {
		if _, ok := webhookEvents[event]; !ok {
			return apperr.ErrWebhookUnknownEvent
		}
	}
	return nil
}
func normalizeWebhookEvents(events []string) []string {
	normalized := make([]string, 0, len(events))
	for _, event := range events {
		if !slices.Contains(normalized, event) {
			normalized = append(normalized, event)
		}
	}
	return normalized
}
func (s *WebhookService) UpdateEvents(ctx context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error) {
	if err := validateWebhookEvents(events); err != nil {
		return nil, err
	}
	return s.repo.UpdateEvents(ctx, id, userID, normalizeWebhookEvents(events))
}

func (s *WebhookService) SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error {
	return s.repo.SetActive(ctx, id, userID, isActive)
}

func (s *WebhookService) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return s.repo.Delete(ctx, id, userID)
}

// normalizeWebhookURL приводит URL к одной форме до того, как из него выводятся
// токен и секрет. Без нормализации "https://a.io/hook" и "https://a.io/hook#x"
// дали бы разные значения и обошли бы UNIQUE (user_id, url).
func normalizeWebhookURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", apperr.ErrWebhookInvalidURL
	}
	u.Fragment = ""
	u.User = nil
	return u.String(), nil
}
