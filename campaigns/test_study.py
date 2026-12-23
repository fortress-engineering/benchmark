"""Offline release and order controls for complete waves."""

from pathlib import Path
import tempfile
import json
import unittest
from unittest.mock import patch
from campaigns.archive import Archive, fingerprint
from campaigns.replica import Replicated, validation
from campaigns.population import ARMS, plan
from campaigns.study import (
    scope,
    control_context,
    reconcile,
    freeze,
    realize,
    release,
    eligible,
    nominate,
    source_key,
    task_key,
)
from trials import GATES, configuration, dispatch, prepare, register
from execution.provider import ProviderError
from execution.subscription import Codex
from trials.test_trials import snapshot, judge, scripted_turn, FINISH


class Schedule(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        db = self.db = Replicated.__new__(Replicated)
        Archive.__init__(db, Path(tmp.name) / "a")
        db.replica = Archive(Path(tmp.name) / "b")
        self.study = db.save(plan("2" * 64))
        self.subject = snapshot(db)
        self.rows = scope(db, self.study)
        self.inputs = {source_key(r): self.subject for r in self.rows}
        self.keys = {}
        self.protocol = db.put(b"protocol")
        self.judge = db.put(b"fixture judge")
        arm = dict(
            source=self.subject,
            base=self.subject,
            oracle=db.put(b"key"),
            qualification=db.put(b"proof"),
        )
        for row in self.rows:
            name = task_key(row)
            if name not in self.keys:
                task = dict(
                    schema="study-task/1",
                    name=name,
                    minutes=row["minutes"],
                    brief=name,
                    readonly=row["kind"] in ("onboard", "author", "onboarding"),
                    arms={k: arm for k in ARMS},
                    checks={
                        k: [k]
                        for k in (
                            "primary",
                            "hidden",
                            "native",
                            "adverse",
                            "compatibility",
                        )
                    },
                )
                self.keys[name] = db.save(task)
        self.enterContext(patch.dict("os.environ", BENCHMARK_SERVICE="a" * 64))
        self.enterContext(patch.object(Codex, "open", return_value=None))
        self.enterContext(
            patch("subprocess.Popen", side_effect=AssertionError("no provider"))
        )
        fake = patch("trials.release.client_id", return_value="c" * 64)
        fake.start()
        self.addCleanup(fake.stop)

    def keys_for(self, stage):
        return {
            task_key(r): self.keys[task_key(r)]
            for r in self.rows
            if r["stage"] == stage
        }

    def wave(self, stage, prior=None):
        key = freeze(
            self.db,
            self.study,
            stage,
            self.inputs,
            self.keys_for(stage),
            self.protocol,
            self.judge,
            prior,
        )
        self.db.pin("seal", key, key)
        return key

    def test_repeat_binding(self):
        prior = self.wave("B", self.wave("A"))
        name = "large/feature/anchor"
        item = self.db.load(self.keys[name], "study-task/1")
        self.keys[name] = self.db.save(dict(item, brief="different"))
        with self.assertRaisesRegex(ValueError, "convergence task"):
            self.wave("D", prior)
        self.keys[name] = fingerprint(item)
        self.wave("D", prior)
        base = "B/feature/anchor/1/large/clean"
        rep = "D/feature/anchor/2/large/clean"
        self.assertEqual(
            realize(self.db, self.study, base)[0], realize(self.db, self.study, rep)[0]
        )

    def gates(self, reg):
        db = self.db
        record = db.load(reg, "trial-registration/1")
        db.pin("seal", reg, reg)
        for key in record["truths"] or []:
            db.pin("seal", key, key)
        return {
            name: db.save(
                dict(
                    schema="trial-gate/1",
                    gate=name,
                    registration=reg,
                    client=record["client"],
                    conditions=fingerprint(record["conditions"]),
                    tariff=fingerprint(None),
                    owner="reviewer",
                    passed=True,
                    evidence=self.protocol,
                )
            )
            for name in GATES
            if not (record["neutral"] and name == "calibration")
        }

    def positions(self):
        self.wave("A")
        slots = [r["id"] for r in self.rows[:2]]
        reg = nominate(self.db, self.study, slots, "fixture", "reviewer")
        return release(self.db, reg, self.gates(reg))["authorities"]

    def play(self, auth, evaluator=None, action=FINISH):
        with patch.object(
            Codex, "next", lambda agent, *args: scripted_turn(agent, [action], auth)
        ):
            return dispatch(self.db, auth, evaluator)

    def pair(self, offset=0, **changes):
        db = self.db
        context = control_context(db, self.study, offset)
        guard = db.put(b"guard")
        rubric = db.save(
            dict(
                schema="neutral-truth/1",
                guard=guard,
                answers=["valid"],
                criteria="fixture",
            )
        )
        configs = [
            configuration(
                db, self.subject, "neutral", n, readonly=n == 15, hidden=[guard, rubric]
            )
            for n in (15, 30)
        ]
        pair = db.save(
            dict(
                schema="neutral-pair/1",
                source=self.subject,
                rubric=rubric,
                configs=list(map(fingerprint, configs)),
                **context,
            )
        )
        db.pin("seal", fingerprint([self.study, "control", offset]), pair)
        reg = register(
            db,
            configs,
            study=pair,
            operator="fixture",
            reviewer="reviewer",
            neutral=True,
        )
        gates = self.gates(reg)
        method = db.save(
            dict(
                schema="neutral-method/1",
                registration=reg,
                files={"fixture": self.protocol},
            )
        )
        db.pin("seal", fingerprint([reg, "method"]), method)
        results = []
        first = None
        for i, cfg in enumerate(configs):
            auth = prepare(db, reg, i, cfg, gates)
            if i == 1:
                with self.assertRaises(FileNotFoundError):
                    self.play(auth)
                verdict = db.save(
                    dict(
                        schema="neutral-reading/1",
                        result=results[0],
                        reviewer="reviewer",
                        passed=True,
                        evidence=db.put(b"answer check"),
                    )
                )
                db.pin("seal", fingerprint([first, "reading"]), verdict)
            else:
                first = auth
            result = self.play(
                auth,
                action=FINISH
                if i
                else json.dumps(dict(action="finish", answer=json.dumps(["valid"]))),
            )
            self.assertTrue(result["valid"])
            self.assertFalse(result["graded"])
            results.append(fingerprint(result))
        review = dict(
            schema="study-control/1",
            pair=pair,
            registration=reg,
            method=method,
            results=results,
            reviewer="reviewer",
            correct=[True, True],
            continuous=True,
            evidence=[db.put(b"read"), db.put(b"edit")],
            comparison=db.put(b"continuity"),
        )
        review.update(changes)
        db.pin("seal", fingerprint([pair, "review"]), db.save(review))
        return review

    def test_eligible(self):
        db = self.db
        a, b = self.positions()
        with self.assertRaises(FileNotFoundError):
            eligible(db, a)
        review = self.pair()
        self.assertEqual(eligible(db, a), self.rows[0])
        with self.assertRaises(FileNotFoundError):
            eligible(db, b)
        self.assertTrue(self.play(a, judge)["accepted"])
        self.assertEqual(eligible(db, b), self.rows[1])
        with self.assertRaisesRegex(ValueError, "unscheduled"):
            control_context(db, self.study, 1)
        db.replica.pin("correction", review["comparison"], self.subject)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            eligible(db, b)

    def test_differential_prefix(self):
        from campaigns.study import scope

        old = plan("2" * 64, validation=False)
        self.assertNotEqual(fingerprint(old), self.study)
        self.assertEqual(scope(self.db, self.db.save(old)), self.rows)
        a, b = self.positions()
        self.pair()
        self.assertTrue(self.play(a, judge)["accepted"])
        direct = eligible.__wrapped__(self.db, b)
        self.assertEqual(eligible(self.db, b), direct)
        self.assertIsNone(self.db.window())
        self.assertIsNone(self.db.replica.window())
        key = next(iter(self.db.snapshot(self.subject).values()))
        path = self.db.replica.path(key)
        path.write_bytes(b"corrupt")
        for call in (eligible, eligible.__wrapped__):
            with self.assertRaisesRegex(ValueError, "content mismatch"):
                call(self.db, b)

    def test_old_opening_is_replay_only(self):
        self.study = self.db.save(plan("2" * 64, validation=False))
        with self.assertRaisesRegex(ValueError, "prior control series"):
            self.pair()

    def test_read_only(self):
        import os

        if os.name != "nt":
            self.skipTest("Windows lease")
        db = self.db
        expected = db.snapshot(self.subject)
        with validation(db):
            db.window().limit = 8
            db.snapshot(self.subject).clear()
            self.assertLessEqual(db.window().buffered, 8)
            with validation(db):
                self.assertEqual(db.snapshot(self.subject), expected)
                with self.assertRaisesRegex(ValueError, "write during verification"):
                    db.put(b"unexpected")
                with self.assertRaisesRegex(ValueError, "dispatch within validation"):
                    dispatch(db, self.subject)
        self.assertIsNone(db.window())
        self.assertIsNone(db.replica.window())

    def test_parallel_scopes(self):
        import os
        from concurrent.futures import ThreadPoolExecutor
        from threading import Barrier

        if os.name != "nt":
            self.skipTest("Windows lease")
        db = self.db
        barrier = Barrier(2, timeout=10)

        def independent():
            barrier.wait()
            with validation(db):
                self.fail("overlap")

        with ThreadPoolExecutor(1) as pool, validation(db):
            before = db.window()
            job = pool.submit(independent)
            barrier.wait()
            with self.assertRaisesRegex(ValueError, "concurrent verification"):
                job.result(timeout=10)
            self.assertIs(db.window(), before)

    def test_withdrawal_during_scope(self):
        import os
        from trials.release import active

        if os.name != "nt":
            self.skipTest("Windows lease")
        db = self.db
        for store in (db, db.replica, db, db.replica):
            key = db.put(
                (
                    str(store.root) + str((store.root / "refs" / "correction").exists())
                ).encode()
            )
            with self.assertRaisesRegex(ValueError, "archive changed"):
                with validation(db):
                    active(db, key)
                    # A foreign writer need not use our hard-link installer.
                    directory = store.root / "refs" / "correction"
                    directory.mkdir(parents=True, exist_ok=True)
                    with (directory / key).open("xb") as stream:
                        stream.write(self.subject.encode("ascii"))
                    active(db, key)
            self.assertIsNone(store.window())
            with self.assertRaisesRegex(ValueError, "withdrawn"):
                with validation(db):
                    active(db, key)

    def test_late_blocked_enrollment(self):
        import os
        from campaigns.study import _History

        if os.name != "nt":
            self.skipTest("Windows lease")
        db = self.db
        history = _History(db, self.study)
        row = next(slot for slot in self.rows if slot["after"])
        with patch("campaigns.study.disposition", return_value=None):
            with self.assertRaisesRegex(ValueError, "archive changed"):
                with validation(db):
                    history.position(row)
                    Archive(db.replica.root).pin(
                        "plan", fingerprint([self.study, row["id"]]), self.subject
                    )
            with self.assertRaisesRegex(ValueError, "ineligible enrollment"):
                with validation(db):
                    history.position(row)

    def test_correctness(self):
        a, _ = self.positions()
        self.pair(correct=[True, False])
        with self.assertRaisesRegex(ValueError, "failed control review"):
            eligible(self.db, a)

    def test_drift(self):
        a, _ = self.positions()
        self.pair(continuous=False)
        with self.assertRaisesRegex(ValueError, "failed control review"):
            eligible(self.db, a)

    def test_incident_requires_fresh_control(self):
        a, b = self.positions()
        db = self.db
        self.pair()
        with patch.object(
            Codex, "open", side_effect=ProviderError("observable service drift")
        ):
            incident = dispatch(db, a, judge)
        self.assertFalse(incident["valid"])
        with self.assertRaises(FileNotFoundError):
            eligible(db, b)
        review = db.save(
            {
                "schema": "study-incident/1",
                "result": fingerprint(incident),
                "continue": True,
                "evidence": self.protocol,
            }
        )
        db.pin("seal", fingerprint([a, "incident"]), review)
        with self.assertRaises(FileNotFoundError):
            eligible(db, b)
        pair = self.pair(1)
        realized = db.load(pair["pair"], "neutral-pair/1")
        self.assertEqual(realized["incident"], review)
        self.assertEqual(realized["prior"], fingerprint(incident))
        self.assertEqual(eligible(db, b), self.rows[1])

    def test_boundary_and_final_pair(self):
        seen = []
        with (
            patch("campaigns.study._History.position"),
            patch("campaigns.study._advance"),
            patch("campaigns.study._History.control", side_effect=seen.append),
        ):
            reconcile(self.db, self.study, "A", monitor=True)
            self.assertEqual(seen, [0])
            seen.clear()
            reconcile(self.db, self.study, "C")
            self.assertEqual(seen, list(range(0, 513, 16)))
