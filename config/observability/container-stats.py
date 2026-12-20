"""Метрики контейнеров через Docker API (как `docker stats`) — работает везде, где есть docker.sock.

Имена и метка name совпадают с cAdvisor, чтобы запросы дашборда не зависели от источника.
"""
import http.client, json, socket
import time
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
from http.server import BaseHTTPRequestHandler, HTTPServer


class Conn(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.connect("/var/run/docker.sock")


def get(path):
    c = Conn("docker")
    c.request("GET", path)
    return json.loads(c.getresponse().read())


def stats(c):
    try:
        return c["Names"][0].lstrip("/"), get(f"/containers/{c['Id']}/stats?stream=false&one-shot=true")
    except Exception:
        return None


def collect():
    with ThreadPoolExecutor(8) as ex:
        res = [r for r in ex.map(stats, get("/containers/json")) if r]
    out = {k: [] for k in ("cpu", "mem", "rx", "tx")}
    for name, s in res:
        out["cpu"].append((name, s["cpu_stats"]["cpu_usage"]["total_usage"] / 1e9))
        m = s["memory_stats"]
        cache = m.get("stats", {}).get("inactive_file", 0)
        out["mem"].append((name, m.get("usage", 0) - cache))
        nets = s.get("networks", {}).values()
        out["rx"].append((name, sum(n["rx_bytes"] for n in nets)))
        out["tx"].append((name, sum(n["tx_bytes"] for n in nets)))
    meta = {
        "cpu": ("container_cpu_usage_seconds_total", "counter"),
        "mem": ("container_memory_working_set_bytes", "gauge"),
        "rx": ("container_network_receive_bytes_total", "counter"),
        "tx": ("container_network_transmit_bytes_total", "counter"),
    }
    lines = []
    for k, (metric, typ) in meta.items():
        lines.append(f"# TYPE {metric} {typ}")
        lines += [f'{metric}{{name="{n}"}} {v}' for n, v in out[k]]
    return "\n".join(lines) + "\n"


class H(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/host":
            body = b""
            try:
                path = Path("/host-metrics/host.prom")
                if time.time() - path.stat().st_mtime < 5:
                    body = path.read_bytes()
            except FileNotFoundError:
                pass
        else:
            body = collect().encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


HTTPServer(("", 8080), H).serve_forever()
