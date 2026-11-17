import assert from 'node:assert/strict';

globalThis.__ENV = { TEST: 'failover', BIND_SEC: '20', DRAIN_SEC: '10', ACCOUNTS: '0', ROLES: 'phones,panel' };
const { scenarios, thresholds, HOLD_SEC, KILL_AT, stageAt } = await import('./lib/scenarios.js');

assert.deepEqual(Object.keys(scenarios), ['phones', 'panel']);
assert.equal(scenarios.phones.vus, 100);
assert.equal(scenarios.panel.duration, '90s');
assert.equal(HOLD_SEC, 120);
assert.equal(KILL_AT, 50);
assert.equal(stageAt(49), 'plateau');
assert.equal(stageAt(50), 'kill');
assert.deepEqual(thresholds.ws_connected_at_end, ['rate==1']);
assert.deepEqual(thresholds.ws_drops, ['count>0']);
assert.deepEqual(thresholds.bind_failed, ['count==0']);
assert.equal(thresholds.ws_connect_failed, undefined);
assert.equal(thresholds['sms_e2e_ms{stage:plateau}'], undefined);
console.log('failover scenario checks passed');

assert.deepEqual(thresholds.tasks_before_ready, ['count==0']);

for (const test of ['smoke', 'load', 'soak', 'spike', 'failover', 'stress', 'scalability']) {
  globalThis.__ENV.TEST = test;
  const profile = await import(`./lib/scenarios.js?ready=${test}`);
  assert.deepEqual(profile.thresholds.tasks_before_ready, ['count==0'], test);
}
console.log('ready correctness threshold checks passed for every profile');
