package postgres

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/PavelShe11/SmsGateway/backend/internal/apperr"
	"github.com/jackc/pgx/v5/pgconn"
)

// WrapUnavailable переводит ошибку недоступной БД в apperr.ErrDBUnavailable, чтобы ошибка
// драйвера не уходила в бизнес-логику: текст исходной ошибки остаётся в сообщении для логов,
// а её типы через errors.As уже не достать. Прочие ошибки и nil возвращаются как есть, поэтому
// вызов безопасен на любом пути, а повторный ничего не меняет.
//
// Что отдаёт pgx v5 (через database/sql), когда БД недоступна:
//   - *pgconn.ConnectError — не удалось подключиться. Основной случай: соединение пула,
//     простоявшее дольше секунды, перед выдачей пингуется (stdlib.Conn.ResetSession),
//     мёртвое отбрасывается, и запрос уходит в новое подключение;
//   - *pgconn.PgError классов 08 (connection exception) и 57P (сервер завершает сессию,
//     например 57P01 admin_shutdown) — сервер оборвал сессию посреди запроса;
//   - driver.ErrBadConn — соединение уже мертво; так отвечают запросы транзакции после
//     обрыва: database/sql не может переложить их на другое соединение;
//   - io.ErrUnexpectedEOF, net.Error — сокет закрыт или сброшен посреди запроса.
func WrapUnavailable(err error) error {
	var connErr *pgconn.ConnectError
	var pgErr *pgconn.PgError
	var netErr net.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &connErr),
		errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57P")),
		errors.Is(err, driver.ErrBadConn),
		errors.Is(err, io.ErrUnexpectedEOF),
		errors.As(err, &netErr):
		return fmt.Errorf("%w: %v", apperr.ErrDBUnavailable, err)
	}
	return err
}
