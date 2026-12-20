"""Optional native CPU metrics. Missing readings are omitted, never set to zero."""
import ctypes
import os
import re
import subprocess
import threading
import time
from pathlib import Path


def parse_power(line):
    match = re.fullmatch(r'([EP]\d*-Cluster) HW active frequency: ([\d.]+) MHz', line.strip())
    if match:
        return f'host_cpu_frequency_hertz{{unit="{match[1]}",source="powermetrics"}}', float(match[2]) * 1e6
    match = re.fullmatch(r'CPU Power: ([\d.]+) mW', line.strip())
    if match:
        return 'host_cpu_power_watts', float(match[1]) / 1000
    match = re.fullmatch(r'Current pressure level: ([a-zA-Z ]+)', line.strip())
    if match:
        return 'host_thermal_pressure', match[1]


class PowerMetrics:
    def __init__(self, noninteractive=False):
        self.noninteractive = noninteractive
        self.samples = {}
        self.lock = threading.Lock()

    def __enter__(self):
        self.proc = subprocess.Popen(
            ['/usr/bin/sudo', *(['-n'] if self.noninteractive else []), '/usr/bin/powermetrics', '-i', '1000', '-b', '1',
             '-s', 'cpu_power,thermal'],
            stdout=subprocess.PIPE, text=True, errors='replace', env={**os.environ, 'LC_ALL': 'C'},
        )
        threading.Thread(target=self.read, daemon=True).start()
        return self

    def read(self):
        seen = set()
        for line in self.proc.stdout:
            sample = parse_power(line)
            if sample:
                with self.lock:
                    self.samples[sample[0]] = (time.monotonic(), sample[1])
                if sample[0] not in seen:
                    print(f'powermetrics | {sample[0]} = {sample[1]}', flush=True)
                    seen.add(sample[0])

    def metrics(self):
        if self.proc.poll() is not None:
            raise RuntimeError('powermetrics stopped. Check sudo access or omit --powermetrics.')
        with self.lock:
            data = self.samples.copy()
        for key, (stamp, value) in data.items():
            if time.monotonic() - stamp > 2.5:
                continue
            if key == 'host_thermal_pressure':
                yield f'{key}{{level="{value}"}} 1'
            else:
                yield f'{key} {value}'

    def __exit__(self, *_):
        if self.proc.poll() is None:
            self.proc.terminate()
        self.proc.wait(timeout=5)


def linux_metrics(root=Path('/sys')):
    for core in (root / 'devices/system/cpu').glob('cpu[0-9]*'):
        for file in ('cpuinfo_cur_freq', 'scaling_cur_freq'):
            try:
                hz = int((core / 'cpufreq' / file).read_text()) * 1000
            except (OSError, ValueError):
                continue
            yield f'host_cpu_frequency_hertz{{unit="{core.name}",source="{file}"}} {hz}'
            break
        try:
            count = int((core / 'thermal_throttle/core_throttle_count').read_text())
            yield f'host_cpu_throttle_events_total{{unit="{core.name}"}} {count}'
        except (OSError, ValueError):
            pass
    for zone in (root / 'class/thermal').glob('thermal_zone*'):
        try:
            temp = int((zone / 'temp').read_text()) / 1000
            yield f'host_thermal_zone_celsius{{zone="{zone.name}"}} {temp}'
        except (OSError, ValueError):
            pass


class ProcessorPower(ctypes.Structure):
    _fields_ = [(name, ctypes.c_uint32) for name in
                ('number', 'max_mhz', 'current_mhz', 'limit_mhz', 'max_idle', 'idle')]


def windows_metrics():
    # Windows PROCESSOR_POWER_INFORMATION, one entry per logical processor.
    data = (ProcessorPower * (os.cpu_count() or 1))()
    if ctypes.windll.powrprof.CallNtPowerInformation(11, None, 0, data, ctypes.sizeof(data)):
        return
    for core in data:
        if core.current_mhz:
            yield f'host_cpu_frequency_hertz{{unit="cpu{core.number}",source="windows"}} {core.current_mhz * 1000000}'
        if core.limit_mhz:
            yield f'host_cpu_limit_hertz{{unit="cpu{core.number}"}} {core.limit_mhz * 1000000}'
