package repo

import (
	"context"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
)

// InstanceRepo — таблица instances: живость backend-инстансов, отдельная от devices —
// у одного инстанса может быть много устройств, а строка живости — одна на процесс.
type InstanceRepo struct{ q *sqlcdb.Queries }

func NewInstanceRepo(db sqlcdb.DBTX) *InstanceRepo { return &InstanceRepo{q: sqlcdb.New(db)} }

func (r *InstanceRepo) Heartbeat(ctx context.Context, id string) error {
	return postgres.WrapUnavailable(r.q.Heartbeat(ctx, id))
}

func (r *InstanceRepo) RemoveInstance(ctx context.Context, id string) error {
	return postgres.WrapUnavailable(r.q.RemoveInstance(ctx, id))
}
