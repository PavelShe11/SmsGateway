import ws from 'k6/ws';
import exec from 'k6/execution';
import { sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';
import { WS_URL, P, PHONES, rnd, sentAtOf } from './profile.js';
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

const nowStage = () => stageAt(exec.instance.currentTestRunDuration / 1000);

// Цепочка статусов: processing → sent → delivered, в 2 % случаев processing → send_error.
function chain(socket, token, id) {
  const steps = Math.random() < P.sendErrorShare ? ['processing', 'send_error'] : ['processing', 'sent', 'delivered'];
  const delay = { processing: P.delays.processing, sent: P.delays.sent, delivered: P.delays.delivered, send_error: P.delays.sent };
  let i = 0;
  const step = (attempt) => {
    const status = steps[i];
    socket.setTimeout(() => {
      const r = patchStatus(token, id, status);
      if (r.status === 429 && attempt < 5) {
        patchRateLimited.add(1);
        return step(attempt + 1); // настоящий телефон повторяет
      }
      if (r.status === 409) {
        (r.body || '').includes('already handed') ? handoutConflict.add(1) : statusConflict.add(1);
        return;
      }
      if (r.status !== 204) return;
      i++;
      if (i < steps.length) step(0);
      else smsFinal.add(1);
    }, (attempt ? 1 : rnd(...delay[status])) * 1000);
  };
  step(0);
}

function onMessage(socket, raw, token, seen) {
  const m = JSON.parse(raw);
  if (m.event !== 'task:send_sms') return;
  const { sms_id: id, message } = m.data;
  tasksReceived.add(1);
  if (seen.has(id)) return tasksRedelivered.add(1);
  seen.add(id);
  e2e.add(Date.now() - sentAtOf(message), { stage: nowStage() });
  chain(socket, token, id);
  if (Math.random() < P.incomingShare) receiveSms(token);
}

export function phone() {
  const t0 = Date.now();
  const idx = exec.scenario.iterationInTest;
  const { acc, n } = PHONES[idx];
  sleep(exec.scenario.iterationInTest * P.bindGapSec); // привязка постепенная
  const token = bindDevice(acc, n);
  if (!token) return bindFailed.add(1);

  const deadline = t0 + HOLD_SEC * 1000;
  const seen = new Set();
  // Состав как у приложения: SIM, версии. Номера уникальны на телефон — сервер ведёт SIM по номеру.
  const heartbeat = JSON.stringify({
    event: 'device:heartbeat',
    data: {
      battery: 80,
      is_charging: false,
      agent_version: '1.0.0',
      android_version: '14',
      sim_list: Array.from({ length: P.simsPerPhone }, (_, slot) => ({
        slot,
        operator: 'LoadTest',
        carrier_id: 1,
        phone_number: `+7900${String(idx * 10 + slot).padStart(7, '0')}`,
      })),
    },
  });
  let droppedAt = 0;
  let attempt = 0;

  while (Date.now() < deadline) {
    let opened = false;
    let openedAt = 0;
    let closedByUs = false;
    try {
      ws.connect(WS_URL, { headers: { 'X-Device-Token': token } }, (socket) => {
        socket.on('open', () => {
          opened = true;
          openedAt = Date.now();
          if (droppedAt) wsReconnect.add(Date.now() - droppedAt);
          droppedAt = 0;
          socket.send(heartbeat);
          socket.setInterval(() => socket.send(heartbeat), P.heartbeatSec * 1000);
          socket.setInterval(() => socket.ping(), P.wsPingSec * 1000);
          socket.setTimeout(() => {
            closedByUs = true;
            socket.close();
          }, Math.max(deadline - Date.now(), 1));
        });
        socket.on('message', (raw) => onMessage(socket, raw, token, seen));
      });
    } catch (_) {
      // как в приложении: сбой подключения — обычная ветка «подождать и повторить»
    }
    if (closedByUs || Date.now() >= deadline) break;
    // Сюда попали, если сокет закрыли не мы.
    if (!droppedAt) droppedAt = Date.now();
    opened ? wsDrops.add(1) : wsConnectFailed.add(1);
    if (opened && Date.now() - openedAt >= P.stableSec * 1000) attempt = 0;
    sleep(P.reconnectMs[Math.min(attempt, P.reconnectMs.length - 1)] / 1000);
    attempt++;
  }
}
