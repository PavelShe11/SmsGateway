import exec from 'k6/execution';
import { Counter } from 'k6/metrics';
import { P, pickAccount, phoneNumber, smsText } from './profile.js';
import { sendSms, listDevices } from './api.js';
import { stageAt } from './scenarios.js';

const smsCreated = new Counter('sms_created');
const smsRateLimited = new Counter('sms_rate_limited');

const cache = {}; // номер аккаунта → { at, ids }
function deviceIds(a) {
  const c = cache[a.i];
  if (c && Date.now() - c.at < P.deviceListTtlSec * 1000) return c.ids;
  const ids = listDevices(a);
  cache[a.i] = { at: Date.now(), ids };
  return ids;
}

export function sender() {
  const a = pickAccount();
  const body = { message: smsText(), correspondent_phone_number: phoneNumber() };
  if (Math.random() < P.addressedShare) {
    const ids = deviceIds(a);
    if (ids.length) body.requested_device_id = ids[Math.floor(Math.random() * ids.length)];
  }
  const r = sendSms(a, body, { stage: stageAt(exec.instance.currentTestRunDuration / 1000) });
  if (r.status === 201) smsCreated.add(1);
  else if (r.status === 429) smsRateLimited.add(1);
}
