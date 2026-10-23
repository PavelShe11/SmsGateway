// Параметры нагрузки. Допущения профиля — только здесь; печатаются в начале прогона и пишутся в params.json.
const env = (k, d) => (__ENV[k] ? __ENV[k] : d);
export const num = (k, d) => Number(env(k, d));
export const envStr = env;

// Внутри сети compose k6 ходит тем же путём, что клиенты: Traefik → backend.
export const API = env('API_URL', 'http://traefik/api');
export const WS_URL = API.replace(/^http/, 'ws') + '/ws';

// Аккаунты (см. perf/seed/seed.sql): 0 — крупный, 1–10 — средние, 11–130 — мелкие.
const devicesOf = (i) => (i === 0 ? 100 : i <= 10 ? 30 : 5);
const picked = env('ACCOUNTS', '');
const indexes = picked ? picked.split(',').map(Number) : Array.from({ length: 131 }, (_, i) => i);

export const ACCOUNTS = indexes.map((i) => ({
  i,
  devices: devicesOf(i),
  session: `lt-session-${i}`,
  key: `lt-key-${i}`,
}));

// Телефоны: сначала по одному устройству каждого аккаунта, потом по второму и т. д.,
// чтобы постепенная привязка не била в лимит одного аккаунта.
export const PHONES = [];
for (let n = 0; n < 100; n++) for (const a of ACCOUNTS) if (n < a.devices) PHONES.push({ acc: a, n });

// Вкладка панели: у крупного аккаунта и у ~10 % остальных; в малой выборке — у первого аккаунта.
const tabs = ACCOUNTS.filter((a) => a.i === 0 || a.i % 10 === 3);
export const PANEL_ACCOUNTS = tabs.length ? tabs : [ACCOUNTS[0]];

export const P = {
  smsPerMin: num('SMS_PER_MIN', 1000),
  addressedShare: 0.2,
  // секунды: sent — от получения задачи (радио), delivered — после sent (оператор).
  // processing телефон ставит сам сразу при получении задачи.
  delays: { sent: [1, 3], delivered: [2, 10] },
  sendErrorShare: 0.02,
  heartbeatSec: 30,
  // Как в приложении (mobile-kmp): ping Ktor 20 с, переподключение с нарастающей паузой,
  // счётчик попыток сбрасывается, если соединение продержалось дольше stableSec.
  wsPingSec: num('WS_PING_SEC', 20),
  reconnectMs: [300, 300, 1000, 2000, 4000, 6000],
  stableSec: 5,
  // Досылка статусов и входящих — тоже как в приложении: только при живом сокете, по изменению
  // очереди с debounce и повтором раз в syncRetrySec; после отвязки — раз в drainRetrySec.
  // Таймаут — дефолтный у OkHttp.
  syncDebounceMs: 300,
  syncRetrySec: 15,
  drainRetrySec: 5,
  deviceHttpTimeout: '10s',
  statusBatchSize: 100, // STATUS_BATCH_SIZE агента
  simsPerPhone: num('SIMS_PER_PHONE', 1),
  incomingShare: 0.1,
  panelPollSec: 0.5,
  // Хвост аккаунта 0 — 70 привязок подряд одной сессией: 10 в секунду при боевом лимите 20 rps.
  bindGapSec: num('BIND_GAP_SEC', 0.1),
  drainSec: num('DRAIN_SEC', 60),
  deviceListTtlSec: 60,
};

export const rnd = (lo, hi) => lo + Math.random() * (hi - lo);

const weightSum = ACCOUNTS.reduce((s, a) => s + a.devices, 0);
// Исходящие пропорциональны числу устройств аккаунта.
export function pickAccount() {
  let r = Math.random() * weightSum;
  for (const a of ACCOUNTS) {
    r -= a.devices;
    if (r < 0) return a;
  }
  return ACCOUNTS[0];
}

export const phoneNumber = () => '+79' + String(Math.floor(Math.random() * 1e9)).padStart(9, '0');
export const smsText = () => `lt|${Date.now()}|${Math.random().toString(36).slice(2, 8)}`;
export const sentAtOf = (text) => Number(String(text).split('|')[1]);
