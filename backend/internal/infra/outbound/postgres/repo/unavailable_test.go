package repo

import (
	"context"
	"errors"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Полноту обёртки по всем методам проверяет grep из плана; тест — что обёртка стоит в каждой
// из форм A–D и срабатывает на настоящей ошибке pgx остановленной БД.
func TestRepos_DeadDBGivesErrDBUnavailable(t *testing.T) {
	cfg, err := pgx.ParseConfig("postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	pool := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = pool.Close() })
	db := postgres.NewTxDB(pool)

	ctx, id := context.Background(), uuid.New()
	for name, call := range map[string]func() error{
		"A SessionRepo.FindByTokenHash": func() error { _, err := NewSessionRepo(db).FindByTokenHash(ctx, "hash"); return err },
		"A ApiKeyRepo.FindAllByUserID":  func() error { _, err := NewApiKeyRepo(db).FindAllByUserID(ctx, id); return err },
		"B SessionRepo.DeleteByID":      func() error { return NewSessionRepo(db).DeleteByID(ctx, id) },
		"C UserRepo.GetUnbindStrategy":  func() error { _, err := NewUserRepo(db).GetUnbindStrategy(ctx, id); return err },
		"D DeviceRepo.UpdateHeartbeat":  func() error { _, err := NewDeviceRepo(db).UpdateHeartbeat(ctx, id, 50, false, nil, nil); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, apperr.ErrDBUnavailable) {
				t.Fatalf("got %v, want apperr.ErrDBUnavailable", err)
			}
		})
	}
}
