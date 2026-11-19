DROP TABLE
    webhook_deliveries,
    webhooks,
    dispatch_tasks,
    instances,
    balancer_native_weight,
    balancer_smooth_weight,
    balancer_round_robin,
    sms,
    sms_statuses,
    device_binding_sessions,
    user_device_defaults,
    device_settings,
    device_sessions,
    sims,
    devices,
    api_keys,
    sessions,
    otp_sessions,
    users;

DROP FUNCTION claim_webhook_packet(integer);
DROP FUNCTION emit_user_event(text, uuid, text);
DROP FUNCTION enqueue_webhook_event(uuid, text, uuid, text, jsonb);
DROP FUNCTION ensure_sms_status_at();
DROP FUNCTION finish_webhook_group(uuid, text, uuid, uuid, uuid[], boolean, integer, double precision[]);
DROP FUNCTION normalize_webhook_group(uuid, text, uuid);
DROP FUNCTION notify_binding_bound();
DROP FUNCTION notify_sim_user_event();
DROP FUNCTION notify_unbind_strategy_event();
DROP FUNCTION notify_user_event();
DROP FUNCTION reset_device_readiness();
DROP FUNCTION webhook_event_priority(text);
DROP FUNCTION webhook_group_key(uuid, text, uuid);

DROP TYPE sms_direction;
DROP EXTENSION IF EXISTS pg_stat_statements;
-- pg_cron устанавливается при инициализации PostgreSQL и сохраняется после отката.
