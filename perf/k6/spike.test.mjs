import assert from 'node:assert/strict';

globalThis.__ENV = { TEST: 'spike', SPIKE_VUS: '750' };
const { scenarios, thresholds, stageAt } = await import('./lib/scenarios.js');
assert.equal(scenarios.burst.preAllocatedVUs, 750);
assert.equal(scenarios.burst.maxVUs, 750);
assert.equal(stageAt(480), 'burst');
assert.equal(stageAt(600), 'plateau');
assert.equal(stageAt(780), 'kill');
assert.equal(stageAt(1080), 'plateau');
assert.deepEqual(thresholds['http_req_duration{name:sms_send,stage:plateau}'], ['p(95)<200']);
assert.deepEqual(thresholds['http_req_duration{name:sms_send,stage:kill}'], []);
assert.deepEqual(thresholds['ws_connect_failed{stage:kill}'], []);
assert.deepEqual(thresholds['ws_connect_failed{stage:burst}'], ['count==0']);
assert.deepEqual(thresholds['dropped_iterations{scenario:burst}'], []);
assert.deepEqual(thresholds.duplicate_send, ['count==0']);
console.log('spike allocation and stage checks passed');
