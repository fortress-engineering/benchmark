"""Fast local regression suite. Does not require the restricted shelf."""

import tempfile
import unittest
from pathlib import Path

from edition3.measure import coverage
from .build import ARMS, export
from .peer import transact
from .qualification import portfolio, truth, TRACE, BASE, SEND, REV, CLOSE, RECON, grant
from .study import scope


class Pilot(unittest.TestCase):
    def test_complete_trace(self):
        rows = truth(TRACE)
        self.assertEqual(rows[4][0]["Code"], "deferred")
        self.assertEqual(rows[4][1], ("send", "a", 272, "lost"))
        self.assertEqual(rows[6][0]["Credits"]["a"]["Posted"], 2)
        self.assertIsNone(rows[7][1])
        self.assertEqual(rows[-1][0]["Closed"], {"1": 0, "2": 272, "3": 0})
        self.assertEqual(rows[-1][0]["Remaining"], {"order": 8})

    def test_historical_projection(self):
        for name, seq in portfolio():
            with self.subTest(name=name):
                old = truth([dict(c, Version=1) for c in seq])
                new = truth([dict(c, Version=2) for c in seq])
                for (v1, call1), (v2, call2) in zip(old, new, strict=True):
                    self.assertEqual(call1, call2)
                    self.assertEqual(v1, dict(v2, Credits=None, Closed=None))

    def test_bank(self):
        with tempfile.TemporaryDirectory() as d:
            for ext in ("json", "db"):
                p = Path(d) / ("payment." + ext)
                self.assertEqual(transact(p, "reconcile", "a", 272, ""), "absent")
                self.assertEqual(transact(p, "send", "a", 272, "lost"), "lost")
                self.assertEqual(transact(p, "send", "a", 271, ""), "mismatch")
                self.assertEqual(transact(p, "reconcile", "a", 272, ""), "confirmed")

    def test_period_and_replay(self):
        seq = BASE + [SEND, CLOSE, REV, RECON, grant(), grant("b", 8)]
        state = truth(seq)[-1][0]
        self.assertEqual(state["Credits"]["b"]["Amount"], 728)
        self.assertEqual(state["Closed"], {"1": 272})
        self.assertEqual(state["Remaining"], {"order": 0})

    def test_boundary(self):
        with tempfile.TemporaryDirectory() as d:
            for arm in ARMS:
                names = export(arm, Path(d) / arm)
                self.assertIn("wire/host.go", names)
                self.assertTrue(all(k.endswith(".go") or k == "go.mod" for k in names))
            with self.assertRaises(ValueError):
                export("../wire", Path(d) / "exposed")

    def test_no_admission(self):
        p = scope(coverage())
        self.assertEqual(p["authorized_slots"], 0)
        self.assertEqual(list(p["planning"]), list("ABDC"))
        self.assertEqual(p["planning"]["D"], dict(slots=96, hours=72))
        self.assertEqual(p["instruments"]["E05"]["status"], "requires D")
        self.assertEqual(p["instruments"]["X01"]["status"], "requires C")
