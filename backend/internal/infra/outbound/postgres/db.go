package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/exaring/otelpgx"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

// DSN — единственное место сборки строки подключения: кроме пула её использует
// слушатель сигналов, открывающий собственное соединение.
func DSN(cfg config.DBConfig) string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Name,
	)
}

func NewDB(config config.DBConfig, log *zap.Logger) (*sqlx.DB, error) {
	dsn := DSN(config)

	log.Info("connecting to database",
		zap.String("host", config.Host),
		zap.String("port", config.Port),
		zap.String("db", config.Name),
	)

	connCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	// Спан на каждый SQL-запрос. Без провайдера трассировки трейсер — заглушка и ничего не стоит.
	connCfg.Tracer = otelpgx.NewTracer()
	db := sqlx.NewDb(stdlib.OpenDB(*connCfg), "pgx")

	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}

	log.Info("database connection established")
	return db, nil
}

func RunMigrations(db *sqlx.DB, log *zap.Logger) error {
	log.Info("running database migrations")

	driver, err := postgres.WithInstance(db.DB, &postgres.Config{})
	if err != nil {
		return fmt.Errorf("migrate driver: %w", err)
	}
	m, err := migrate.NewWithDatabaseInstance("file:///migrations", "pgx", driver)
	if err != nil {
		return fmt.Errorf("migrate init: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate up: %w", err)
	}

	log.Info("migrations applied successfully")
	return nil
}

func InitPgCron(ctx context.Context, db *sqlx.DB) error {
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'cleanup-expired-sessions',
			'0 0 * * *',
			$$DELETE FROM sessions WHERE expires_at < NOW()$$
		)
	`); err != nil {
		return err
	}
	// Гасит is_online у устройств, чей online_instance_id не значится живым в instances
	// (TTL 45с = 3×heartbeatInterval, см. instance_heartbeat.go). NOT IN с подзапросом
	// безопасен: id в instances — TEXT PRIMARY KEY, NULL там появиться не может.
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'reap-dead-instance-devices',
			'* * * * *',
			$$UPDATE devices SET is_online = false, online_conn_id = NULL, online_instance_id = NULL
			  WHERE online_instance_id IS NOT NULL
			    AND online_instance_id NOT IN (
			      SELECT id FROM instances WHERE last_seen_at > NOW() - INTERVAL '45 seconds'
			    )$$
		)
	`); err != nil {
		return err
	}
	// Порядок с job'ом выше не важен: обе задачи фильтруют instances по свежести
	// last_seen_at, а не по факту существования строки — итог одинаков независимо от
	// того, какая из двух cron-задач в эту минуту сработала первой.
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'reap-dead-instances',
			'* * * * *',
			$$DELETE FROM instances WHERE last_seen_at < NOW() - INTERVAL '45 seconds'$$
		)
	`); err != nil {
		return err
	}
	// Очередь доставок наружу не показывается — её история нужна только воркеру,
	// и после того как строка доставлена или окончательно провалена, она мертва.
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'cleanup-webhook-deliveries',
			'0 * * * *',
			$$DELETE FROM webhook_deliveries
			  WHERE (delivered_at IS NOT NULL OR failed_at IS NOT NULL)
			    AND occurred_at < NOW() - INTERVAL '7 days'$$
		)
	`); err != nil {
		return err
	}
	// Сессии привязки: непривязанные и истёкшие уходят сразу, привязанные хранятся ещё час —
	// столько диалог, пропустивший событие bound, может узнать правду через GET /devices/connect-link/:session_id.
	// SQL продублирован в db_binding_cleanup_integration_test.go — менять вместе.
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'cleanup-binding-sessions',
			'* * * * *',
			$$DELETE FROM device_binding_sessions
			  WHERE (bound_device_id IS NULL AND expires_at < NOW())
			     OR (bound_device_id IS NOT NULL AND expires_at < NOW() - INTERVAL '1 hour')$$
		)
	`); err != nil {
		return err
	}
	// Журнал неудачных проходов: попытки не ограничены, и каждая неудача оставляет
	// строку failed — без чистки таблица росла бы бесконечно. Строки queued и running
	// не трогаются, сколько бы им ни было.
	if _, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'cleanup-dispatch-task-failures',
			'0 * * * *',
			$$DELETE FROM dispatch_tasks
			  WHERE status = 'failed' AND failed_at < NOW() - INTERVAL '7 days'$$
		)
	`); err != nil {
		return err
	}
	return nil
}
