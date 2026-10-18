import ws from 'k6/ws';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';
import { WS_URL, P, PHONES, rnd, sentAtOf, phoneNumber, smsText } from './profile.js';
import { bindDevice, patchStatus, receiveSms } from './api.js';
import { stageAt, HOLD_SEC } from './scenarios.js';

export const e2e = new Trend('sms_e2e_ms', true);
const tasksReceived = new Counter('tasks_received');
const tasksRedelivered = new Counter('tasks_redelivered');
const smsFinal = new Counter('sms_final');
const bindFailed = new Counter('bind_failed');
const wsConnectFailed = new Counter('ws_connect_failed');
const wsDrops = new Counter('ws_drops');
const wsReconnect = new Trend('ws_reconnect_ms', true);
const handoutConflict = new Counter('handout_conflict');
const statusConflict = new Counter('status_conflict');
const patchRateLimited = new Counter('patch_rate_limited');
// 401 на запросе с токеном устройства: приложение отвязывается и без человека не вернётся.
const phoneDetached = new Counter('phone_detached');
// Задача по SMS, которую телефон уже отправил и забыл: настоящий телефон отправит её второй раз.
const duplicateSend = new Counter('duplicate_send');

const nowStage = () => stageAt(exec.instance.currentTestRunDuration / 1000);

// Ранги как в SmsStatus приложения: статус не откатывается и не повторяется.
const RANK = { processing: 0, sent: 1, send_error: 1, delivered: 2, delivery_error: 2 };
const FINAL = new Set(['send_error', 'delivered', 'delivery_error']);
const ok = (r) => (r.status >= 200 && r.status < 300) || r.status === 409; // 409 приложение считает успехом

// Состояние приложения mobile-kmp, которое переживает обрыв сокета, как файлы на диске:
//   outbox   — SmsQueue.outgoing: запись живёт, пока по ней есть работа или неподтверждённый статус;
//   incoming — SmsQueue.incoming: входящие ждут досылки одной пачкой;
//   radio    — ещё не пришедшие отчёты радио (SmsSentReceiver, SmsDeliveredReceiver): они приходят и без сети.
function newAgent(token, sim) {
  const outbox = [];
  const incoming = [];
  let radio = [];
  let forgotten = false;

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
    if (status === 'processing') outbox[i].synced = true;
    else outbox.splice(i, 1);
  }

  // SmsRepository.flushLocked: false — сервер ответил 401.
  function flush() {
    for (const { id, status, error, simSlot } of outbox.filter((x) => !x.synced)) {
      const r = patchStatus(token, id, status, error, simSlot);
      if (r.status === 401) return false;
      if (r.status === 429) patchRateLimited.add(1);
      if (r.status === 409) (r.body || '').includes('already handed') ? handoutConflict.add(1) : statusConflict.add(1);
      if (!ok(r)) continue; // запись остаётся неподтверждённой, повтор — на следующем проходе
      if (r.status !== 409 && FINAL.has(status)) smsFinal.add(1);
      confirmSynced(id, status);
    }
    return true;
  }

  return {
    radioTimes: () => radio.map((e) => e.at),

    // SmsSender.send. null — задача уже в очереди: статус досылается заново, в эфир второй раз не идёт.
    take({ sms_id: id, to_sim: toSim }) {
      const cur = outbox.find((x) => x.id === id);
      if (cur) {
        cur.synced = false;
        return null;
      }
      outbox.unshift({ id, status: 'processing', error: null, simSlot: null, synced: false });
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

    // SmsRepository.syncAll: статусы, затем входящие. false — 401.
    syncAll() {
      advance();
      if (!flush()) return false;
      if (!incoming.length) return true;
      const n = incoming.length;
      const r = receiveSms(token, incoming.slice(0, n));
      if (r.status === 401) return false;
      if (r.status >= 200 && r.status < 300) incoming.splice(0, n);
      return true;
    },

    // GatewayStore.drainUntilEmpty: после отвязки старый токен досылает статусы, пока очередь
    // не опустеет или сервер не ответит 401; затем аккаунт забывается.
    drain(deadline) {
      incoming.length = 0;
      for (;;) {
        advance();
        if (!outbox.length || Date.now() >= deadline) break;
        if (!flush()) break;
        sleep(P.drainRetrySec);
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

  while (!detached && Date.now() < deadline) {
    let opened = false;
    let openedAt = 0;
    let closedByUs = false;
    let res;
    try {
      res = ws.connect(WS_URL, { headers: { 'X-Device-Token': token } }, (socket) => {
        // Воркер досылки (GatewayStore.restartSyncWorker) живёт одну сессию — как таймеры сокета.
        // Будится изменением очереди с debounce и раз в syncRetrySec.
        let syncSeq = 0;
        const requestSync = () => {
          const my = ++syncSeq;
          socket.setTimeout(() => {
            if (my !== syncSeq || detached) return;
            if (!agent.syncAll()) {
              detached = true;
              socket.close();
            }
          }, P.syncDebounceMs);
        };
        const wake = (at) => socket.setTimeout(requestSync, Math.max(at - Date.now(), 0));

        socket.on('open', () => {
          opened = true;
          openedAt = Date.now();
          if (droppedAt) wsReconnect.add(Date.now() - droppedAt);
          droppedAt = 0;
          socket.send(heartbeat);
          socket.setInterval(() => socket.send(heartbeat), P.heartbeatSec * 1000);
          socket.setInterval(() => socket.ping(), P.wsPingSec * 1000);
          socket.setInterval(requestSync, P.syncRetrySec * 1000);
          agent.radioTimes().forEach(wake);
          requestSync(); // накопленное без связи уезжает сразу после подключения
          socket.setTimeout(() => {
            closedByUs = true;
            socket.close();
          }, Math.max(deadline - Date.now(), 1));
        });
        socket.on('message', (raw) => {
          const m = JSON.parse(raw);
          if (m.event === 'command:reconnect') return socket.close();
          if (m.event !== 'task:send_sms') return;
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
          if (times && !first) duplicateSend.add(1);
          if (times) times.forEach(wake);
          requestSync();
        });
      });
    } catch (_) {
      // как в приложении: сбой подключения — обычная ветка «подождать и повторить»
    }
    if (res && res.status === 401) {
      detached = true;
      wsConnectFailed.add(1);
    }
    if (detached || closedByUs || Date.now() >= deadline) break;
    // Сюда попали, если сокет закрыли не мы.
    if (!droppedAt) droppedAt = Date.now();
    opened ? wsDrops.add(1) : wsConnectFailed.add(1);
    if (opened && Date.now() - openedAt >= P.stableSec * 1000) attempt = 0;
    sleep(P.reconnectMs[Math.min(attempt, P.reconnectMs.length - 1)] / 1000);
    attempt++;
  }

  if (detached) {
    phoneDetached.add(1);
    agent.drain(deadline);
  }
}
