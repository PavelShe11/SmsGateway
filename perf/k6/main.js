import { textSummary } from 'https://jslib.k6.io/k6-summary/0.1.0/index.js';
import { scenarios, thresholds, TEST, BIND_SEC, BURST_AT, KILL_AT, HOLD_SEC, STEP_TABLE } from './lib/scenarios.js';
import { P, ACCOUNTS, PHONES, envStr } from './lib/profile.js';

export { phone } from './lib/phone.js';
export { sender } from './lib/sender.js';
export { panel } from './lib/panel.js';

export const options = {
  scenarios,
  thresholds,
  summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
};

const PARAMS = {
  test: TEST,
  id: envStr('TEST_ID', TEST),
  profile: P,
  accounts: ACCOUNTS.length,
  devices: PHONES.length,
  bindSec: BIND_SEC,
  holdSec: HOLD_SEC,
  stages: STEP_TABLE,
  spike: TEST === 'spike' ? { burstAt: BURST_AT, killAt: KILL_AT } : null,
  failover: TEST === 'failover' ? { killAt: KILL_AT } : null,
  instances: envStr('LT_INSTANCES', '?'),
  userRps: envStr('LT_USER_RPS', '?'),
  traceRatio: envStr('LT_TRACE_RATIO', '?'),
  traceMode: envStr('LT_TRACE_MODE', 'sampled'),
  spikeVus: TEST === 'spike' ? scenarios.burst?.preAllocatedVUs : null,
};

export function setup() {
  console.log(`params ${JSON.stringify(PARAMS)}`);
}

export function handleSummary(data) {
  const dir = `/results/${PARAMS.id}`;
  return {
    [`${dir}/summary.json`]: JSON.stringify(data, null, 2),
    [`${dir}/params.json`]: JSON.stringify(PARAMS, null, 2),
    stdout: textSummary(data, { indent: ' ', enableColors: false }),
  };
}
