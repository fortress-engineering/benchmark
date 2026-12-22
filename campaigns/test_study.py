"""Offline release and order controls for complete waves."""

from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from campaigns.archive import Archive, fingerprint
from campaigns.replica import Replicated
from campaigns.population import ARMS, plan
from campaigns.study import (
    scope,
    freeze,
    realize,
    release,
    eligible,
    nominate,
    source_key,
    task_key,
)
from trials import GATES
from trials.test_trials import snapshot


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
        self.judge = db.put(b"judge")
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

    def test_eligible(self):
        self.wave("A")
        slots = [r["id"] for r in self.rows[:2]]
        db = self.db
        reg = nominate(db, self.study, slots, "fixture", "reviewer")
        record = db.load(reg, "trial-registration/1")
        for key in [reg, *record["truths"]]:
            db.pin("seal", key, key)
        gates = {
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
        }
        a, b = release(db, reg, gates)["authorities"]
        self.assertEqual(eligible(db, a), self.rows[0])
        with self.assertRaises(FileNotFoundError):
            eligible(db, b)
        db.replica.pin("correction", self.judge, self.subject)
        with self.assertRaisesRegex(ValueError, "withdrawn"):
            eligible(db, a)
