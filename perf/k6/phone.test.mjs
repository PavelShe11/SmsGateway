import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';
const source = await readFile('perf/k6/lib/phone.js', 'utf8');
for (const recover of [true, false]) {
  let now = 0, attempts = 0;
  const samples = {};
  class Metric {
    constructor(name) { this.name = name; samples[name] = []; }
    add(value) { samples[this.name].push(value); }
  }
  const context = vm.createContext({ console: { warn() {} }, Date: { now: () => now } });
  const ws = { connect(url, params, init) {
    attempts++;
    if (attempts > 1 && !recover) { now += 400; return { status: 503 }; }
    const handlers = {}, timers = [];
    const socket = {
      on: (event, fn) => { handlers[event] = fn; },
      setTimeout: (fn, delay) => timers.push({ fn, delay }),
      setInterval() {}, send() {}, ping() {}, close() {},
    };
    init(socket);
    handlers.open();
    if (attempts === 1) now = 100;
    else { now = 1000; timers.sort((a, b) => b.delay - a.delay)[0].fn(); }
    return { status: 101 };
  } };
  const modules = {
    'k6/ws': { default: ws },
    'k6/execution': { default: { scenario: { iterationInTest: 0 }, instance: { currentTestRunDuration: 0 } } },
    'k6': { sleep: (seconds) => { now += seconds * 1000; } },
    'k6/metrics': { Counter: Metric, Trend: Metric, Rate: Metric },
    './profile.js': { WS_URL: 'ws://test', P: { bindGapSec: 0, simsPerPhone: 1, reconnectMs: [100], stableSec: 5, heartbeatSec: 30, wsPingSec: 20, syncRetrySec: 15, syncDebounceMs: 300 }, PHONES: [{ acc: {}, n: 0 }], rnd() {}, sentAtOf() {}, phoneNumber() {}, smsText() {} },
    './api.js': { bindDevice: () => 'token', postStatuses() {}, receiveSms() {}, retryAfterMs() {} },
    './scenarios.js': { TEST: 'failover', HOLD_SEC: 1, stageAt: () => 'kill' },
  };
  const module = new vm.SourceTextModule(source, { context });
  await module.link((name) => {
    const values = modules[name];
    return new vm.SyntheticModule(Object.keys(values), function() {
      for (const [key, value] of Object.entries(values)) this.setExport(key, value);
    }, { context });
  });
  await module.evaluate();
  module.namespace.phone();
  assert.equal(samples.ws_drops.length, 1);
  assert.equal(samples.ws_connected_at_end.length, 1);
  assert.equal(samples.ws_connected_at_end[0], recover);
  assert.equal(samples.ws_reconnect_ms.length, recover ? 1 : 0);
}
console.log('phone recovery and failed recovery checks passed');

