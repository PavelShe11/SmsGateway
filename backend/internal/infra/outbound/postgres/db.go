package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/PavelShe11/SmsGateway/backend/internal/config"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/jackc/pgx/v5/stdlib"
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

	db, err := sqlx.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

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
	_, err := db.ExecContext(ctx, `
		SELECT cron.schedule(
			'cleanup-expired-sessions',
			'0 0 * * *',
			$$DELETE FROM sessions WHERE expires_at < NOW()$$
		)
	`)
	return err
}
