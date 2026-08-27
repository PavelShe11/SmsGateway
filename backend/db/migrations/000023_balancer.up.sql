-- Выбор стратегии — per-user настройка (§4), рядом с unbind_pending_sms_strategy:
-- пишется редко, читается на каждом проходе.
-- Дефолт least_loaded, а не random: у существующих пользователей парк уже разный по
-- ёмкости, и раскладка по проценту загрузки — единственная из пяти, которая ведёт себя
-- разумно без единой настройки со стороны пользователя.
ALTER TABLE users ADD COLUMN balancer_strategy TEXT NOT NULL DEFAULT 'least_loaded';
ALTER TABLE users ADD CONSTRAINT users_balancer_strategy_valid
    CHECK (balancer_strategy IN ('random', 'least_loaded', 'round_robin',
                                 'weighted_round_robin', 'smooth_weighted_round_robin'));

-- Состояние — по таблице на стратегию, и ни одной колонки в users. Две причины.
--
-- Не в users: закладка пишется на КАЖДУЮ выданную SMS, а users иначе почти только
-- читается (аутентификация, настройки) — горячая запись плодила бы на ней версии строк
-- без нужды.
--
-- Не одной общей таблицей: у smooth-варианта состояние другой ФОРМЫ — не строка на
-- пользователя, а current_weight на каждое устройство. Раздельные таблицы держат
-- реализации несмешанными; цена — переключение между round_robin и weighted_round_robin
-- начинает круг заново, потому что закладка лежит в разных таблицах.
--
-- У random и least_loaded состояния нет вовсе, таблиц под них не заводится.

-- round_robin: последний ФАКТИЧЕСКИЙ получатель. ON DELETE SET NULL — устройство
-- удалили физически, якоря нет, круг начинается заново с первого кандидата по id.
-- Отвязка (user_id → NULL) сюда не попадает: строка устройства и её id её переживают.
CREATE TABLE balancer_round_robin (
    user_id        UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    last_device_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- weighted_round_robin (нативный): та же закладка плюс счётчик, сколько SMS подряд
-- получатель уже взял. Проход не бесконечен — он раздаёт сколько влезло и заканчивается;
-- без счётчика следующий проход не отличил бы «1 из 3» от «3 из 3», всегда двигал бы
-- ход, и веса перестали бы работать вовсе.
CREATE TABLE balancer_native_weight (
    user_id        UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    last_device_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    current_count  INTEGER NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- smooth_weighted_round_robin: строка на УСТРОЙСТВО. Владелец берётся транзитивно через
-- devices.user_id, дублировать его здесь незачем. ON DELETE CASCADE: удалили устройство —
-- его накопленный вес больше ничего не значит.
CREATE TABLE balancer_smooth_weight (
    device_id      UUID PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    current_weight INTEGER NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Вес — настройка УСТРОЙСТВА (§4), а не состояние стратегии: балансировщик её только
-- читает и никогда не пишет. Поэтому здесь, в одном ряду с queue_capacity, а не в
-- таблицах состояния — и читается без джойна в горячей выборке кандидатов.
-- Ноль запрещён по тому же доводу, что и нулевая ёмкость (§2): исключение устройства
-- уже делает is_active, а два переключателя с одинаковым эффектом только путают.
ALTER TABLE devices ADD COLUMN balancer_weight INTEGER NOT NULL DEFAULT 1;
ALTER TABLE devices ADD CONSTRAINT devices_balancer_weight_range
    CHECK (balancer_weight BETWEEN 1 AND 100);
