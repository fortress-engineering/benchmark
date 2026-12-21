import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

from campaigns.archive import Archive
from execution.sandbox import bounded, docker, execute


class Sandbox(unittest.TestCase):
    def test_limits(self):
        result=bounded([sys.executable,'-c','print("a"*5000)'],b'',time.monotonic()+10,100)
        self.assertEqual(result['reason'],'output_limit')
        self.assertEqual(len(result['stdout']),100)
        result=bounded([sys.executable,'-c','import time;time.sleep(10)'],b'',time.monotonic()+.1,100)
        self.assertEqual(result['reason'],'timeout')

    def test_meter(self):
        with tempfile.TemporaryDirectory() as d:
            store=Archive(Path(d)/'private')
            src=Path(d)/'source'
            src.mkdir()
            (src/'public').write_text('shown')
            key=store.capture(src)
            result=execute(store,key,['sh','-ec',"""
test ! -w /src
test ! -e /private
test ! -e /var/run/docker.sock
test ! -e /sys/class/net/eth0
test -z "$OPENAI_API_KEY"
test "$(id -u)" = 65534
cat public
"""],30)
            self.assertEqual(result['exit'],0,result)
            self.assertEqual(result['stdout'],'shown')
            self.assertGreater(result['cpu_ns'],0)
            self.assertGreater(result['peak_bytes'],0)
            self.assertFalse(docker('ps','-aq','--filter','id='+result['container']).strip())
