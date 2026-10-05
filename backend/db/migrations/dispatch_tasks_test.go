package migrations_test

import "testing"

// На аккаунт — не больше одной ожидающей задачи, и это свойство схемы: рядом с running
// и с любым числом failed строка queued вставляется, вторая queued — нет.
func TestDispatchTasks_OnlyOneQueuedPerUser(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	userID := insertUserTx(t, tx)

	for _, status := range []string{"running", "failed", "failed", "queued"} {
		if _, err := tx.Exec(`INSERT INTO dispatch_tasks (user_id, status) VALUES ($1, $2)`, userID, status); err != nil {
			t.Fatalf("%s must be insertable next to the others: %v", status, err)
		}
	}
	// Последним: ошибка обрывает транзакцию, после неё проверять уже нечего.
	if _, err := tx.Exec(`INSERT INTO dispatch_tasks (user_id) VALUES ($1)`, userID); err == nil {
		t.Fatal("second queued task for the same user must be rejected by the unique index")
	}
}

func TestDispatchTasks_RejectsUnknownStatus(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	userID := insertUserTx(t, tx)

	if _, err := tx.Exec(`INSERT INTO dispatch_tasks (user_id, status) VALUES ($1, 'done')`, userID); err == nil {
		t.Fatal("status outside queued/running/failed must be rejected by CHECK")
	}
}

func TestDispatchTasks_DeletedWithUser(t *testing.T) {
	db := openTestDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	userID := insertUserTx(t, tx)
	if _, err := tx.Exec(`INSERT INTO dispatch_tasks (user_id) VALUES ($1)`, userID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	if _, err := tx.Exec(`DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	var left int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM dispatch_tasks WHERE user_id = $1`, userID).Scan(&left); err != nil {
		t.Fatalf("count: %v", err)
	}
	if left != 0 {
		t.Fatalf("tasks must be deleted with their user, %d left", left)
	}
}
