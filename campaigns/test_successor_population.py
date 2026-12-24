"""Synthetic successor allocation and isolated enrollment checks."""

from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase
from unittest.mock import patch

from campaigns.archive import Archive, fingerprint
from campaigns.population import CONTROL_INTERVAL, plan
from campaigns.replica import Replicated
from measurements.enrollment import reconcile


class SuccessorPopulation(TestCase):
    @classmethod
    def setUpClass(cls):
        cls.seed = "1" * 64
        cls.base = plan(cls.seed)
        cls.pilot = dict(
            parent=fingerprint(cls.base), offset=CONTROL_INTERVAL, hold="2" * 64
        )
        cls.previous = plan(cls.seed, continuation=cls.pilot)
        rows = cls.base["order"]
        cls.cut = 1 + max(
            i
            for i, r in enumerate(rows)
            if r["stage"] == "B" and r["kind"] == "onboarding"
        )
        cls.link = dict(
            parent=fingerprint(cls.previous),
            previous=cls.pilot,
            offset=cls.cut,
            failure="3" * 64,
        )
        cls.successor = plan(cls.seed, continuation=cls.link)

    def test_same_schedule_and_distinct_identity(self):
        self.assertEqual(self.previous, dict(self.base, continuation=self.pilot))
        self.assertEqual(self.successor, dict(self.base, continuation=self.link))
        self.assertNotEqual(fingerprint(self.successor), fingerprint(self.previous))
        available = set()
        for row in self.successor["order"][self.cut :]:
            for parent in (row["after"], row["briefing"]):
                if parent:
                    self.assertIn(parent, available)
            available.add(row["id"])

    def test_no_shift_or_reallocation(self):
        for change in (
            dict(offset=self.cut - CONTROL_INTERVAL),
            dict(offset=self.cut + CONTROL_INTERVAL),
            dict(offset=float(self.cut)),
            dict(extra=True),
            dict(failure="G" * 64),
            dict(failure=None),
            dict(parent=fingerprint(self.base)),
            dict(previous=dict(self.pilot, hold="4" * 64)),
            dict(previous=self.link, parent=fingerprint(self.successor)),
        ):
            with self.subTest(change=change), self.assertRaises(ValueError):
                plan(self.seed, continuation=self.link | change)
        with self.assertRaises(ValueError):
            plan("5" * 64, continuation=self.link)
        with self.assertRaises(ValueError):
            plan(self.seed, continuation=self.link, validation=False)

    def test_reject_invalid_ancestry_even_with_matching_digest(self):
        for bad in (
            None,
            [],
            {},
            dict(self.pilot, hold="X" * 64),
            dict(self.pilot, parent="4" * 64),
            dict(self.pilot, offset=True),
            dict(self.pilot, extra="unplanned"),
        ):
            digest = fingerprint(dict(self.base, continuation=bad))
            with self.subTest(previous=bad), self.assertRaises(ValueError):
                plan(
                    self.seed, continuation=dict(self.link, previous=bad, parent=digest)
                )

    def enrollment(self, design, stage, *, mix_plan=False, mix_closure=False):
        # Exercise the real design, plan and closure pins without generating
        # receipts. Isolate enrollment from independent schedule replay.
        with TemporaryDirectory() as tmp:
            db = Replicated.__new__(Replicated)
            Archive.__init__(db, Path(tmp) / "a")
            db.replica = Archive(Path(tmp) / "b")
            study = db.save(design)
            rows = [r for r in design["order"] if r["stage"] == stage]
            future = [
                r for r in rows if design != self.successor or r["kind"] != "onboarding"
            ]
            arm, scale = rows[0]["arm"], rows[0]["scale"]
            units = {
                r["id"]: None
                for r in (rows if mix_plan else future)
                if r["arm"] == arm and r["scale"] == scale
            }
            spec = dict(
                study=study,
                stage=stage,
                scope="stage",
                arm=arm,
                scale=scale,
                units=units,
            )
            key = db.save(spec)
            db.pin("seal", key, key)
            close = dict(
                schema="measurement-close/1",
                study=study,
                stage=stage,
                scope="stage",
                sources={r["id"]: None for r in (rows if mix_closure else future)},
            )
            db.pin("seal", fingerprint([study, stage, "stage"]), db.save(close))
            with patch("campaigns.study.reconcile", return_value=close):
                record, observed, slots = reconcile(db, key, spec)
            self.assertTrue(record["blocked"])
            self.assertFalse(observed)
            return set(record["ledger"]), slots

    def test_no_cross_series_measurement(self):
        with self.assertRaisesRegex(ValueError, "pilot belongs"):
            self.enrollment(self.successor, "A")
        with self.assertRaisesRegex(ValueError, "foreign cell"):
            self.enrollment(self.successor, "B", mix_plan=True)
        with self.assertRaisesRegex(ValueError, "incomplete closure"):
            self.enrollment(self.successor, "B", mix_closure=True)
        prefix = {r["id"] for r in self.base["order"][: self.cut]}
        for stage in "BDC":
            ledger, slots = self.enrollment(self.successor, stage)
            self.assertTrue(prefix.isdisjoint(slots))
            self.assertTrue(prefix.isdisjoint(ledger))
            self.assertTrue(
                {k for k, v in slots.items() if v["stage"] == stage} <= ledger
            )
            if stage == "C":
                self.assertTrue(any(slots[k]["stage"] == "B" for k in ledger))

    def test_pilot_continuation_still_includes_predecessor(self):
        for stage in "AB":
            ledger, _ = self.enrollment(self.previous, stage)
            expected = {r["id"] for r in self.base["order"] if r["stage"] == stage}
            self.assertEqual(ledger, expected)
