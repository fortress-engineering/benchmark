"""Disconnected controls for a separately frozen post-onboarding population."""

from unittest import TestCase
from unittest.mock import patch

from campaigns import test_study
from campaigns.archive import fingerprint
from campaigns.continuation import allocation, resume
from campaigns.population import plan
from campaigns.study import _History, control_context, nominate, scope
from trials.release import conditions


class Successor(TestCase):
    def setUp(self):
        s = self.s = test_study.Schedule()
        self.addCleanup(s.doCleanups)
        s.setUp()
        db = self.db = s.db
        prior = dict(parent=s.study, offset=16, hold=db.put(b"earlier"))
        self.parent = s.study = db.save(plan("2" * 64, continuation=prior))
        first = s.wave("A")
        self.before = s.wave("B", first)
        self.rows = scope(db, self.parent)
        self.cut = next(
            i
            for i, r in enumerate(self.rows)
            if r["stage"] == "B" and r["kind"] != "onboarding"
        )
        self.link = dict(
            parent=self.parent,
            offset=self.cut,
            previous=prior,
            failure=db.put(b"failure"),
        )
        self.study = s.study = db.save(plan("2" * 64, continuation=self.link))
        self.after = s.wave("B", s.wave("A"))
        self.assertEqual(self.rows, scope(db, self.study))

    def bind(self, **overrides):
        db = self.db
        config = conditions()
        reg = dict(
            conditions=config,
            reviewer="reviewer",
            operator="operator",
            client="client",
            tariff=None,
        )
        decision = dict(
            schema="study-successor/1",
            parent=self.parent,
            study=self.study,
            failure=self.link["failure"],
            reviewer=reg["reviewer"],
            wave=self.after,
            previous_wave=self.before,
            conditions=config,
            order=fingerprint(self.rows[self.cut :]),
            qualified=True,
            retry_authorized=False,
            dispatch_authorized=False,
            evidence=self.s.protocol,
            authorization=self.s.protocol,
            preregistration=self.s.protocol,
        )
        bridge = db.save(decision | overrides)
        db.pin("seal", fingerprint([self.parent, "successor"]), bridge)

        def prefix(store, parent, offset):
            self.assertEqual((parent, offset), (self.parent, self.cut))
            h = _History(store, parent)
            h.sources["prefix"] = "source"
            h.controls["prefix"] = "control"
            h.holds.append("old")
            h.end = 9
            h.threads.add("earlier")
            h.turns.add("unique")
            h.exercise = "frozen"
            h.pair = lambda _: ("pair", "reg", "method", reg)
            return h

        self.enterContext(patch("campaigns.study._before_pair", prefix))
        self.enterContext(
            patch("campaigns.recovery.failed_edit", return_value=self.link["failure"])
        )
        return bridge

    def join(self):
        return resume(self.db, self.study, self.rows, self.cut, self.link)

    def test_disjoint_timeline(self):
        bridge = self.bind()
        h = self.join()
        self.assertEqual(h.context(self.cut)["continuation"], bridge)
        self.assertEqual(h.context(self.cut)["prior"], self.link["failure"])
        self.assertEqual((h.study, h.exercise, h.end), (self.study, "frozen", 9))
        self.assertEqual(h.turns, {"unique"})
        self.assertEqual(h.threads, {"earlier"})
        self.assertEqual(
            (h.sources, h.controls, h.incidents, h.holds), ({}, {}, {}, [])
        )
        slot = self.rows[self.cut]["id"]
        self.db.replica.pin("plan", fingerprint([self.parent, slot]), self.s.protocol)
        with self.assertRaises((FileNotFoundError, ValueError)):
            self.join()

    def test_terminal_opening(self):
        self.bind()
        h = self.join()
        key, _ = allocation(h, self.cut)
        pair = self.db.put(b"consumed")
        self.db.pin("seal", key, pair)
        self.db.pin("seal", fingerprint([pair, "hold"]), self.s.protocol)
        with self.assertRaisesRegex(ValueError, "terminal opening"):
            allocation(h, self.cut)

    def test_contradictory_opening(self):
        self.bind()
        h = self.join()
        key, _ = allocation(h, self.cut)
        pair = self.db.put(b"rejected")
        self.db.pin("seal", key, pair)
        self.db.pin("seal", fingerprint([pair, "review"]), self.s.protocol)
        self.db.replica.pin("seal", fingerprint([pair, "failure"]), self.s.protocol)
        with self.assertRaisesRegex(ValueError, "conflicting"):
            allocation(h, self.cut)

    def test_cannot_claim_prefix(self):
        with self.assertRaisesRegex(ValueError, "historical position"):
            nominate(
                self.db,
                self.study,
                [self.rows[self.cut - 1]["id"]],
                "fixture",
                "reviewer",
            )
        with self.assertRaisesRegex(ValueError, "continuation schedule"):
            control_context(self.db, self.study, self.cut - 16)

    def test_wrong_order(self):
        self.bind(order=fingerprint(self.rows))
        with self.assertRaisesRegex(ValueError, "unreviewed"):
            self.join()

    def test_no_retry(self):
        self.bind(retry_authorized=True)
        with self.assertRaisesRegex(ValueError, "unreviewed"):
            self.join()

    def test_identity_change(self):
        self.bind(conditions=dict(conditions(), reasoning="medium"))
        with self.assertRaisesRegex(ValueError, "policy drift"):
            self.join()

    def test_changed_evaluator(self):
        config = conditions()
        config["instruments"]["campaigns/judge.py"] = self.s.protocol
        self.bind(conditions=config)
        with self.assertRaisesRegex(ValueError, "unapproved instrument"):
            self.join()

    def test_unmirrored_evidence(self):
        self.bind(evidence="a" * 64)
        with self.assertRaises((FileNotFoundError, ValueError)):
            self.join()
