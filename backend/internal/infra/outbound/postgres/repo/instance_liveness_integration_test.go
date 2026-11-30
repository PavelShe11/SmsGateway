package repo

import (
	"context"
	"database/sql"
	"testing"

	"github.com/PavelShe11/SmsGateway/backend/internal/infra/outbound/postgres/sqlcdb"
	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestFindBalancerCandidates_ExcludesDeviceOfDeadInstance(t *testing.T) {
	q, tx := newTestTx(t)
	userID := insertUser(t, tx)
	deadDevice := insertDevice(t, tx, &userID)
	liveDevice := insertDevice(t, tx, &userID)
	ctx := context.Background()

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: deadDevice, OnlineConnID: uuid.NullUUID{UUID: uuid.New(), Valid: true},
		OnlineInstanceID: sql.NullString{String: "dead-instance", Valid: true},
	}); err != nil {
		t.Fatalf("online dead: %v", err)
	}

	if err := q.SetDeviceOnline(ctx, sqlcdb.SetDeviceOnlineParams{
		ID: liveDevice, OnlineConnID: uuid.NullUUID{UUID: uuid.New(), Valid: true},
		OnlineInstanceID: sql.NullString{String: "live-instance", Valid: true},
	}); err != nil {
		t.Fatalf("online live: %v", err)
	}
	if err := q.Heartbeat(ctx, "live-instance"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	if _, err := tx.Exec(`UPDATE devices SET status='ready' WHERE id IN ($1,$2)`, deadDevice, liveDevice); err != nil {
		t.Fatal(err)
	}
	rows, err := q.FindBalancerCandidates(ctx, uuid.NullUUID{UUID: userID, Valid: true})
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	var gotIDs []uuid.UUID
	for _, r := range rows {
		gotIDs = append(gotIDs, r.ID)
	}
	if containsID(gotIDs, deadDevice) {
		t.Fatalf("device of dead instance must not be a candidate, got %v", gotIDs)
	}
	if !containsID(gotIDs, liveDevice) {
		t.Fatalf("device of live instance must be a candidate, got %v", gotIDs)
	}
}

func containsID(ids []uuid.UUID, target uuid.UUID) bool {
	for _, id := range ids {
		if id == target {
			return true
		}
	}
	return false
}
