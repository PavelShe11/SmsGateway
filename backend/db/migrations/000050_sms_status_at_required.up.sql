-- Historical event time cannot be reconstructed exactly; retain the best stored estimate.
UPDATE sms SET status_at = CASE
    WHEN status = 'pending' THEN created_at
    WHEN status = 'processing' THEN COALESCE(processing_at, updated_at, created_at)
    WHEN status IN ('sent', 'send_error') THEN COALESCE(sent_at, updated_at, created_at)
    ELSE COALESCE(updated_at, created_at)
END WHERE status_at IS NULL;

CREATE FUNCTION ensure_sms_status_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.status_at := COALESCE(NEW.status_at, NOW());
    RETURN NEW;
END;
$$;
CREATE TRIGGER ensure_sms_status_at BEFORE INSERT OR UPDATE ON sms
FOR EACH ROW EXECUTE FUNCTION ensure_sms_status_at();
ALTER TABLE sms ADD CONSTRAINT sms_status_at_required CHECK (status_at IS NOT NULL);
