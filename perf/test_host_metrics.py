import unittest
from unittest.mock import patch

import host_metrics as host


class HostMetricsTests(unittest.TestCase):
    def test_mac_processes(self):
        rows = "1 119:09.35 18368 launchd\n2 1:02:03.00 42 Some App  \n3 ? - unknown"
        self.assertEqual(list(host.mac_processes(rows)), [
            (1, "launchd", 7149.35, 18368 * 1024),
            (2, "Some App", 3723, 42 * 1024),
            (3, "unknown", None, None),
        ])

    @patch.object(host.psutil, 'cpu_freq', return_value=None, create=True)
    @patch.object(host.psutil, 'swap_memory')
    @patch.object(host, 'processes', return_value=[(42, 'a"b', None, 1024)])
    def test_missing_counters(self, processes, swap, freq):
        data = host.collect().decode()
        self.assertIn('host_process_partial_count 1', data)
        self.assertIn(r'name="a\"b"', data)
        self.assertNotIn('host_process_cpu_seconds_total', data)
        self.assertNotIn('host_reported_frequency_hertz', data)
