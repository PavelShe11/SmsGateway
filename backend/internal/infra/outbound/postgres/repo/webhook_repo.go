package repo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/entity"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type WebhookRepo struct {
	q *sqlcdb.Queries
}

func NewWebhookRepo(db sqlcdb.DBTX) *WebhookRepo {
	return &WebhookRepo{q: sqlcdb.New(db)}
}

func mapWebhook(row sqlcdb.Webhook) *entity.Webhook {
	w := &entity.Webhook{
		ID:        row.ID,
		UserID:    row.UserID,
		URL:       row.Url,
		Events:    row.Events,
		IsActive:  row.IsActive,
		CreatedAt: row.CreatedAt,
	}
	if row.LastStatusCode.Valid {
		w.LastStatusCode = &row.LastStatusCode.Int32
	}
	if row.LastAttemptAt.Valid {
		w.LastAttemptAt = &row.LastAttemptAt.Time
	}
	return w
}

func (r *WebhookRepo) FindAllByUserID(ctx context.Context, userID uuid.UUID) ([]*entity.Webhook, error) {
	rows, err := r.q.FindAllWebhooksByUserID(ctx, userID)
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	hooks := make([]*entity.Webhook, 0, len(rows))
	for _, row := range rows {
		hooks = append(hooks, mapWebhook(row))
	}
	return hooks, nil
}

func (r *WebhookRepo) CountByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	v, err := r.q.CountWebhooksByUserID(ctx, userID)
	return v, postgres.WrapUnavailable(err)
}

// Create переводит нарушение уникального индекса в доменную ошибку: гонку двух
// параллельных созданий на один URL проверкой "сначала посмотреть, потом
// вставить" не закрыть, а индекс закрывает её по построению.
func (r *WebhookRepo) Create(ctx context.Context, userID uuid.UUID, url string, events []string) (*entity.Webhook, error) {
	row, err := r.q.CreateWebhook(ctx, sqlcdb.CreateWebhookParams{
		UserID: userID,
		Url:    url,
		Events: events,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, apperr.ErrWebhookURLTaken
		}
		return nil, postgres.WrapUnavailable(err)
	}
	return mapWebhook(row), nil
}

func (r *WebhookRepo) SetActive(ctx context.Context, id, userID uuid.UUID, isActive bool) error {
	return postgres.WrapUnavailable(r.q.UpdateWebhookIsActive(ctx, sqlcdb.UpdateWebhookIsActiveParams{
		IsActive: isActive,
		ID:       id,
		UserID:   userID,
	}))
}

func (r *WebhookRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	return postgres.WrapUnavailable(r.q.DeleteWebhook(ctx, sqlcdb.DeleteWebhookParams{ID: id, UserID: userID}))
}

func (r *WebhookRepo) UpdateEvents(ctx context.Context, id, userID uuid.UUID, events []string) (*entity.Webhook, error) {
	row, err := r.q.UpdateWebhookEvents(ctx, sqlcdb.UpdateWebhookEventsParams{ID: id, UserID: userID, Events: events})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.ErrWebhookNotFound
	}
	if err != nil {
		return nil, postgres.WrapUnavailable(err)
	}
	return mapWebhook(row), nil
}
