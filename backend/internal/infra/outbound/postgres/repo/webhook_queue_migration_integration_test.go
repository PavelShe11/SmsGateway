package repo

import (
	"database/sql"
	"github.com/google/uuid"
	"testing"
)

func TestWebhookQueue_MigrationRenamesAndSanitizesExistingRows(t *testing.T) {
	user, hook, sms, device := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	f := newWHBaseFixture(t, []string{"000045_webhook_delivery_groups.up.sql"}, func(db *sql.DB) {
		queries := []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO users(id,email) VALUES($1,'legacy@test')`, []any{user}},
			{`INSERT INTO webhooks(id,user_id,url,events) VALUES($1,$2,'https://legacy.test',ARRAY['sms:status','device:delete'])`, []any{hook, user}},
			{`INSERT INTO webhook_deliveries(webhook_id,event,payload,attempts,occurred_at)
              VALUES($1,'sms:status',jsonb_build_object('id',$2::text,'message','private','correspondent_phone_number','+7000','status','sent'),2,now()-interval '1 minute')`, []any{hook, sms}},
			{`INSERT INTO webhook_deliveries(webhook_id,event,payload,attempts)
              VALUES($1,'sms:status',jsonb_build_object('id',$2::text,'message','private','correspondent_phone_number','+7000','status','delivered'),3)`, []any{hook, sms}},
			{`INSERT INTO webhook_deliveries(webhook_id,event,payload)
              VALUES($1,'device:delete',jsonb_build_object('device_id',$2::text,'battery',90,'android_id','private','name','legacy','sim_list','[]'::jsonb))`, []any{hook, device}},
		}
		for _, q := range queries {
			if _, err := db.Exec(q.sql, q.args...); err != nil {
				t.Fatal(err)
			}
		}
	})
	whNeed(t, f.count(`SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='webhook_deliveries' AND column_name='occurred_at'`) == 0, "old column remains")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE entity_id=$1 AND attempts=3 AND NOT payload ? 'message' AND NOT payload ? 'correspondent_phone_number'`, sms) == 1, "legacy SMS not sanitized/coalesced")
	whNeed(t, f.count(`SELECT count(*) FROM webhook_deliveries WHERE event='device:deleted' AND NOT payload ? 'battery' AND NOT payload ? 'android_id'`) == 1, "legacy device payload not projected")
	whNeed(t, f.count(`SELECT count(*) FROM webhooks WHERE id=$1 AND 'device:deleted'=ANY(events) AND NOT 'device:delete'=ANY(events)`, hook) == 1, "subscription not migrated")
	for _, name := range []string{"000045_webhook_delivery_groups.down.sql"} {
		applyWHMigration(t, f.db, name)
	}
	whNeed(t, f.count(`SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='webhook_deliveries' AND column_name='occurred_at'`) == 1, "down did not restore column name")
}
