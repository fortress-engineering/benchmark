"""Offline interruptions using two temporary archives and scripted turns."""

import json
import unittest
from unittest.mock import patch

from campaigns import test_study
from campaigns.archive import fingerprint, identity
from campaigns.recovery import interrupted
from campaigns.replica import validation
from campaigns.study import _History, control_context
from execution.provider import ProviderError
from execution.subscription import Codex
from trials import configuration, dispatch, prepare, register
from trials.test_trials import FINISH, SUBMIT, scripted_access, scripted_turn


class Recovery(unittest.TestCase):
    def setUp(self):
        fixture = test_study.Schedule()
        self.addCleanup(fixture.doCleanups)
        fixture.setUp()
        db = self.db = fixture.db
        self.fixture = fixture
        self.study = fixture.study
        guard = db.put(b"guard")
        rubric = db.save(
            dict(schema="neutral-truth/1", guard=guard, answers=["ok"], criteria="read")
        )
        configs = [
            configuration(
                db,
                fixture.subject,
                "control",
                n,
                readonly=n == 15,
                hidden=[guard, rubric],
            )
            for n in (15, 30)
        ]
        pair = self.pair = db.save(
            dict(
                schema="neutral-pair/1",
                source=fixture.subject,
                rubric=rubric,
                configs=list(map(fingerprint, configs)),
                **control_context(db, self.study, 0),
            )
        )
        db.pin("seal", fingerprint([self.study, "control", 0]), pair)
        reg = self.reg = register(
            db,
            configs,
            study=pair,
            operator="fixture",
            reviewer="reviewer",
            neutral=True,
        )
        self.method = db.save(
            dict(schema="neutral-method/1", registration=reg, files={"f": guard})
        )
        db.pin("seal", fingerprint([reg, "method"]), self.method)
        gates = fixture.gates(reg)
        self.read, self.edit = [
            prepare(db, reg, i, cfg, gates) for i, cfg in enumerate(configs)
        ]
        self.results = []

    def reading(self):
        action = json.dumps(dict(action="finish", answer='["ok"]'))
        result = self.fixture.play(self.read, action=action)
        self.results.append(fingerprint(result))
        review = self.db.save(
            dict(
                schema="neutral-reading/1",
                reviewer="reviewer",
                result=self.results[0],
                passed=True,
                evidence=self.db.put(b"checked"),
            )
        )
        self.db.pin("seal", fingerprint([self.read, "reading"]), review)
        return review

    def fail_turn(
        self, action='{"action":"list"}', reason="cannot confirm included-only capacity"
    ):
        def reply(agent, *args):
            if not agent.requests:
                return scripted_turn(agent, [action], "control")
            scripted_access(agent)
            i = len(agent.meta["limits"]) - 1
            agent.mark("request_sent", capacity=i)
            agent.meta["start_order"].append(
                dict(frames=[], reply=identity(b"pending"))
            )
            agent.mark("request_accepted", thread="control", turn="pending")
            agent.mark("first_visible", turn="pending", item="m1")
            sample = dict(agent.meta["limits"][i], spendControlReached=None)
            agent.meta["limits"].extend([sample, sample])
            agent.meta["rechecks"] = [
                dict(capacity=i, notification=i + 1, turn="pending")
            ]
            raise ProviderError(reason)

        with patch.object(Codex, "next", reply):
            result = dispatch(self.db, self.edit if self.results else self.read)
        self.results.append(fingerprint(result))

    def hold(self, **changes):
        record = dict(
            schema="trial-control-hold/1",
            pair=self.pair,
            registration=self.reg,
            method=self.method,
            results=self.results,
            reviewer="reviewer",
            evidence=self.db.put(b"review"),
            allow_new_registration=True,
            dispatch_authorized=False,
        )
        record.update(changes)
        key = self.db.save(record)
        self.db.pin("seal", fingerprint([self.pair, "hold"]), key)
        return key

    def replay(self, history=None):
        with validation(self.db):
            history = history or _History(self.db, self.study)
            return interrupted(history, 0, *history.pair(0))

    def test_failed_read_preserves_history(self):
        self.fail_turn()
        hold = self.hold()
        history = _History(self.db, self.study)
        self.assertEqual(self.replay(history), hold)
        self.assertEqual(history.threads, {"control"})
        self.assertEqual(history.turns, {"control/0", "pending"})
        self.assertGreater(history.end, 0)
        self.assertEqual(history.controls, {})
        self.assertIsNone(history.prior)
        history = _History(self.db, self.study)
        history.turns.add("pending")
        with self.assertRaisesRegex(ValueError, "reused turn"):
            self.replay(history)
        self.db.replica.pin("start", self.edit, hold)
        with self.assertRaisesRegex(ValueError, "conflicting control start"):
            self.replay()

    def test_failed_edit_requires_review(self):
        review = self.reading()
        self.fail_turn()
        hold = self.hold()
        history = _History(self.db, self.study)
        self.assertEqual(self.replay(history), hold)
        self.assertEqual(history.threads, {self.read, "control"})
        self.db.replica.pin("correction", review, hold)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            self.replay()

    def test_no_success_replacement(self):
        self.reading()
        self.results.append(fingerprint(self.fixture.play(self.edit, action=FINISH)))
        self.hold()
        with self.assertRaisesRegex(ValueError, "no eligible control interruption"):
            self.replay()

    def test_previous_submission(self):
        self.fail_turn(action=SUBMIT)
        self.hold()
        with self.assertRaisesRegex(ValueError, "unqualified control interruption"):
            self.replay()

    def test_other_failure(self):
        self.fail_turn(reason="provider interruption")
        self.hold()
        with self.assertRaisesRegex(ValueError, "unqualified control interruption"):
            self.replay()

    def test_conflicting_seal(self):
        self.fail_turn()
        self.db.replica.pin("seal", fingerprint([self.pair, "review"]), self.hold())
        with self.assertRaisesRegex(ValueError, "conflicting control seal"):
            self.replay()

    def test_review_on_failure(self):
        self.fail_turn()
        self.db.pin("seal", fingerprint([self.read, "reading"]), self.hold())
        with self.assertRaisesRegex(ValueError, "conflicting control seal"):
            self.replay()

    def test_no_later_receipt(self):
        self.fail_turn()
        self.db.replica.pin("receipt", fingerprint([self.edit, "raw"]), self.hold())
        with self.assertRaisesRegex(ValueError, "conflicting control receipt"):
            self.replay()

    def test_hold_must_be_exact(self):
        self.fail_turn()
        self.hold(dispatch_authorized=0)
        with self.assertRaisesRegex(ValueError, "unbound control hold"):
            self.replay()
