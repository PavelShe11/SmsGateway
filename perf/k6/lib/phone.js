import ws from 'k6/ws';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter, Trend, Rate } from 'k6/metrics';
import { WS_URL, P, PHONES, rnd, sentAtOf, phoneNumber, smsText } from './profile.js';
import { bindDevice, postStatuses, receiveSms, retryAfterMs } from './api.js';
import { stageAt, HOLD_SEC, TEST } from './scenarios.js';

export const e2e = new Trend('sms_e2e_ms', true);
const tasksReceived = new Counter('tasks_received');
const tasksBeforeReady = new Counter('tasks_before_ready');
const tasksRedelivered = new Counter('tasks_redelivered');
const smsFinal = new Counter('sms_final');
const bindFailed = new Counter('bind_failed');
const wsConnectFailed = new Counter('ws_connect_failed');
const wsDrops = new Counter('ws_drops');
const wsReconnect = new Trend('ws_reconnect_ms', true);
const handoutConflict = new Counter('handout_conflict');
const statusConflict = new Counter('status_conflict');
// 429 на статусах или входящих: агент выдерживает Retry-After и повторяет тот же запрос.
const rateLimited = new Counter('device_rate_limited');
// 401 на запросе с токеном устройства: приложение отвязывается и без человека не вернётся.
const phoneDetached = new Counter('phone_detached');
// Задача по SMS, которую телефон уже отправил и забыл: настоящий телефон отправит её второй раз.
const duplicateSend = new Counter('duplicate_send');
// Исключение в обработчике сокета — ошибка самого эмулятора, а не связи: k6 рвёт сокет, и без
// счётчика это выглядело бы как обрыв.
const handlerError = new Counter('ws_handler_error');
const connectedAtEnd = new Rate('ws_connected_at_end');

const nowStage = () => stageAt(exec.instance.currentTestRunDuration / 1000);

// Ранги как в SmsStatus приложения: статус не откатывается и не повторяется.
const RANK = { on_device: 0, sent: 1, send_error: 1, delivered: 2, delivery_error: 2 };
const FINAL = new Set(['send_error', 'delivered', 'delivery_error']);
// Исход прохода синхронизации: DETACHED — сервер ответил 401, иначе пауза в мс до продолжения (0 — проход завершён).
const DETACHED = -1;