// The accepted status remains in the local queue until the radio finishes.
{
  let now = 0;
  const batches = [];
  let outcome = 'applied', httpStatus = 200;
  class Metric { add() {} }
  const context = vm.createContext({ Date: { now: () => now }, Math, Set, Map });
  const modules = {
    'k6/ws': { default: {} },
    'k6/execution': { default: { instance: { currentTestRunDuration: 0 } } },
    'k6': { sleep() {} },
    'k6/metrics': { Counter: Metric, Trend: Metric, Rate: Metric },
    './profile.js': { WS_URL: '', P: { syncRetrySec: 3, statusBatchSize: 10, delays: { sent: [10, 10], delivered: [10, 10] }, sendErrorShare: 0, incomingShare: 0 }, PHONES: [], rnd: (a) => a, sentAtOf() {}, phoneNumber() {}, smsText() {} },
    './api.js': { bindDevice() {}, postStatuses(token, chunk) {
      batches.push(chunk.map((x) => ({ ...x })));
      return { status: httpStatus, json: () => chunk.map((x) => ({ sms_id: x.id, result: outcome })) };
    }, receiveSms() {}, retryAfterMs: () => 5000 },
    './scenarios.js': { TEST: 'smoke', HOLD_SEC: 1, stageAt: () => 'plateau' },
  };
  const module = new vm.SourceTextModule(source + '\nexport { newAgent, RANK };', { context });
  await module.link((name) => {
    const values = modules[name];
    return new vm.SyntheticModule(Object.keys(values), function() {
      for (const [key, value] of Object.entries(values)) this.setExport(key, value);
    }, { context });
  });
  await module.evaluate();
  assert.equal(module.namespace.RANK.on_device, 0);
  assert.equal(module.namespace.RANK.processing, undefined);
  const agent = module.namespace.newAgent('token', { slot: 0 });
  assert.equal(agent.take({ sms_id: 'one', to_sim: 0 }).length, 2);
  httpStatus = 503;
  assert.equal(agent.syncBeforeReady(), 3000, 'network error blocks ready');
  httpStatus = 429;
  assert.equal(agent.syncBeforeReady(), 5000, 'Retry-After blocks ready');
  agent.abortPass();
  httpStatus = 200; outcome = 'unknown';
  assert.equal(agent.syncBeforeReady(), 3000, 'unknown result blocks ready');
  outcome = 'applied';
  assert.equal(agent.syncBeforeReady(), 0);
  batches.splice(0, 3);
  assert.equal(batches[0][0].status, 'on_device');
  agent.syncAll();
  assert.equal(batches.length, 1, 'confirmed on_device must not be reported again');
  assert.equal(agent.take({ sms_id: 'one', to_sim: 0 }), null, 'confirmed on_device must retain deduplication');
  assert.equal(agent.radioTimes().length, 2, 'duplicate task must not schedule another radio send');
  now = 10000;
  agent.syncAll();
  assert.equal(batches.at(-1)[0].status, 'sent');
  assert.ok(agent.take({ sms_id: 'one', to_sim: 0 }), 'completed SMS has no hidden journal suppressing a real duplicate');
  httpStatus = 401;
  assert.equal(agent.syncBeforeReady(), -1, 'unauthorized must detach before ready');
}
console.log('on_device rank, confirmation and deduplication checks passed');

// Ready is session-local; early tasks are diagnosed without a radio send.
for (const early of [false, true]) {
  let now = 0;
  const samples = {}, sent = [];
  class Metric { constructor(name) { this.name = name; samples[name] = []; } add(v) { samples[this.name].push(v); } }
  const context = vm.createContext({ console: { warn() {} }, Date: { now: () => now }, Math, Set, Map });
  const modules = {
    'k6/ws': { default: { connect(url, opts, init) {
      const handlers = {}, timers = [];
      const socket = { on: (e, fn) => { handlers[e] = fn; }, setTimeout: (fn, delay) => timers.push({ fn, delay }),
        setInterval() {}, send: (raw) => sent.push(JSON.parse(raw)), ping() {}, close() { handlers.close?.(); } };
      init(socket); handlers.open();
      if (early) handlers.message(JSON.stringify({ event: 'task:send_sms', data: { sms_id: 'early' } }));
      else {
        timers.find(t => t.delay === 300).fn();
        timers.find(t => t.delay === 300).fn();
      }
      handlers.close();
      for (const t of timers.filter(t => t.delay === 300)) t.fn();
      now = 2000;
      return { status: 101 };
    } } },
    'k6/execution': { default: { scenario: { iterationInTest: 0 }, instance: { currentTestRunDuration: 0 } } },
    'k6': { sleep() {} }, 'k6/metrics': { Counter: Metric, Trend: Metric, Rate: Metric },
    './profile.js': { WS_URL: '', P: { bindGapSec: 0, simsPerPhone: 1, syncRetrySec: 3, syncDebounceMs: 300, reconnectMs: [1] }, PHONES: [{ acc: {}, n: 0 }], rnd() {}, sentAtOf() {}, phoneNumber() {}, smsText() {} },
    './api.js': { bindDevice: () => 'token', postStatuses() { throw Error('unexpected statuses'); }, receiveSms() {}, retryAfterMs() {} },
    './scenarios.js': { TEST: 'smoke', HOLD_SEC: 1, stageAt: () => 'plateau' },
  };
  const module = new vm.SourceTextModule(source, { context });
  await module.link(name => {
    const values = modules[name];
    return new vm.SyntheticModule(Object.keys(values), function() { for (const [k, v] of Object.entries(values)) this.setExport(k, v); }, { context });
  });
  await module.evaluate(); module.namespace.phone();
  assert.equal(sent.filter(x => x.event === 'device:ready').length, early ? 0 : 1);
  assert.equal(samples.tasks_before_ready.length, early ? 1 : 0);
  assert.equal(samples.tasks_received.length, 0, 'early task must not enter the radio path');
  assert.equal(samples.ws_handler_error.length, 0);
}
console.log('session ready and early task checks passed');
