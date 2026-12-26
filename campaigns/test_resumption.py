"""Offline execution-study transition with a real journal and two stored copies."""

import json
from pathlib import Path
from unittest import TestCase
from unittest.mock import patch

from campaigns import resumption, test_study
from campaigns.archive import fingerprint, identity
from campaigns.study import (
    _History,
    control_context,
    eligible,
    nominate,
    receipt,
    release,
)
from execution.provider import ProviderError
from execution.subscription import Codex
from trials import configuration, dispatch, prepare, register
from trials.release import conditions, released
from trials.test_trials import FINISH, judge, scripted_access


class Transition(TestCase):
    def setUp(self):
        case = self.case = test_study.Schedule()
        self.addCleanup(case.doCleanups)
        case.setUp()
        self.db, self.study = case.db, case.study
        db = self.db
        self.offset = 255
        self.slot = case.rows[self.offset]["id"]
        self.proof = case.protocol
        self.reviewers = dict(technical="reviewer", scientific="science")
        self.boundary = db.put(b"earlier bridge")
        self.incident = db.put(b"incident")
        self.before = conditions()
        del self.before["recovery"]
        for name in resumption.ADDITIONS:
            key = db.put((Path(__file__).parents[1] / name).read_bytes())
            self.assertEqual(self.before["instruments"].pop(name), key)

        # The check under test starts at a replayed B boundary. The complete
        # chain before it has its own integration suite.
        def prefix(store, study, *args, **kwargs):
            self.assertIs(store, db)
            self.assertEqual(study, self.study)
            self.assertEqual(args[-1], self.offset)
            h = _History(db, study)
            h.boundary = self.boundary
            h.incident = self.incident
            h.prior = self.proof
            h.profile = fingerprint(["c" * 64, self.before, None])
            h.opening = 112
            return h

        self.prefix = prefix
        self.enterContext(patch("campaigns.study._prefix", prefix))
        guard = db.put(b"guard")
        rubric = db.save(
            dict(schema="neutral-truth/1", guard=guard, answers=["ok"], criteria="read")
        )
        self.configs = [
            configuration(
                db, case.subject, "control", n, readonly=n == 15, hidden=[guard, rubric]
            )
            for n in (15, 30)
        ]
        self.basis = dict(
            schema="neutral-pair/1",
            source=case.subject,
            rubric=rubric,
            configs=list(map(fingerprint, self.configs)),
        )
        case.wave("B", case.wave("A"))
        with patch("trials.release.conditions", return_value=self.before):
            original = nominate(db, self.study, [self.slot], "fixture", "reviewer")
            self.old = release(db, original, case.gates(original))["authorities"][0]
            self.original = self.create_pair(None)
            self.interrupt(self.original[-1][0])

    def create_pair(self, execution, *, qualification=False):
        db = self.db
        if qualification:
            context = dict(qualification_for=execution)
            key = fingerprint([execution, "qualification"])
        else:
            context = control_context(db, self.study, self.offset)
            parts = [self.study, "control", self.offset]
            if "replaces" in context:
                parts.append(context["replaces"])
            key = fingerprint(parts)
        pair = db.save(dict(self.basis, **context))
        db.pin("seal", key, pair)
        reg = register(
            db,
            self.configs,
            study=pair,
            operator="fixture",
            reviewer="reviewer",
            neutral=True,
            execution=execution,
        )
        method = db.save(
            dict(
                schema="neutral-method/1",
                registration=reg,
                files={"method": self.proof},
            )
        )
        db.pin("seal", fingerprint([reg, "method"]), method)
        gates = self.case.gates(reg)
        acts = [prepare(db, reg, i, cfg, gates) for i, cfg in enumerate(self.configs)]
        return pair, reg, method, acts

    def interrupt(self, auth):
        def broken(agent, *args):
            scripted_access(agent)
            agent.meta.update(
                thread=auth, start_order=[dict(frames=[], reply=identity(b"turn"))]
            )
            agent.mark("request_sent", capacity=1)
            agent.mark("request_accepted", thread=auth, turn="turn")
            raise ProviderError("provider interruption")

        with patch.object(Codex, "next", broken):
            result = dispatch(self.db, auth)
        self.assertFalse(result["valid"])

    def propose(self, **changes):
        links = {
            k: self.proof
            for k in (
                "mandate",
                "authorization",
                "preregistration",
                "control_decision",
                "release_decision",
                "qualification_plan",
            )
        }
        with patch("campaigns.resumption.client_id", return_value="d" * 64):
            item = resumption.proposal(
                self.db, self.study, self.offset, "fixture", self.reviewers, links
            )
        return self.db.save(item | changes)

    def approve(self, key, **changes):
        db = self.db
        evidence = {
            role: db.save(
                dict(
                    schema="execution-review/1",
                    execution=key,
                    role=role,
                    reviewer=reviewer,
                    operator="fixture",
                    approved=True,
                    dispatch_authorized=False,
                    blockers=[],
                    evidence=self.proof,
                )
            )
            for role, reviewer in self.reviewers.items()
        }
        approval = db.save(
            dict(
                schema="recovery-approval/1",
                execution=key,
                reviewers=self.reviewers,
                decisions=evidence,
                qualified=True,
                dispatch_authorized=False,
                retry_authorized=False,
            )
            | changes
        )
        db.pin("seal", fingerprint([self.original[0], "recovery"]), approval)
        return approval

    def play(self, spec, execution=None, passed=True):
        db = self.db
        pair, reg, method, acts = spec
        results = []
        for i, auth in enumerate(acts):
            if i:
                with self.assertRaises(FileNotFoundError):
                    self.case.play(auth)
                verdict = db.save(
                    dict(
                        schema="neutral-reading/1",
                        result=results[0],
                        reviewer="reviewer",
                        passed=True,
                        evidence=self.proof,
                    )
                )
                db.pin("seal", fingerprint([acts[0], "reading"]), verdict)
            action = FINISH if i else json.dumps(dict(action="finish", answer='["ok"]'))
            results.append(fingerprint(self.case.play(auth, action=action)))
        review = dict(
            schema="study-control/1",
            pair=pair,
            registration=reg,
            method=method,
            results=results,
            reviewer="reviewer",
            correct=[True, passed],
            continuous=True,
            evidence=[self.proof, self.proof],
            comparison=self.proof,
        )
        if execution:
            review.update(
                schema="client-qualification/1",
                execution=execution,
                dispatch_authorized=False,
            )
        db.pin("seal", fingerprint([pair, "review"]), db.save(review))

    def test_preserves_schedule_and_requires_both_pairs(self):
        db = self.db
        key = self.propose()
        approval = self.approve(key)
        with patch("trials.release.client_id", return_value="d" * 64):
            with self.assertRaises(FileNotFoundError):
                control_context(db, self.study, self.offset)
            qualification = self.create_pair(key, qualification=True)
            self.play(qualification, key)
            context = control_context(db, self.study, self.offset)
            self.assertEqual(
                (context["execution"], context["replaces"]), (key, approval)
            )
            self.assertEqual(context["incident"], self.incident)
            control = self.create_pair(key)
            self.assertEqual(
                len(set(self.original[-1] + qualification[-1] + control[-1])), 6
            )
            self.play(control)
            reg = nominate(
                db, self.study, [self.slot], "fixture", "science", execution=key
            )
            gates = self.case.gates(reg)
            for name, ref in gates.items():
                gate = db.load(ref, "trial-gate/1")
                gates[name] = db.save(dict(gate, owner="science"))
            new = release(db, reg, gates)["authorities"][0]
            self.assertNotEqual(new, self.old)
            self.assertEqual(eligible(db, new)["id"], self.slot)
            self.assertEqual(
                db.lookup("plan", fingerprint([self.study, self.slot])), self.old
            )
            with self.assertRaises(ValueError):
                released(db, self.old, historical=True)
            self.assertTrue(self.case.play(new, judge)["valid"])
            self.assertEqual(receipt(db, self.study, self.slot)[0], new)
            with self.assertRaises(ValueError):
                self.case.play(new, judge)
            db.replica.pin("start", self.old, self.proof)
            with self.assertRaisesRegex(ValueError, "conflicting"):
                eligible(db, new)

    def test_forbid_mismatched_prior_and_qualification(self):
        key = self.propose(order="d" * 64)
        self.approve(key)
        with self.assertRaisesRegex(ValueError, "execution drift"):
            control_context(self.db, self.study, self.offset)

    def test_failed_qualification_is_terminal(self):
        key = self.propose()
        self.approve(key)
        with patch("trials.release.client_id", return_value="d" * 64):
            self.play(self.create_pair(key, qualification=True), key, False)
            with self.assertRaisesRegex(ValueError, "unqualified client"):
                control_context(self.db, self.study, self.offset)

    def test_negative_transition_is_binding(self):
        self.approve(self.propose(), qualified=False)
        with self.assertRaisesRegex(ValueError, "unapproved transition"):
            control_context(self.db, self.study, self.offset)

    def test_conflicting_seal(self):
        self.db.replica.pin(
            "seal", fingerprint([self.original[0], "failure"]), self.proof
        )
        with self.assertRaisesRegex(ValueError, "conflicting"):
            self.propose()

    def test_retirement_after_partial_claim_fails(self):
        self.db.replica.pin("receipt", fingerprint([self.old, "step", 1]), self.proof)
        with self.assertRaisesRegex(ValueError, "conflicting"):
            self.propose()

    def test_signer_separation(self):
        self.reviewers["technical"] = " FIXTURE "
        with self.assertRaisesRegex(ValueError, "independent transition"):
            self.propose()
