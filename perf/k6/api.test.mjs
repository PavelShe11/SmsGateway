import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import vm from 'node:vm';

const warnings = [];
let mode = 'problems', status = 0, duration = 0, options, marker;
const context = vm.createContext({ Uint8Array, console: { warn: (s) => warnings.push(s) } });
const http = {
  post(url, body, params) {
    if (url.endsWith('/v1/traces')) { marker = JSON.parse(body); return { status: 200 }; }
    options = params;
    return { status, timings: { duration }, headers: {}, request: { headers: params.headers } };
  },
  expectedStatuses() {},
};
const modules = {
  'k6/http': { default: http },
  'k6/execution': { default: { instance: { currentTestRunDuration: 500000 } } },
  'k6/crypto': { default: { randomBytes: (n) => new Uint8Array(n).fill(1).buffer } },
  './profile.js': { API: 'http://test', P: {}, envStr: () => mode },
  './scenarios.js': { stageAt: () => 'burst' },
};
const module = new vm.SourceTextModule(await readFile('perf/k6/lib/api.js', 'utf8'), { context });
await module.link((name) => {
  const values = modules[name];
  return new vm.SyntheticModule(Object.keys(values), function() {
    for (const [key, value] of Object.entries(values)) this.setExport(key, value);
  }, { context });
});
await module.evaluate();
module.namespace.postStatuses('secret', []);
assert.equal(options.tags.stage, 'burst');
assert.match(options.headers.traceparent, /^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/);
assert.match(warnings[0], /status=0.*trace_id=01010101010101010101010101010101/);
assert.ok(!warnings[0].includes('secret'));
assert.equal(marker.resourceSpans[0].scopeSpans[0].spans[0].traceId, '01010101010101010101010101010101');
assert.equal(marker.resourceSpans[0].scopeSpans[0].spans[0].attributes[0].value.boolValue, true);
assert.ok(!JSON.stringify(marker).includes('secret'));
mode = 'sampled'; status = 200; duration = 1001;
module.namespace.postStatuses('secret', []);
assert.equal(options.headers.traceparent, undefined);
assert.equal(warnings.length, 2);
status = 503; duration = 10;
module.namespace.sendSms({ key: 'secret' }, {});
assert.equal(warnings.length, 3);
console.log('HTTP stage, timeout correlation and sampling checks passed');
