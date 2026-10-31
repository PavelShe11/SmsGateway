UPDATE sms
SET status = 'pending'
WHERE direction = 'incoming' AND status = 'received';

DELETE FROM sms_statuses WHERE name = 'received';
