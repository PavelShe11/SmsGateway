package postgres

import (
	"context"
	"database/sql"

	trmsql "github.com/avito-tech/go-transaction-manager/drivers/sql/v2"
	trmcontext "github.com/avito-tech/go-transaction-manager/trm/v2/context"
	"github.com/avito-tech/go-transaction-manager/trm/v2/manager"
)

// TxDB — соединение для sqlc (sqlcdb.DBTX), которое на каждом запросе само выбирает, куда
// идти: в транзакцию из контекста, если сервис открыл её через менеджер, иначе в пул.
// Поэтому репозиторию не нужны ни отдельные транзакционные методы, ни знание о том,
// вызвали его внутри транзакции или нет.
type TxDB struct{ db *sql.DB }

func NewTxDB(db *sql.DB) TxDB { return TxDB{db: db} }

func (t TxDB) conn(ctx context.Context) trmsql.Tr {
	return trmsql.DefaultCtxGetter.DefaultTrOrDB(ctx, t.db)
}

func (t TxDB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.conn(ctx).ExecContext(ctx, query, args...)
}

func (t TxDB) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return t.conn(ctx).PrepareContext(ctx, query)
}

func (t TxDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.conn(ctx).QueryContext(ctx, query, args...)
}

func (t TxDB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.conn(ctx).QueryRowContext(ctx, query, args...)
}

// InTx сообщает, открыта ли в контексте транзакция менеджера.
func InTx(ctx context.Context) bool {
	return trmcontext.DefaultManager.Default(ctx) != nil
}

// TxManager — менеджер транзакций для сервисов (service.Transactor). Ошибку недоступной БД из
// BeginTx, Commit и Rollback, которые выполняет сам менеджер, переводит в
// apperr.ErrDBUnavailable — так же, как репозитории делают это для своих запросов.
type TxManager struct{ m *manager.Manager }

// NewTxManager — менеджер транзакций поверх пула. Настройки по умолчанию: вложенный Do
// присоединяется к уже открытой транзакции, уровень изоляции — как у базы.
func NewTxManager(db *sql.DB) *TxManager {
	return &TxManager{m: manager.Must(trmsql.NewDefaultFactory(db))}
}

func (t *TxManager) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return WrapUnavailable(t.m.Do(ctx, fn))
}
