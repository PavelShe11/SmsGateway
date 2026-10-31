INSERT INTO sms_statuses (name) VALUES ('received');

UPDATE sms
SET status = 'received'
WHERE direction = 'incoming' AND status = 'pending';
