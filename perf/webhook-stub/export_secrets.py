import csv
import hashlib
import hmac
import json
import os
import sys
from pathlib import Path

key = os.environ['WEBHOOK_SIGNING_KEY'].encode()
secrets = {}
for hook_id, user_id, url in csv.reader(sys.stdin):
    derived = hmac.new(key, f'sign|{user_id}|{url}'.encode(), hashlib.sha256).hexdigest()
    secrets[hook_id] = 'whsec_' + derived
out = Path('perf/results/webhook-stub/secrets.json')
out.parent.mkdir(parents=True, exist_ok=True)
fd = os.open(out, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
os.fchmod(fd, 0o600)
with os.fdopen(fd, 'w') as f:
    json.dump(secrets, f)
