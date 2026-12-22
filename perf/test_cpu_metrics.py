import io
import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

import cpu_metrics as cpu


class CpuTests(unittest.TestCase):
    def test_power_stream(self):
        power = cpu.PowerMetrics()
        power.proc = Mock()
        power.proc.poll.return_value = None
        power.proc.stdout = io.StringIO(
            'E-Cluster HW active frequency: 972 MHz\n'
            'P1-Cluster HW active frequency: 3200 MHz\n'
            'GPU HW active frequency: 100 MHz\n'
            'CPU Power: 1530 mW\nCurrent pressure level: Nominal\n')
        with patch.object(cpu.time, 'monotonic', return_value=1):
            power.read()
            self.assertEqual(list(power.metrics()), [
                'host_cpu_frequency_hertz{unit="E-Cluster",source="powermetrics"} 972000000.0',
                'host_cpu_frequency_hertz{unit="P1-Cluster",source="powermetrics"} 3200000000.0',
                'host_cpu_power_watts 1.53',
                'host_thermal_pressure{level="Nominal"} 1',
            ])
        with patch.object(cpu.time, 'monotonic', return_value=5):
            self.assertEqual(list(power.metrics()), [])

    def test_linux(self):
        with tempfile.TemporaryDirectory() as root:
            freq = Path(root) / 'devices/system/cpu/cpu0/cpufreq'
            freq.mkdir(parents=True)
            (freq / 'scaling_cur_freq').write_text('2100000')
            self.assertIn('2100000000', next(cpu.linux_metrics(Path(root))))
            (freq / 'cpuinfo_cur_freq').write_text('1900000')
            self.assertIn('1900000000', next(cpu.linux_metrics(Path(root))))

    def test_windows(self):
        def read(level, _, size, data, length):
            self.assertEqual((level, length), (11, 24))
            data[0].current_mhz = 1200
            data[0].limit_mhz = 1800
            return 0
        with patch.object(cpu.ctypes, 'windll', create=True) as dll, patch.object(cpu.os, 'cpu_count', return_value=1):
            dll.powrprof.CallNtPowerInformation.side_effect = read
            self.assertEqual(list(cpu.windows_metrics()), [
                'host_cpu_frequency_hertz{unit="cpu0",source="windows"} 1200000000',
                'host_cpu_limit_hertz{unit="cpu0"} 1800000000',
            ])
