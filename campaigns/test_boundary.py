"""Offline replay of an incorrect completed neutral edit at a study boundary."""

import unittest
from unittest.mock import patch

from campaigns import test_recovery
from campaigns.archive import fingerprint
from campaigns.recovery import failed_edit
from campaigns.replica import validation
from campaigns.study import _History
from trials.test_trials import FINISH


class FailedEdit(unittest.TestCase):
    def setUp(self):
        # The recovery fixture disables external calls and uses temporary stores.
        self.case = case = test_recovery.Recovery()
        self.addCleanup(case.doCleanups)
        case.setUp()
        self.db = case.db
        self.reading = case.reading()

    def record(self, *, edit=None, interrupted=False, reverse=False, **changes):
        case, db = self.case, self.db
        if interrupted:
            case.fail_turn()
        else:
            result = case.fixture.play(case.edit, action=FINISH)
            self.assertTrue(result["valid"])
            case.results.append(fingerprint(result))
        self.edit_evidence = db.put(b"independent edit assessment")
        verdict = dict(
            schema="neutral-editing/1",
            result=case.results[1],
            reviewer="reviewer",
            passed=False,
            evidence=self.edit_evidence,
        )
        self.editing = db.save(verdict | (edit or {}))
        self.evidence = db.put(b"independent boundary assessment")
        record = dict(
            schema="neutral-failure/1",
            pair=case.pair,
            registration=case.reg,
            method=case.method,
            reviewer="reviewer",
            results=case.results[::-1] if reverse else case.results,
            editing=self.editing,
            evidence=self.evidence,
            dispatch_authorized=False,
            retry_authorized=False,
        )
        key = db.save(record | changes)
        db.pin("seal", fingerprint([case.pair, "failure"]), key)
        return key

    def replay(self, history=None, offset=0, **changes):
        history = history or _History(self.db, self.case.study)
        with validation(self.db):
            pair, registration, method, reg = history.pair(0)
            arguments = dict(
                pair=pair, registration=registration, method=method, reg=reg
            )
            return failed_edit(history, offset, **(arguments | changes))

    def test_replay_preserves_consumption_without_clearance(self):
        failure = self.record()
        history = _History(self.db, self.case.study)
        self.assertEqual(self.replay(history), failure)
        self.assertEqual(history.threads, {self.case.read, self.case.edit})
        self.assertEqual(history.turns, {f"{k}/0" for k in history.threads})
        self.assertGreater(history.end, 0)
        self.assertEqual(history.controls, {})
        self.assertEqual(history.sources, {})
        self.assertIsNone(history.prior)
        with self.assertRaises(ValueError):
            self.replay(history)

    def test_interruption_is_distinct(self):
        self.record(interrupted=True)
        with self.assertRaises(ValueError):
            self.replay()

    def test_monitoring_stop(self):
        self.record()
        history = _History(self.db, self.case.study)
        with patch.object(history, "observe", side_effect=[False, True]):
            with self.assertRaises(ValueError):
                self.replay(history)

    def test_wrong_binding(self):
        self.record()
        reg = self.db.load(self.case.reg, "trial-registration/1")
        for changes in (
            dict(offset=False),
            dict(offset=1),
            dict(reg=dict(reg, reviewer="other")),
            dict(method=self.editing),
        ):
            with self.subTest(changes=tuple(changes)), self.assertRaises(ValueError):
                self.replay(**changes)

    def test_conflicting_review_on_primary(self):
        key = self.record()
        self.db.pin("seal", fingerprint([self.case.pair, "review"]), key)
        with self.assertRaises(ValueError):
            self.replay()

    def test_conflicting_hold_on_replica(self):
        key = self.record()
        self.db.replica.pin("seal", fingerprint([self.case.pair, "hold"]), key)
        with self.assertRaises(ValueError):
            self.replay()

    def test_boolean_dispatch_required(self):
        self.record(dispatch_authorized=0)
        with self.assertRaises(ValueError):
            self.replay()

    def test_retry_permission_rejected(self):
        self.record(retry_authorized=True)
        with self.assertRaises(ValueError):
            self.replay()

    def test_wrong_failure_reviewer(self):
        self.record(reviewer="fixture")
        with self.assertRaises(ValueError):
            self.replay()

    def test_wrong_result_order(self):
        self.record(reverse=True)
        with self.assertRaises(ValueError):
            self.replay()

    def test_unbound_verdict(self):
        self.record(edit=dict(result=self.case.results[0]))
        with self.assertRaises(ValueError):
            self.replay()

    def test_wrong_verdict_reviewer(self):
        self.record(edit=dict(reviewer="fixture"))
        with self.assertRaises(ValueError):
            self.replay()

    def test_ambiguous_verdict(self):
        self.record(edit=dict(passed=0))
        with self.assertRaises(ValueError):
            self.replay()

    def test_passing_edit(self):
        self.record(edit=dict(passed=True))
        with self.assertRaises(ValueError):
            self.replay()

    def test_withdrawn_reading(self):
        failure = self.record()
        self.db.replica.pin("correction", self.reading, failure)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            self.replay()

    def corrected(self, key):
        self.db.replica.pin("correction", key, self.case.pair)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            self.replay()

    def test_withdrawn_edit_evidence(self):
        self.record()
        self.corrected(self.edit_evidence)

    def test_withdrawn_verdict(self):
        self.record()
        self.corrected(self.editing)

    def test_withdrawn_failure_evidence(self):
        self.record()
        self.corrected(self.evidence)

    def test_withdrawn_failure(self):
        self.corrected(self.record())
