ALTER INDEX idx_otp_sessions_user_id RENAME TO idx_otp_codes_user_id;
ALTER TABLE otp_sessions RENAME TO otp_codes;
