-- Счётчик входящих дашборда (CountIncomingForPeriod): частичный индекс только по входящим,
-- чтобы «за всё время» считалось по индексу, а не по всем SMS аккаунта. Исходящие в него не
-- попадают, поэтому горячий путь отправки не дорожает.
CREATE INDEX idx_sms_incoming_user_created ON sms (user_id, created_at) WHERE direction = 'incoming';
