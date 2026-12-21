import json
import unittest
from pathlib import Path

from execution.worker import worker


class Isolation(unittest.TestCase):
    def test_synthetic_worker(self):
        src = Path(__file__).resolve().parents[1] / "implementations/conventional_go"
        probe = """set -eu
test ! -e /src/.git
test ! -e /evaluation
test ! -w /src
test ! -e /sys/class/net/eth0
test "$(id -u)" = 65534
go run .
"""
        reply = worker(src, ["sh", "-c", probe], '{"Op":"report"}\n')
        self.assertEqual(json.loads(reply), dict(Code="ok", State=dict(
            Products={}, Customers={}, Orders={}, History=[], Revenue=0)))

