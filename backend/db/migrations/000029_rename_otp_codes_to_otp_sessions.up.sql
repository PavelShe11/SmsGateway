ALTER TABLE otp_codes RENAME TO otp_sessions;
ALTER INDEX idx_otp_codes_user_id RENAME TO idx_otp_sessions_user_id;
