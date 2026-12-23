"""Monitoring tests for partial notifications, including interrupted receipts."""

from copy import deepcopy
from unittest import TestCase
from measurements.interference import _capacity
from trials import test_capacity_sequence


class Revalidation(TestCase):
    def test_counter_and_malformed(self):
        t = test_capacity_sequence.CapacitySequence()
        t.setUp()
        raw = t.run_turn()
        signals = set()
        report = _capacity(raw["metadata"], 1, signals)
        self.assertFalse(signals)
        self.assertEqual(report["checks"], 3)
        self.assertEqual(
            [r.get("confirmed_by") for r in report["samples"]], [None, None, 4, 4, None]
        )
        for idx in [2, 3, 4]:
            for value in [None, [], {}, False]:
                meta = deepcopy(raw["metadata"])
                meta["limits"][idx] = value
                signals = set()
                _capacity(meta, 1, signals)
                self.assertIn("capacity_unconfirmed", signals)
