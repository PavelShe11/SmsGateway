package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// deadDB — пул, как в NewDB, но на порт, где никто не слушает: каждый запрос получает
// настоящую ошибку pgx «не удалось подключиться», как при остановленной БД.
func deadDB(t *testing.T) *sql.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig("postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestWrapUnavailable(t *testing.T) {
	var x int
	connErr := deadDB(t).QueryRowContext(context.Background(), "SELECT 1").Scan(&x)
	var ce *pgconn.ConnectError
	if !errors.As(connErr, &ce) {
		t.Fatalf("dead DB gave %T (%v), want *pgconn.ConnectError", connErr, connErr)
	}

	for name, tc := range map[string]struct {
		in          error
		unavailable bool
	}{
		"connect error":      {connErr, true},
		"admin shutdown":     {&pgconn.PgError{Code: "57P01"}, true},
		"connection failure": {&pgconn.PgError{Code: "08006"}, true},
		"bad conn":           {driver.ErrBadConn, true},
		"unexpected eof":     {fmt.Errorf("failed to receive message: %w", io.ErrUnexpectedEOF), true},
		"connection reset":   {&net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}, true},
		"unique violation":   {&pgconn.PgError{Code: "23505"}, false},
		"no rows":            {sql.ErrNoRows, false},
	} {
		t.Run(name, func(t *testing.T) {
			got := WrapUnavailable(tc.in)
			if errors.Is(got, apperr.ErrDBUnavailable) != tc.unavailable {
				t.Fatalf("WrapUnavailable(%v) = %v, want unavailable=%v", tc.in, got, tc.unavailable)
			}
			if !tc.unavailable && got != tc.in {
				t.Fatalf("error must pass through unchanged, got %v", got)
			}
			var pgErr *pgconn.PgError
			var connErr *pgconn.ConnectError
			if tc.unavailable && (errors.As(got, &pgErr) || errors.As(got, &connErr)) {
				t.Fatalf("driver error leaks through errors.As: %v", got)
			}
		})
	}

	if WrapUnavailable(nil) != nil {
		t.Fatal("nil must stay nil")
	}
	once := WrapUnavailable(connErr)
	if again := WrapUnavailable(once); again != once {
		t.Fatalf("second call changed the error: %v", again)
	}
}
