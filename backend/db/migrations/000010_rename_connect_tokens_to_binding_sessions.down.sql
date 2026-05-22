ALTER TABLE device_binding_sessions ADD COLUMN code VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE device_binding_sessions RENAME TO device_connect_tokens;
ALTER INDEX idx_device_binding_sessions_user_id RENAME TO idx_device_connect_tokens_user_id;
