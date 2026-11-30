package postgres

import (
	"context"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/common/metrics"

	"go.uber.org/zap"
)

// heartbeatInterval — период отметки живости текущего процесса. TTL, которым эту
// живость проверяют потребители (FindBalancerCandidates, pg_cron reaper), задаётся
// отдельно рядом с использованием как 3×heartbeatInterval (45с) — переживает один
// пропущенный тик (GC-пауза, кратковременная перегрузка БД) без ложного срабатывания.
// Если этот интервал меняется, оба потребителя нужно поправить вручную — общего
// источника константы между Go и SQL-текстом миграций/cron нет.
const heartbeatInterval = 15 * time.Second

// InstanceHeartbeatRepo — минимально нужное InstanceHeartbeat от repo.InstanceRepo.
type InstanceHeartbeatRepo interface {
	Heartbeat(ctx context.Context, id string) error
	RemoveInstance(ctx context.Context, id string) error
}

// InstanceHeartbeat владеет фоновым циклом отметки живости текущего процесса. Первая
// отметка — сразу при создании, не через interval: иначе инстанс до первого тика
// выглядел бы мёртвым для только что упавшего собрата, чьи устройства он готов принять.
type InstanceHeartbeat struct {
	repo InstanceHeartbeatRepo
	id   string
	log  *zap.Logger

	cancel context.CancelFunc
	done   chan struct{}
}

func NewInstanceHeartbeat(repo InstanceHeartbeatRepo, instanceID string, log *zap.Logger) *InstanceHeartbeat {
	ctx, cancel := context.WithCancel(context.Background())
	h := &InstanceHeartbeat{
		repo:   repo,
		id:     instanceID,
		log:    log.Named("instance-heartbeat"),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	go h.run(ctx)
	return h
}

func (h *InstanceHeartbeat) run(ctx context.Context) {
	defer close(h.done)
	h.beat(ctx)

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			h.beat(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (h *InstanceHeartbeat) beat(ctx context.Context) {
	if err := h.repo.Heartbeat(ctx, h.id); err != nil {
		metrics.InstanceHeartbeatFailures.Inc()
		h.log.Warn("heartbeat failed", zap.Error(err))
	}
}

// Close останавливает цикл и удаляет свою строку — штатный уход снимает инстанс с
// живости немедленно, не дожидаясь TTL в FindBalancerCandidates/reaper'е.
func (h *InstanceHeartbeat) Close(ctx context.Context) error {
	h.cancel()
	<-h.done
	return h.repo.RemoveInstance(ctx, h.id)
}
