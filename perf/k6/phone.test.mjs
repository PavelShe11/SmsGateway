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