// Состояние приложения mobile-kmp, которое переживает обрыв сокета, как файлы на диске:
//   outbox   — SmsQueue.outgoing: запись живёт, пока по ней есть работа или неподтверждённый статус;
//   incoming — SmsQueue.incoming: входящие ждут досылки одной пачкой;
//   radio    — ещё не пришедшие отчёты радио (SmsSentReceiver, SmsDeliveredReceiver): они приходят и без сети.
function newAgent(token, sim) {
  const outbox = [];
  const incoming = [];
  let radio = [];
  let forgotten = false;
  // Остаток прохода, прерванного на 429 (retryOnRateLimit): { pending, i } — пачки статусов
  // из снимка очереди, 'incoming' — пачка входящих. Продолжение не перечитывает очередь.
  let resume = null;

  // SmsRepository.updateStatus
  function updateStatus(id, status, error, simSlot) {
    if (forgotten) return; // аккаунт отдренирован и забыт — отчитываться нечем
    const cur = outbox.find((x) => x.id === id);
    if (!cur) {
      // Подтверждённый sent уже удалил запись: поздний ответ оператора встаёт в хвост (addReport).
      if (status === 'delivered' || status === 'delivery_error') outbox.push({ id, status, error, simSlot, synced: false });
      return;
    }
    if (RANK[status] <= RANK[cur.status]) return;
    Object.assign(cur, { status, error, simSlot: simSlot ?? cur.simSlot, synced: false });
  }

  function advance() {
    const now = Date.now();
    const due = radio.filter((e) => e.at <= now);
    radio = radio.filter((e) => e.at > now);
    for (const e of due) updateStatus(e.id, e.status, e.error, e.simSlot);
  }

  // SmsQueue.confirmSynced: подтверждение относится к статусу, с которым ушёл запрос.
  function confirmSynced(id, status) {
    const i = outbox.findIndex((x) => x.id === id);
    if (i < 0 || outbox[i].status !== status) return;
    if (status === 'on_device') outbox[i].synced = true;
    else outbox.splice(i, 1);
  }

  // SmsRepository.flushLocked: снимок неподтверждённых, пачками по statusBatchSize.
  function flush() {
    const { pending, i: from } = resume || { pending: outbox.filter((x) => !x.synced).map((x) => ({ ...x })), i: 0 };
    resume = null;
    for (let i = from; i < pending.length; i += P.statusBatchSize) {
      const chunk = pending.slice(i, i + P.statusBatchSize);
      const r = postStatuses(token, chunk);
      if (r.status === 401) return DETACHED;
      if (r.status === 429) {
        rateLimited.add(1);
        resume = { pending, i }; // та же пачка после паузы
        return retryAfterMs(r);
      }
      if (r.status !== 200) return 0; // сеть или сбой: следующие пачки упадут так же, повторит sync-воркер
      const results = new Map((r.json('results') || []).map((x) => [x.sms_id, x.result]));
      for (const { id, status } of chunk) {
        const res = results.get(id);
        if (res === 'already_handed') handoutConflict.add(1);
        if (res === 'conflict') statusConflict.add(1);
        if (!['applied', 'conflict', 'already_handed'].includes(res)) continue; // запись остаётся неподтверждённой
        if (res === 'applied' && FINAL.has(status)) smsFinal.add(1);
        confirmSynced(id, status);
      }
    }
    return 0;
  }

  return {
    radioTimes: () => radio.map((e) => e.at),
    syncBeforeReady() {
      if (!resume) advance();
      const pause = flush();
      if (pause !== 0) return pause;
      return outbox.some((x) => !x.synced) ? P.syncRetrySec * 1000 : 0;
    },

    // Сессия кончилась — воркер отменён посреди паузы; следующий проход читает очередь заново.
    abortPass() {
      resume = null;
    },

    // SmsSender.send. null — задача уже в очереди: статус досылается заново, в эфир второй раз не идёт.
    take({ sms_id: id, to_sim: toSim }) {
      const cur = outbox.find((x) => x.id === id);
      if (cur) {
        cur.synced = false;
        return null;
      }
      outbox.unshift({ id, status: 'on_device', error: null, simSlot: null, synced: false });
      const simSlot = toSim >= 0 ? toSim : sim.slot;
      const sentAt = Date.now() + rnd(...P.delays.sent) * 1000;
      const events =
        Math.random() < P.sendErrorShare
          ? [{ at: sentAt, id, status: 'send_error', error: 'Result code: 1', simSlot }]
          : [
              { at: sentAt, id, status: 'sent', simSlot },
              { at: sentAt + rnd(...P.delays.delivered) * 1000, id, status: 'delivered', simSlot },
            ];
      radio.push(...events);
      if (Math.random() < P.incomingShare) {
        incoming.push({ message: smsText(), correspondent_phone_number: phoneNumber(), sim });
      }
      return events.map((e) => e.at);
    },

    // SmsRepository.syncAll: статусы, затем входящие. DETACHED или пауза в мс (0 — проход завершён).
    syncAll() {
      if (resume !== 'incoming') {
        if (!resume) advance();
        const pause = flush();
        if (pause !== 0) return pause;
      }
      resume = null;
      if (!incoming.length) return 0;
      const n = incoming.length;
      const r = receiveSms(token, incoming.slice(0, n));
      if (r.status === 401) return DETACHED;
      if (r.status === 429) {
        rateLimited.add(1);
        resume = 'incoming';
        return retryAfterMs(r);
      }
      if (r.status >= 200 && r.status < 300) incoming.splice(0, n);
      return 0;
    },

    // GatewayStore.drainUntilEmpty: после отвязки старый токен досылает статусы, пока очередь
    // не опустеет или сервер не ответит 401; затем аккаунт забывается.
    drain(deadline) {
      incoming.length = 0;
      resume = null; // 401 мог прийти при подключении сокета: остаток прерванного прохода ('incoming' в том числе) не нужен
      for (;;) {
        if (!resume) advance();
        if (!outbox.length || Date.now() >= deadline) break;
        const pause = flush();
        if (pause === DETACHED) break;
        // На 429 продолжаем ту же пачку сразу после паузы, иначе — обычный интервал дренажа.
        sleep(pause > 0 ? pause / 1000 : P.drainRetrySec);
      }
      // AccountRepository.forget: файлы очереди удалены вместе с недосланным.
      outbox.length = 0;
      forgotten = true;
    },
  };
}

