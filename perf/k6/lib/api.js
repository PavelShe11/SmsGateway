import http from 'k6/http';
import exec from 'k6/execution';
import crypto from 'k6/crypto';
import { API, P, envStr } from './profile.js';
import { stageAt } from './scenarios.js';

const requestTags = (name) => ({ name, stage: stageAt(exec.instance.currentTestRunDuration / 1000) });

const JSON_H = { 'Content-Type': 'application/json' };
const hex = (size) => Array.from(new Uint8Array(crypto.randomBytes(size)), (b) => b.toString(16).padStart(2, '0')).join('');
function tracedHeaders(headers) {
  // ID известен до запроса: остаётся в логе даже при таймауте без ответа backend.
  return envStr('LT_TRACE_MODE', 'sampled') === 'problems'
    ? { ...headers, traceparent: `00-${hex(16)}-${hex(8)}-01` }
    : headers;
}
const session = (a) => tracedHeaders({ ...JSON_H, Cookie: `session=${a.session}` });
const key = (a) => tracedHeaders({ ...JSON_H, 'X-Api-Key': a.key });
const dev = (token) => tracedHeaders({ ...JSON_H, 'X-Device-Token': token });

function trace(r, name) {
  if (r.status === 0 || r.status >= 500 || r.timings.duration > 1000) {
    const headers = r.request?.headers || {};
    const parent = headers.Traceparent || headers.traceparent || '';
    const id = r.headers['X-Trace-Id'] || String(parent).split('-')[1] || 'unavailable';
    console.warn(`slow_or_failed ${name} status=${r.status} ms=${Math.round(r.timings.duration)} trace_id=${id}`);
    if (envStr('LT_TRACE_MODE', 'sampled') === 'problems' && id !== 'unavailable') {
      // Клиент видит задержки прокси и таймауты, которых может не быть в server-спане.
      const end = Date.now();
      const marker = http.post('http://perf-traces:4318/v1/traces', JSON.stringify({
        resourceSpans: [{
          resource: { attributes: [{ key: 'service.name', value: { stringValue: 'k6' } }] },
          scopeSpans: [{ spans: [{
            traceId: id, spanId: hex(8), name: `k6/${name}`, kind: 3,
            startTimeUnixNano: `${end - Math.ceil(r.timings.duration)}000000`,
            endTimeUnixNano: `${end}000000`,
            attributes: [
              { key: 'perf.k6.problem', value: { boolValue: true } },
              { key: 'http.response.status_code', value: { intValue: String(r.status) } },
            ],
          }] }],
        }],
      }), { headers: JSON_H, tags: { name: 'trace_capture', stage: 'diagnostics' }, timeout: '2s' });
      if (marker.status !== 200) console.warn(`trace_capture_failed trace_id=${id} status=${marker.status}`);
    }
  }
  return r;
}

// Привязка настоящим путём: connect-link по сессии, затем /connect/:id. Возвращает токен устройства.
export function bindDevice(a, n) {
  const link = http.post(`${API}/devices/connect-link`, null, {
    headers: session(a),
    tags: requestTags('connect_link'),
  });
  trace(link, 'connect_link');
  if (link.status !== 200) return null;
  const r = http.post(
    `${API}/connect/${link.json('session_id')}`,
    JSON.stringify({ name: `lt-${a.i}-${n}`, android_id: `lt-android-${a.i}-${n}` }),
    { headers: tracedHeaders(JSON_H), tags: requestTags('connect') },
  );
  trace(r, 'connect');
  return r.status === 200 ? r.json('device_token') : null;
}

export function listDevices(a) {
  const r = http.get(`${API}/devices`, { headers: key(a), tags: requestTags('devices_list') });
  trace(r, 'devices_list');
  return r.status === 200 ? r.json().map((d) => d.device_id) : [];
}

export function sendSms(a, body, tags) {
  const r = http.post(`${API}/sms/send`, JSON.stringify(body), {
    headers: key(a),
    tags: { ...requestTags('sms_send'), ...tags },
    responseCallback: http.expectedStatuses(201, 429),
  });
  return trace(r, 'sms_send');
}

// Как GatewayApiClient.updateSmsStatuses: пакет статусов, исход по каждому элементу — в results.
export function postStatuses(token, items) {
  const body = items.map(({ id, status, error, simSlot }) => ({ sms_id: id, status, error, sim_slot: simSlot }));
  const r = http.post(`${API}/sms/statuses`, JSON.stringify({ items: body }), {
    headers: dev(token),
    tags: requestTags('sms_statuses'),
    timeout: P.deviceHttpTimeout,
    responseCallback: http.expectedStatuses(200, 429),
  });
  return trace(r, 'sms_statuses');
}

// Как RateLimitedException агента: Retry-After в секундах, без заголовка — 1 с.
export const retryAfterMs = (r) => (parseInt(r.headers['Retry-After'], 10) || 1) * 1000;

export function receiveSms(token, items) {
  const r = http.post(`${API}/sms/receive`, JSON.stringify({ items }), {
    headers: dev(token),
    tags: requestTags('sms_receive'),
    timeout: P.deviceHttpTimeout,
    responseCallback: http.expectedStatuses(200, 429),
  });
  return trace(r, 'sms_receive');
}

export function listSms(a) {
  const r = http.get(`${API}/sms?page=1&page_size=20&sort_desc=true`, {
    headers: session(a),
    tags: requestTags('sms_list'),
    responseCallback: http.expectedStatuses(200, 429),
  });
  return trace(r, 'sms_list');
}
