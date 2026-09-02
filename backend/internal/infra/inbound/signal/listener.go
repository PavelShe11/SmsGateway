package signal

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

const (
	reconnectMin = time.Second
	reconnectMax = 30 * time.Second
)

// Handler — то, что делает с разобранным сигналом слой выше (Router).
type Handler interface {
	Handle(ctx context.Context, p postgres.SignalPayload)
}

// Listener владеет отдельным соединением с базой: LISTEN живёт в сессии, а
// соединение из пула database/sql вернулось бы в пул вместе с подпиской и
// раздавало бы её случайным запросам.
type Listener struct {
	dsn     string
	handler Handler
	log     *zap.Logger
}

func NewListener(dsn string, handler Handler, log *zap.Logger) *Listener {
	return &Listener{dsn: dsn, handler: handler, log: log.Named("signal-listener")}
}

// Run возвращается только по отмене контекста. Любая ошибка соединения — не выход,
// а переподключение: инстанс без слушателя молча перестаёт доставлять SMS
// устройствам, которые держит сам, и внешне выглядит здоровым.
func (l *Listener) Run(ctx context.Context) {
	backoff := reconnectMin
	for ctx.Err() == nil {
		connected, err := l.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		if connected {
			// Подписка была живой — предыдущая серия неудач роли уже не играет.
			backoff = reconnectMin
		}
		l.log.Warn("listener disconnected, reconnecting",
			zap.Duration("in", backoff), zap.Error(err))
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		if backoff *= 2; backoff > reconnectMax {
			backoff = reconnectMax
		}
	}
}

// listen возвращает connected=true, если подписка успела встать, — по этому
// признаку Run отличает «база недоступна с самого начала» от «работали и оборвались».
func (l *Listener) listen(ctx context.Context) (connected bool, err error) {
	conn, err := pgx.Connect(ctx, l.dsn)
	if err != nil {
		return false, err
	}
	defer conn.Close(context.Background())

	if _, err := conn.Exec(ctx, "LISTEN "+postgres.SignalChannel); err != nil {
		return false, err
	}
	l.log.Info("listening for signals", zap.String("channel", postgres.SignalChannel))

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return true, err
		}
		var p postgres.SignalPayload
		if err := json.Unmarshal([]byte(n.Payload), &p); err != nil {
			l.log.Warn("invalid signal payload", zap.String("payload", n.Payload), zap.Error(err))
			continue
		}
		// В отдельной горутине: обработка пишет в сокет с дедлайном записи в 10s
		// (controller.writeDeadline), и синхронный вызов останавливал бы приём
		// остальных сигналов на всё это время. Контекст отвязан от отмены — сигнал,
		// взятый в работу, дорабатывается даже если инстанс уже останавливается.
		go l.handler.Handle(context.WithoutCancel(ctx), p)
	}
}
