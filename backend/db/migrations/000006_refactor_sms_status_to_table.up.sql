CREATE TABLE sms_statuses (name VARCHAR(50) PRIMARY KEY);

INSERT INTO sms_statuses (name) VALUES
('pending'),
('canceled'),
('processing'),
('sent'),
('send_error'),
('delivered'),
('delivery_error');

ALTER TABLE sms ADD COLUMN status_text VARCHAR(50);
UPDATE sms SET status_text = status::text;
ALTER TABLE sms DROP COLUMN status;
ALTER TABLE sms RENAME COLUMN status_text TO status;
ALTER TABLE sms ALTER COLUMN status SET NOT NULL;
ALTER TABLE sms ADD CONSTRAINT fk_sms_status FOREIGN KEY (status) REFERENCES sms_statuses(name);

DROP TYPE sms_status;
