package repo

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
)

// newDispatchTaskRepoTx — репозиторий поверх транзакции теста. Таблица предварительно
// очищается: Claim берёт самую раннюю задачу во ВСЕЙ таблице, и чужая строка в общей
// тестовой базе подменила бы нашу. Очистка откатывается вместе с транзакцией.
//
// NOW() внутри одной транзакции не движется — сроки сравниваются с одним и тем же
// моментом, поэтому тесты не зависят от скорости выполнения.
func newDispatchTaskRepoTx(t *testing.T) (*DispatchTaskRepo, *sql.Tx, uuid.UUID) {
	t.Helper()
	q, tx := newTestTx(t)
	if _, err := tx.Exec(`DELETE FROM dispatch_tasks`); err != nil {
		t.Fatalf("clear dispatch_tasks: %v", err)
	}
	return &DispatchTaskRepo{q: q}, tx, insertUser(t, tx)
}

func countTasks(t *testing.T, tx *sql.Tx, userID uuid.UUID, status string) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM dispatch_tasks WHERE user_id = $1 AND status = $2`, userID, status,
	).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", status, err)
	}
	return n
}

// Пока задача не взята в работу, новый триггер вторую не ставит.
func TestDispatchTask_EnqueueKeepsOneQueuedPerUser(t *testing.T) {
	r, tx, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()

	for range 3 {
		if err := r.Enqueue(ctx, userID); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}

	if n := countTasks(t, tx, userID, "queued"); n != 1 {
		t.Fatalf("three triggers must leave one queued task, got %d", n)
	}
}

// Взятая задача второй раз не выдаётся; пустая очередь — nil без ошибки.
func TestDispatchTask_ClaimTakesTaskOnce(t *testing.T) {
	r, tx, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	task, err := r.Claim(ctx, time.Minute)
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	if task.UserID != userID || task.Attempts != 1 {
		t.Fatalf("got user %s attempts %d, want user %s attempts 1", task.UserID, task.Attempts, userID)
	}
	if n := countTasks(t, tx, userID, "running"); n != 1 {
		t.Fatalf("claimed task must be running, got %d running", n)
	}

	again, err := r.Claim(ctx, time.Minute)
	if err != nil || again != nil {
		t.Fatalf("leased task must not be claimed twice: task=%v err=%v", again, err)
	}
}

// Триггер во время прохода ставит новую задачу рядом с идущей, но взять её нельзя, пока
// проход не закончился: второй всё равно встал бы на лок аккаунта.
func TestDispatchTask_QueuedNextToRunningWaitsForIt(t *testing.T) {
	r, tx, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	running, err := r.Claim(ctx, time.Minute)
	if err != nil || running == nil {
		t.Fatalf("claim: task=%v err=%v", running, err)
	}

	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue next to running: %v", err)
	}
	if n := countTasks(t, tx, userID, "queued"); n != 1 {
		t.Fatalf("trigger during a pass must add a queued task, got %d", n)
	}
	if blocked, err := r.Claim(ctx, time.Minute); err != nil || blocked != nil {
		t.Fatalf("queued task must wait for the live pass: task=%v err=%v", blocked, err)
	}

	if err := r.Complete(ctx, running.ID); err != nil {
		t.Fatalf("complete: %v", err)
	}
	next, err := r.Claim(ctx, time.Minute)
	if err != nil || next == nil {
		t.Fatalf("queued task must become claimable once the pass is done: task=%v err=%v", next, err)
	}
	if next.ID == running.ID {
		t.Fatal("completed task must be gone, a new one is expected")
	}
}

// Неудачная попытка уходит в журнал, на повтор встаёт новая задача с тем же счётчиком и
// отложенным сроком. Триггер сбрасывает паузу, но не счётчик.
func TestDispatchTask_FailJournalsAndSchedulesRetry(t *testing.T) {
	r, tx, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	task, err := r.Claim(ctx, time.Minute)
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}

	if err := r.Fail(ctx, task.ID, "boom", 10*time.Minute); err != nil {
		t.Fatalf("fail: %v", err)
	}

	var lastError string
	var hasFailedAt bool
	if err := tx.QueryRow(
		`SELECT last_error, failed_at IS NOT NULL FROM dispatch_tasks WHERE id = $1 AND status = 'failed'`, task.ID,
	).Scan(&lastError, &hasFailedAt); err != nil {
		t.Fatalf("failed attempt must stay in the journal: %v", err)
	}
	if lastError != "boom" || !hasFailedAt {
		t.Fatalf("journal row: last_error=%q failed_at set=%v", lastError, hasFailedAt)
	}

	var attempts int32
	var delayed bool
	if err := tx.QueryRow(
		`SELECT attempts, next_attempt_at > NOW() FROM dispatch_tasks WHERE user_id = $1 AND status = 'queued'`, userID,
	).Scan(&attempts, &delayed); err != nil {
		t.Fatalf("retry task must be queued: %v", err)
	}
	if attempts != 1 || !delayed {
		t.Fatalf("retry task: attempts=%d delayed=%v, want attempts=1 delayed=true", attempts, delayed)
	}
	if early, err := r.Claim(ctx, time.Minute); err != nil || early != nil {
		t.Fatalf("retry must wait for its backoff: task=%v err=%v", early, err)
	}

	// Новый триггер: у SMS есть срок годности, пауза сбрасывается.
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	retried, err := r.Claim(ctx, time.Minute)
	if err != nil || retried == nil {
		t.Fatalf("trigger must reset the backoff: task=%v err=%v", retried, err)
	}
	if retried.Attempts != 2 {
		t.Fatalf("trigger must not reset the attempt counter, got %d want 2", retried.Attempts)
	}
}

// Триггер успел поставить аккаунту новую задачу, пока проход шёл и упал — второй
// ожидающей задачи не появляется: повтор сделает та, что уже стоит.
func TestDispatchTask_FailWithQueuedSiblingAddsNoSecondQueued(t *testing.T) {
	r, tx, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	task, err := r.Claim(ctx, time.Minute)
	if err != nil || task == nil {
		t.Fatalf("claim: task=%v err=%v", task, err)
	}
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue sibling: %v", err)
	}

	if err := r.Fail(ctx, task.ID, "boom", 10*time.Minute); err != nil {
		t.Fatalf("fail must not trip over the existing queued task: %v", err)
	}

	if n := countTasks(t, tx, userID, "queued"); n != 1 {
		t.Fatalf("want exactly one queued task, got %d", n)
	}
	if n := countTasks(t, tx, userID, "failed"); n != 1 {
		t.Fatalf("failed attempt must be journaled, got %d", n)
	}
	// Соседняя задача паузы не унаследовала — она поставлена триггером и идёт сразу.
	if sibling, err := r.Claim(ctx, time.Minute); err != nil || sibling == nil {
		t.Fatalf("sibling must be claimable right away: task=%v err=%v", sibling, err)
	}
}

// Инстанс взял задачу и умер: по истечении аренды её забирает другой.
func TestDispatchTask_ExpiredLeaseIsReclaimed(t *testing.T) {
	r, _, userID := newDispatchTaskRepoTx(t)
	ctx := context.Background()
	if err := r.Enqueue(ctx, userID); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// Отрицательная аренда — задача сразу просрочена, ждать в тесте не нужно.
	dead, err := r.Claim(ctx, -time.Second)
	if err != nil || dead == nil {
		t.Fatalf("claim: task=%v err=%v", dead, err)
	}

	reclaimed, err := r.Claim(ctx, time.Minute)
	if err != nil || reclaimed == nil {
		t.Fatalf("task with an expired lease must be reclaimed: task=%v err=%v", reclaimed, err)
	}
	if reclaimed.ID != dead.ID || reclaimed.Attempts != 2 {
		t.Fatalf("got task %s attempts %d, want the same task %s on attempt 2", reclaimed.ID, reclaimed.Attempts, dead.ID)
	}
}
