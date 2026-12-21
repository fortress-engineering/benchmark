"""Synthetic acceptance instrumentation checks. Never runs a model."""
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from evaluation.acceptance import qualify

ROOT = Path(__file__).resolve().parents[1]


class Workflow(unittest.TestCase):
    def test_refund_control(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp)
            src = work / 'src'
            shutil.copytree(ROOT / 'implementations/conventional_go', src)
            exe = work / 'sample.exe'

            def build():
                subprocess.run(['go', 'build', '-o', str(exe), '.'], cwd=src, check=True)

            build()
            qualify(exe)
            path = src / 'internal/shop/shop.go'
            original = path.read_text()
            self.assertEqual(original.count('delta = -o.Total'), 1)
            path.write_text(original.replace('delta = -o.Total', 'delta = 0'))
            build()
            with self.assertRaisesRegex(ValueError, 'incorrect observation at 9 return'):
                qualify(exe)

