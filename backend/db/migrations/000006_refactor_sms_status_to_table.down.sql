CREATE TYPE sms_status AS ENUM ('pending', 'processing', 'sent', 'send_error', 'delivered', 'delivery_error');

ALTER TABLE sms DROP CONSTRAINT fk_sms_status;
ALTER TABLE sms ADD COLUMN status_enum sms_status;
UPDATE sms SET status_enum = (
    CASE WHEN status IN ('pending', 'processing', 'sent', 'send_error', 'delivered', 'delivery_error')
    THEN status ELSE 'pending' END
)::sms_status;
ALTER TABLE sms DROP COLUMN status;
ALTER TABLE sms RENAME COLUMN status_enum TO status;
ALTER TABLE sms ALTER COLUMN status SET NOT NULL;

DROP TABLE sms_statuses;
