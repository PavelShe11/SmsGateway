#!/usr/bin/env python3
"""Серверное время обработки по логу Gin, разложенное по вариантам запросов замера.

Запросы в логе не подписаны видом, поэтому вид восстанавливается по порядку: скрипт
замера шлёт их строго последовательно и в известной очерёдности.
"""
import json, re, sys

WARM, N = 5, 100
rx = re.compile(r'\[GIN\] \S+ - (\S+) \| (\d+) \|\s*([\d.]+)(µs|ms|s) \|\s*\S+ \| (\S+)\s+"([^"]+)"')
seq = {}
total = thr = 0
for line in open(sys.argv[1]):
    m = rx.match(line)
    if not m:
        continue
    t, st, v, u, meth, path = m.groups()
    ms = float(v) * {'µs': 0.001, 'ms': 1, 's': 1000}[u]
    total += 1
    if st == '429':
        thr += 1
        continue
    if not st.startswith('2'):
        continue
    key = None
    if meth == 'POST' and path == '/sms/send':
        key = 'POST'
    elif meth in ('PATCH', 'DELETE') and re.fullmatch(r'/sms/[0-9a-f-]{36}', path):
        key = meth
    elif meth == 'GET' and re.fullmatch(r'/sms/[0-9a-f-]{36}', path):
        key = 'GET'
    elif meth == 'GET' and path.startswith('/sms?'):
        key = 'LIST'
    elif meth == 'GET' and path == '/health':
        key = 'HEALTH'
    if key:
        seq.setdefault(key, []).append(ms)

out = {}
def put(name, xs):
    out.setdefault(name, []).extend(xs)

a = 2 * (WARM + N)  # запросов каждого вида в фазе А
post, patch, dele, get = (seq.get(k, []) for k in ('POST', 'PATCH', 'DELETE', 'GET'))
expect = {'POST': a + WARM + N, 'PATCH': a + 2 * (WARM + N), 'DELETE': a + WARM + N, 'GET': WARM + N}
okmap = all(len(seq.get(k, [])) == v for k, v in expect.items())

if okmap:
    for j, ms in enumerate(post[:a]):
        i, pos = divmod(j, 2)
        if i < WARM:
            continue
        addressed = (pos == 1) if i % 2 == 0 else (pos == 0)
        put('POST /sms/send (адресная, устройство офлайн)' if addressed else 'POST /sms/send (без адресата)', [ms])
    put('POST /sms/send (адресная)', post[a + WARM:])
    put('PATCH /sms/:id canceled (пользователь)', patch[2 * WARM:a])
    b = patch[a + 2 * WARM:]
    put('PATCH /sms/:id processing (устройство)', b[0::2])
    put('PATCH /sms/:id sent (устройство)', b[1::2])
    put('DELETE /sms/:id', dele[2 * WARM:a] + dele[a + WARM:])
    put('GET /sms/:id', get[WARM:])
put('GET /sms (список, панель)', seq.get('LIST', []))
put('GET /health', seq.get('HEALTH', []))

def q(x, p):
    return x[int(p / 100 * (len(x) - 1) + 0.5)]

print(f'строк в логе: {total}, из них 429: {thr}; раскладка по видам сошлась: {okmap} '
      f'({ {k: len(seq.get(k, [])) for k in expect} } при ожидании {expect})')
print(f"{'запрос (серверное время, мс)':46} {'n':>4} {'p50':>7} {'p95':>7} {'p99':>7} {'mean':>7} {'max':>8}")
res = {}
for name in ['GET /health', 'GET /sms/:id', 'POST /sms/send (без адресата)', 'POST /sms/send (адресная, устройство офлайн)',
             'POST /sms/send (адресная)', 'PATCH /sms/:id canceled (пользователь)', 'PATCH /sms/:id processing (устройство)',
             'PATCH /sms/:id sent (устройство)', 'DELETE /sms/:id', 'GET /sms (список, панель)']:
    x = sorted(out.get(name, []))
    if not x:
        continue
    r = dict(n=len(x), p50=q(x, 50), p95=q(x, 95), p99=q(x, 99), mean=sum(x) / len(x), max=x[-1])
    res[name] = r
    print(f"{name:46} {r['n']:4d} {r['p50']:7.2f} {r['p95']:7.2f} {r['p99']:7.2f} {r['mean']:7.2f} {r['max']:8.2f}")
if len(sys.argv) > 2:
    json.dump(res, open(sys.argv[2], 'w'), ensure_ascii=False, indent=1)
