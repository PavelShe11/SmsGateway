import { P, PHONES, PANEL_ACCOUNTS, num, envStr } from './profile.js';

export const TEST = envStr('TEST', 'smoke'); // smoke | load | soak | spike | failover | stress | scalability
const RATE = P.smsPerMin;

// Привязка устройств; с этой секунды идёт отправка.
export const BIND_SEC = num('BIND_SEC', 120);
if (PHONES.length * P.bindGapSec > BIND_SEC - 10) {
  throw new Error(`BIND_SEC=${BIND_SEC} мало для привязки ${PHONES.length} устройств`);
}

const loadSteps = (plateau) => [
  // Сокеты открыты ещё при привязке, разгон поднимает только темп SMS — минуты хватает.
  { name: 'ramp', dur: 60, rate: RATE, ramp: true },
  { name: 'plateau', dur: plateau, rate: RATE },
];

// ×1,5 на ступень, 5 минут на ступень; в stress в конце сброс до целевой нагрузки.
function stressSteps(recover) {
  const out = [];
  let rate = num('STRESS_START', 500);
  // 6 ступеней — до 3797 SMS/мин: выше k6 не успевает создать и половины SMS (упирается в maxVUs).
  for (let k = 0; k < num('STRESS_STEPS', 6); k++, rate *= 1.5) {
    out.push({ name: `step-${Math.round(rate)}`, dur: 300, rate: Math.round(rate) });
  }
  if (recover) out.push({ name: 'recover', dur: 300, rate: RATE });
  return out;
}

const STEPS = {
  smoke: [{ name: 'plateau', dur: 120, rate: 10 }],
  load: loadSteps(600),
  soak: loadSteps(4 * 3600),
  spike: loadSteps(1200),
  failover: [{ name: 'plateau', dur: 90, rate: 0 }],
  stress: stressSteps(true),
  scalability: stressSteps(false),
}[TEST];
if (!STEPS) throw new Error(`неизвестный TEST=${TEST}`);

const TOTAL = STEPS.reduce((s, x) => s + x.dur, 0);
export const HOLD_SEC = BIND_SEC + TOTAL + P.drainSec;

// Метки времени от старта теста: имя ступени попадает в теги метрик.
// Всплеск — на 5-й минуте плато, kill — на 10-й; дальше 10 минут на восстановление.
export const BURST_AT = num('SPIKE_BURST_AT', BIND_SEC + 360);
export const KILL_AT = num('SPIKE_KILL_AT', BIND_SEC + (TEST === 'failover' ? 30 : 660));
const STAGES = [];
let at = BIND_SEC;
for (const s of STEPS) {
  STAGES.push({ name: s.name, from: at, to: at + s.dur });
  at += s.dur;
}
const OVERLAY =
  TEST === 'spike'
    ? [
        { name: 'burst', from: BURST_AT, to: BURST_AT + 120 },
        { name: 'kill', from: KILL_AT, to: KILL_AT + 300 },
      ]
    : TEST === 'failover' ? [{ name: 'kill', from: KILL_AT, to: HOLD_SEC }] : [];
export function stageAt(sec) {
  for (const s of [...OVERLAY, ...STAGES]) if (sec >= s.from && sec < s.to) return s.name;
  return sec < BIND_SEC ? 'bind' : 'drain';
}
export const STEP_TABLE = STAGES;

// Открытая модель: темп в SMS/мин держится, даже когда сервер тормозит.
const senderStages = STEPS.flatMap((s) =>
  s.ramp
    ? [{ target: s.rate, duration: `${s.dur}s` }]
    : [{ target: s.rate, duration: '1s' }, { target: s.rate, duration: `${s.dur - 1}s` }],
);

const all = {
  phones: {
    executor: 'shared-iterations',
    exec: 'phone',
    vus: PHONES.length,
    iterations: PHONES.length,
    maxDuration: `${HOLD_SEC + 120}s`,
  },
  sender: {
    executor: 'ramping-arrival-rate',
    exec: 'sender',
    startTime: `${BIND_SEC}s`,
    startRate: 0,
    timeUnit: '1m',
    preAllocatedVUs: num('SENDER_VUS', 50),
    maxVUs: num('SENDER_MAX_VUS', 500),
    stages: senderStages,
  },
  panel: {
    executor: 'constant-vus',
    exec: 'panel',
    startTime: `${BIND_SEC}s`,
    vus: PANEL_ACCOUNTS.length,
    duration: `${TOTAL}s`,
  },
};
if (TEST === 'spike') {
  all.burst = {
    executor: 'constant-arrival-rate',
    exec: 'sender',
    startTime: `${BURST_AT}s`,
    rate: num('SPIKE_SMS', 5000) / 10,
    timeUnit: '1s',
    duration: '10s',
    preAllocatedVUs: num('SPIKE_VUS', 1000),
    maxVUs: num('SPIKE_VUS', 1000),
  };
}
// Телефоны и генератор можно развести по разным процессам k6: ROLES=phones или ROLES=sender,panel,burst.
const roles = envStr('ROLES', TEST === 'failover' ? 'phones,panel' : 'phones,sender,panel,burst').split(',');
export const scenarios = Object.fromEntries(Object.entries(all).filter(([k]) => roles.includes(k)));

const slo = {
  'sms_e2e_ms{stage:plateau}': ['p(95)<1000', 'p(99)<3000'],
  'http_req_duration{name:sms_send,stage:plateau}': ['p(95)<200'],
  'http_req_duration{name:sms_statuses,stage:plateau}': ['p(95)<200'],
  'http_req_duration{name:sms_list,stage:plateau}': ['p(95)<500'],
  'http_req_failed{stage:plateau}': ['rate<0.001'],
  ...(TEST === 'spike' ? { 'ws_connect_failed{stage:plateau}': ['count==0'] } : { ws_connect_failed: ['count==0'] }),
  ws_drops: ['count==0'],
};
if (TEST === 'spike') delete slo.ws_drops; // обрывы после docker kill — предмет проверки, а не провал
if (TEST === 'spike') {
  for (const stage of ['bind', 'ramp', 'burst', 'drain']) {
    slo[`ws_connect_failed{stage:${stage}}`] = ['count==0'];
  }
}
export const thresholds = {
  handout_conflict: ['count==0'],
  duplicate_send: ['count==0'],
  tasks_before_ready: ['count==0'],
  phone_detached: ['count==0'],
  ws_handler_error: ['count==0'],
  ...(TEST === 'failover'
    ? { bind_failed: ['count==0'], ws_drops: ['count>0'], ws_connected_at_end: ['rate==1'] }
    : TEST === 'stress' || TEST === 'scalability' ? {} : slo),
};

// Пустые пороги добавляют срезы в summary, не вводя новых критериев успешности.
for (const stage of new Set(['bind', 'ramp', ...STAGES.map((s) => s.name), ...OVERLAY.map((s) => s.name), 'drain'])) {
  for (const name of ['sms_send', 'sms_statuses', 'sms_receive', 'sms_list']) {
    thresholds[`http_req_duration{name:${name},stage:${stage}}`] ??= [];
  }
  for (const metric of ['http_req_failed', 'ws_connect_failed', 'ws_drops', 'ws_reconnect_ms']) {
    thresholds[`${metric}{stage:${stage}}`] ??= [];
  }
}
for (const scenario of ['sender', 'burst'].filter((name) => scenarios[name])) {
  thresholds[`dropped_iterations{scenario:${scenario}}`] = [];
}
