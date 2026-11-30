import exec from 'k6/execution';
import { sleep } from 'k6';
import { P, PANEL_ACCOUNTS } from './profile.js';
import { listSms } from './api.js';

export function panel() {
  listSms(PANEL_ACCOUNTS[exec.scenario.iterationInTest % PANEL_ACCOUNTS.length]);
  sleep(P.panelPollSec);
}
