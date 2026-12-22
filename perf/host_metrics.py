"""Run on the actual host (not inside Docker/WSL) during a load test."""
import argparse
from contextlib import nullcontext
import gzip
import os
import platform
import subprocess
import time
from pathlib import Path

import psutil

from cpu_metrics import PowerMetrics, linux_metrics, windows_metrics

ROOT = Path(__file__).resolve().parent / "results"


def mac_processes(output):
    for row in output.splitlines():
        fields = row.split(None, 3)
        if len(fields) < 3 or fields[0] == '0':
            continue
        pid, duration, rss = fields[:3]
        seconds = 0
        try:
            for value in duration.split(':'):
                seconds = seconds * 60 + float(value)
        except ValueError:
            seconds = None
        yield int(pid), fields[3].rstrip() if len(fields) == 4 else None, seconds, int(rss) * 1024 if rss.isdigit() else None


def processes():
    if platform.system() == 'Darwin':
        # macOS exposes more system processes via ps than via proc_pidinfo.
        output = subprocess.check_output(
            ['/bin/ps', '-A', '-o', 'pid=,time=,rss=,ucomm='],
            encoding='utf-8', errors='replace', env={'LC_ALL': 'C'},
        )
        yield from mac_processes(output)
        return
    for proc in psutil.process_iter(['name', 'cpu_times', 'memory_info']):
        if proc.pid:
            info = proc.info
            cpu, mem = info['cpu_times'], info['memory_info']
            yield proc.pid, info['name'], cpu.user + cpu.system if cpu else None, mem.rss if mem else None


def collect(power=None):
    now = time.time()
    vm = psutil.virtual_memory()
    swap = psutil.swap_memory()
    lines = [
        f'host_sample_timestamp_seconds {now}',
        f'host_cpu_percent {psutil.cpu_percent()}',
        f'host_cpu_logical_count {psutil.cpu_count()}',
        f'host_memory_total_bytes {vm.total}',
        f'host_memory_available_bytes {vm.available}',
        f'host_swap_used_bytes {swap.used}',
        f'host_swap_total_bytes {swap.total}',
    ]
    if platform.system() != 'Windows':
        lines += [f'host_swap_in_bytes_total {swap.sin}', f'host_swap_out_bytes_total {swap.sout}']
    for i, usage in enumerate(psutil.cpu_percent(percpu=True)):
        lines.append(f'host_core_percent{{core="{i}"}} {usage}')
    try:
        freq = psutil.cpu_freq()
        if freq and freq.current > 0:
            lines.append(f'host_reported_frequency_hertz {freq.current * 1e6}')
    except (OSError, NotImplementedError, AttributeError, psutil.Error):
        pass

    if power:
        lines.extend(power.metrics())
    elif platform.system() == 'Linux':
        lines.extend(linux_metrics())
    elif platform.system() == 'Windows':
        lines.extend(windows_metrics())

    partial = count = 0
    for pid, name, cpu, mem in processes():
        partial += int(None in (name, cpu, mem))
        name = (name or 'unknown').encode('utf-8', 'replace').decode()
        name = name.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n').replace('\r', ' ')
        labels = f'pid="{pid}",name="{name}"'
        if cpu is not None:
            lines.append(f'host_process_cpu_seconds_total{{{labels}}} {cpu}')
        if mem is not None:
            lines.append(f'host_process_resident_bytes{{{labels}}} {mem}')
        count += 1
    lines += [f'host_process_count {count}', f'host_process_partial_count {partial}']
    return ('\n'.join(lines) + '\n').encode()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--seconds', type=int, default=0, help='0 = until Ctrl+C')
    parser.add_argument('--powermetrics', action='store_true', help='macOS: run powermetrics via sudo')
    parser.add_argument('--run-dir', type=Path, help='test directory managed by run.sh')
    args = parser.parse_args()
    if args.powermetrics and platform.system() != 'Darwin':
        parser.error('--powermetrics requires macOS')
    live = ROOT / 'host-live'
    live.mkdir(parents=True, exist_ok=True)
    target = live / 'host.prom'
    tmp = target.with_suffix('.tmp')
    archive = ROOT / 'host-history' / time.strftime('%Y%m%d-%H%M%S.prom.gz')
    if args.run_dir:
        archive = args.run_dir / 'host.prom.gz'
    archive.parent.mkdir(exist_ok=True)
    psutil.cpu_percent()
    psutil.cpu_percent(percpu=True)
    print(f'{platform.system()} | {archive}', flush=True)
    start = deadline = time.monotonic()
    try:
        source = PowerMetrics(noninteractive=bool(args.run_dir)) if args.powermetrics else nullcontext()
        with source as power, gzip.open(archive, 'xb', compresslevel=1) as log:
            while not args.seconds or deadline - start < args.seconds:
                if args.run_dir and (args.run_dir / 'host.stop').exists():
                    break
                deadline += 1
                time.sleep(max(0, deadline - time.monotonic()))
                data = collect(power)
                tmp.write_bytes(data)
                os.replace(tmp, target)
                log.write(data + b'\n')
                log.flush()
                if args.run_dir and not (args.run_dir / 'host.ready').exists():
                    (args.run_dir / 'host.ready').touch()
                if time.monotonic() - deadline >= 1:
                    deadline = time.monotonic()
    except KeyboardInterrupt:
        pass
    finally:
        if args.run_dir:
            (args.run_dir / 'host.ready').unlink(missing_ok=True)
        target.unlink(missing_ok=True)
        tmp.unlink(missing_ok=True)


if __name__ == '__main__':
    main()