export function phone() {
  const t0 = Date.now();
  const idx = exec.scenario.iterationInTest;
  const { acc, n } = PHONES[idx];
  sleep(idx * P.bindGapSec); // привязка постепенная
  const token = bindDevice(acc, n);
  if (!token) return bindFailed.add(1);

  const deadline = t0 + HOLD_SEC * 1000;
  // Номера уникальны на телефон — сервер ведёт SIM по номеру.
  const sims = Array.from({ length: P.simsPerPhone }, (_, slot) => ({
    slot,
    operator: 'LoadTest',
    carrier_id: 1,
    phone_number: `+7900${String(idx * 10 + slot).padStart(7, '0')}`,
  }));
  // Состав как у приложения: SIM, версии.
  const heartbeat = JSON.stringify({
    event: 'device:heartbeat',
    data: { battery: 80, is_charging: false, agent_version: '1.0.0', android_version: '14', sim_list: sims },
  });
  const agent = newAgent(token, sims[0]);
  const seen = new Set();
  let detached = false;
  let droppedAt = 0;
  let attempt = 0;
  let connected = false;

  while (!detached && Date.now() < deadline) {
    let opened = false;
    let openedAt = 0;
    let closedByUs = false;
    let handlerFailed = false;
    let res;
    try {
      res = ws.connect(WS_URL, { headers: { 'X-Device-Token': token } }, (socket) => {
        // Воркер досылки (GatewayStore.restartSyncWorker) живёт одну сессию — как таймеры сокета.
        // Будится изменением очереди с debounce и раз в syncRetrySec.
        let ready = false;
        let closed = false;
        const closeSession = () => { closed = true; agent.abortPass(); socket.close(); };
        let syncSeq = 0;
        let pausedUntil = 0;
        let wokenDuringPause = false;
        const runSync = () => {
          if (closed || detached) return;
          if (!ready) {
            const pause = agent.syncBeforeReady();
            if (pause === DETACHED) {
              detached = true;
              closeSession();
              return;
            }
            if (pause > 0) {
              pausedUntil = Date.now() + pause;
              socket.setTimeout(runSync, pause);
              return;
            }
            pausedUntil = 0;
            socket.send(JSON.stringify({ event: 'device:ready', data: {} }));
            ready = true;
          }
          const pause = agent.syncAll();
          if (pause === DETACHED) {
            detached = true;
            closeSession();
          } else if (pause > 0) {
            pausedUntil = Date.now() + pause;
            socket.setTimeout(runSync, pause);
          } else {
            pausedUntil = 0;
            if (wokenDuringPause) {
              wokenDuringPause = false;
              requestSync();
            }
          }
        };
        const requestSync = () => {
          const my = ++syncSeq;
          socket.setTimeout(() => {
            if (closed || my !== syncSeq || detached) return;
            if (Date.now() < pausedUntil) {
              wokenDuringPause = true;
              return;
            }
            runSync();
          }, P.syncDebounceMs);
        };
        // k6 не принимает нулевую задержку (бросает исключение), а отчёт радио к моменту подключения
        // уже может быть просрочен — тогда досылка через 1 мс.
        const wake = (at) => socket.setTimeout(requestSync, Math.max(at - Date.now(), 1));

        socket.on('open', () => {
          opened = true;
          openedAt = Date.now();
          if (droppedAt) wsReconnect.add(Date.now() - droppedAt, { stage: nowStage() });
          droppedAt = 0;
          agent.abortPass();
          socket.send(heartbeat);
          socket.setInterval(() => { if (!closed) socket.send(heartbeat); }, P.heartbeatSec * 1000);
          socket.setInterval(() => { if (!closed) socket.ping(); }, P.wsPingSec * 1000);
          socket.setInterval(requestSync, P.syncRetrySec * 1000);
          agent.radioTimes().forEach(wake);
          requestSync(); // накопленное без связи уезжает сразу после подключения
          socket.setTimeout(() => {
            if (closed) return;
            closedByUs = true;
            closeSession();
          }, Math.max(deadline - Date.now(), 1));
        });
        socket.on('close', () => { closed = true; agent.abortPass(); });
        socket.on('message', (raw) => {
          if (closed || detached) return;
          const m = JSON.parse(raw);
          if (m.event === 'command:reconnect') return closeSession();
          if (m.event !== 'task:send_sms') return;
          if (!ready) { tasksBeforeReady.add(1); closeSession(); return; }
          const { sms_id: id, message } = m.data;
          tasksReceived.add(1);
          const first = !seen.has(id);
          if (first) {
            seen.add(id);
            e2e.add(Date.now() - sentAtOf(message), { stage: nowStage() });
          } else {
            tasksRedelivered.add(1);
          }
          const times = agent.take(m.data);
          if (times && !first) {
            duplicateSend.add(1);
            console.warn(`duplicate_send sms_id=${id} device=${idx} stage=${nowStage()}`);
          }
          if (times) times.forEach(wake);
          requestSync();
        });
      });
    } catch (e) {
      // До open — сбой подключения: как в приложении, обычная ветка «подождать и повторить».
      // После open исключение может прийти только из обработчика эмулятора.
      if (opened) {
        handlerFailed = true;
        handlerError.add(1);
        console.warn(`ws handler error: ${e}`);
      }
    }
    connected = opened && closedByUs;
    if (TEST === 'failover' && !opened) {
      console.warn(`ws_connect_failed device=${idx} stage=${nowStage()} status=${res ? res.status : 0}`);
    }
    if (res && res.status === 401) {
      detached = true;
      wsConnectFailed.add(1, { stage: nowStage() });
    }
    if (detached || closedByUs || Date.now() >= deadline) break;
    // Сюда попали, если сокет закрыли не мы.
    if (!droppedAt) droppedAt = Date.now();
    if (!handlerFailed) opened ? wsDrops.add(1, { stage: nowStage() }) : wsConnectFailed.add(1, { stage: nowStage() });
    if (opened && Date.now() - openedAt >= P.stableSec * 1000) attempt = 0;
    sleep(P.reconnectMs[Math.min(attempt, P.reconnectMs.length - 1)] / 1000);
    attempt++;
  }

  if (TEST === 'failover') connectedAtEnd.add(connected);
  if (detached) {
    phoneDetached.add(1);
    agent.drain(deadline);
  }
}
