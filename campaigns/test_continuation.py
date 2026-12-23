"""No live calls. Exercise the successor admission and its explicit lineage."""

from unittest import TestCase
from unittest.mock import patch
from campaigns import test_study
from campaigns.archive import fingerprint
from campaigns.continuation import allocation, resume
from campaigns.population import plan
from campaigns.study import _History, scope, nominate, control_context
from trials.release import conditions


class Continuation(TestCase):
    def setUp(self):
        s = self.s = test_study.Schedule()
        self.addCleanup(s.doCleanups)
        s.setUp()
        self.db = db = s.db
        self.parent = s.study
        self.link = dict(parent=s.study, offset=16, hold=db.put(b"hold"))
        self.child = db.save(plan("2" * 64, continuation=self.link))
        self.rows = scope(db, self.child)
        self.before = s.wave("A")
        s.study = self.child
        self.after = s.wave("A")

    def test_order_and_exclusion(self):
        self.assertEqual(scope(self.db, self.parent), self.rows)
        self.assertNotEqual(self.child, self.parent)
        for change in (
            dict(offset=0),
            dict(offset=17),
            dict(offset=True),
            dict(offset=64),
            dict(parent=self.child),
            dict(hold="none"),
            dict(extra=True),
        ):
            with self.subTest(change=change), self.assertRaises(ValueError):
                plan("2" * 64, continuation=self.link | change)
        with self.assertRaisesRegex(ValueError, "historical position"):
            nominate(self.db, self.child, [self.rows[15]["id"]], "fixture", "reviewer")
        with self.assertRaisesRegex(ValueError, "continuation schedule"):
            control_context(self.db, self.child, 0)
        with self.assertRaises(FileNotFoundError):
            control_context(self.db, self.child, 16)

    def fixture(self, **changes):
        db = self.db
        pair = db.save(
            dict(
                schema="neutral-pair/1",
                source=self.s.subject,
                rubric="r",
                configs=["q", "e"],
            )
        )
        method = db.save(dict(schema="neutral-method/1", files={"m": "test"}))
        cfg = conditions()
        reg = dict(
            operator="fixture",
            reviewer="reviewer",
            client="c" * 64,
            tariff=None,
            conditions=dict(cfg, capacity_confirmation="direct-recheck/1"),
        )
        bridge = db.save(
            dict(
                dict(
                    schema="study-continuation/1",
                    study=self.child,
                    parent=self.parent,
                    hold=self.link["hold"],
                    reviewer="reviewer",
                    wave=self.after,
                    previous_wave=self.before,
                    qualified=True,
                    dispatch_authorized=False,
                    evidence=self.s.protocol,
                    qualification=self.s.protocol,
                    method=method,
                    conditions=cfg,
                ),
                **changes,
            )
        )
        db.pin("seal", fingerprint([self.parent, "continuation"]), bridge)

        # Control interruption and qualification receipts have separate full
        # replay tests. Isolate the cross-study join and negative cases here.
        def prefix(db, study, offset):
            self.assertEqual((study, offset), (self.parent, 16))
            h = _History(db, study)
            h.threads.add("earlier")
            h.pair = lambda _: (pair, "registration", method, reg)
            return h

        self.enterContext(patch("campaigns.study._before_pair", side_effect=prefix))
        self.enterContext(
            patch("campaigns.continuation.interrupted", return_value=self.link["hold"])
        )
        self.enterContext(patch("campaigns.continuation.qualification"))
        self.enterContext(patch("campaigns.continuation.judge_binding"))
        return bridge

    def joined(self):
        return resume(self.db, self.child, self.rows, 16, self.link)

    def test_bridge(self):
        bridge = self.fixture()
        h = self.joined()
        self.assertEqual(h.boundary, bridge)
        self.assertEqual(h.threads, {"earlier"})
        self.assertEqual(h.holds, [self.link["hold"]])
        self.assertEqual(h.study, self.child)
        self.assertEqual(h.context(16)["continuation"], bridge)
        with self.assertRaises(FileNotFoundError):
            h.control(16)
        self.db.replica.pin(
            "plan", fingerprint([self.child, self.rows[0]["id"]]), self.s.subject
        )
        with self.assertRaisesRegex(ValueError, "conflicting"):
            self.joined()

    def test_frozen_configuration(self):
        self.fixture(conditions=dict(conditions(), reasoning="medium"))
        with self.assertRaisesRegex(ValueError, "condition change"):
            self.joined()

    def test_wrong_wave(self):
        self.fixture(previous_wave=self.after)
        with self.assertRaisesRegex(ValueError, "unreviewed"):
            self.joined()

    def test_prior_claim(self):
        self.fixture()
        db = self.db
        slot = self.rows[16]["id"]
        db.pin("plan", fingerprint([self.parent, slot]), self.s.subject)
        db.replica.pin("start", self.s.subject, self.s.subject)
        with self.assertRaisesRegex(ValueError, "conflicting"):
            self.joined()

    def test_fresh_binding(self):
        self.fixture()
        h = self.joined()
        db = self.db
        pointer, context = allocation(h, 16)
        pair = db.put(b"pair")
        db.pin("seal", pointer, pair)
        db.pin("seal", fingerprint([pair, "hold"]), self.s.protocol)
        hold = db.put(b"later hold")
        with (
            patch.object(h, "check_pair", return_value=()) as seen,
            patch("campaigns.continuation.interrupted", return_value=hold),
        ):
            pointer2, context2 = allocation(h, 16)
        seen.assert_called_once_with(pair, context)
        self.assertEqual(h.holds, [self.link["hold"], hold])
        self.assertEqual(pointer2, fingerprint([self.child, "control", 16, hold]))
        self.assertEqual(context2, dict(context, replaces=hold))
        self.assertNotEqual(pointer2, pointer)

    def test_qualification(self):
        from campaigns.continuation import qualification
        from trials import register, prepare, configuration
        import json

        db = self.db
        guard = db.put(b"guard")
        truth = db.save(
            dict(
                schema="neutral-truth/1",
                guard=guard,
                answers=["valid"],
                criteria="check",
            )
        )
        configs = [
            configuration(
                db,
                self.s.subject,
                "calibration",
                n,
                readonly=n == 15,
                hidden=[guard, truth],
            )
            for n in (15, 30)
        ]
        pair = db.save(
            dict(
                schema="neutral-pair/1",
                source=self.s.subject,
                configs=list(map(fingerprint, configs)),
                rubric=truth,
            )
        )
        registration = register(
            db,
            configs,
            study=pair,
            operator="fixture",
            reviewer="reviewer",
            neutral=True,
        )
        method = db.save(
            dict(
                schema="neutral-method/1",
                registration=registration,
                files={"method": guard},
            )
        )
        db.pin("seal", fingerprint([registration, "method"]), method)
        gates = self.s.gates(registration)
        entries = []
        for i, label in enumerate(("reading", "editing")):
            authority = prepare(db, registration, i, configs[i], gates)
            result = self.s.play(
                authority,
                action=json.dumps(dict(action="finish", answer=json.dumps(["valid"]))),
            )
            key = fingerprint(result)
            verdict = db.save(
                dict(
                    schema="neutral-" + label + "/1",
                    result=key,
                    reviewer="reviewer",
                    evidence=guard,
                    passed=True,
                )
            )
            if not i:
                db.pin("seal", fingerprint([authority, "reading"]), verdict)
            entries.append(
                dict(
                    result=key,
                    authority=authority,
                    passed=True,
                    verdict=verdict,
                    receipt=result["receipt"],
                )
            )
        report = dict(
            schema="private-neutral-qualification/1",
            method=method,
            registration=registration,
            scored=False,
            comparison_authorized=False,
            entries=entries,
        )
        decision = dict(
            conditions=conditions(),
            method=method,
            reviewer="reviewer",
            qualification=db.save(report),
        )
        reg = db.load(registration, "trial-registration/1")
        history = _History(db, self.child)
        qualification(history, decision, reg)
        self.assertEqual(len(history.threads), 2)
        with self.assertRaises(ValueError):
            qualification(history, decision, reg)
        for change in [
            dict(reviewer="FIXTURE"),
            dict(qualification=db.save(dict(report, entries=entries[::-1]))),
            dict(qualification=db.save(dict(report, scored=True))),
        ]:
            with self.assertRaises(ValueError):
                qualification(_History(db, self.child), decision | change, reg)

    def test_judge_binding(self):
        from campaigns.continuation import judge_binding
        from campaigns.judge import implementation, ROOT

        db = self.db
        cfg = conditions()
        item = implementation()
        for p in item["sources"]:
            db.put((ROOT / p).read_bytes())
        wave = dict(judge=db.save(item))
        judge_binding(db, wave, wave, cfg, cfg)
        tamper = db.put(b"tamper")
        source = item["sources"] | {"campaigns/native.py": tamper}
        cfg2 = cfg | dict(instruments=cfg["instruments"] | source)
        alternate = dict(judge=db.save(dict(item, sources=source)))
        with self.assertRaisesRegex(ValueError, "changed evaluator"):
            judge_binding(db, wave, alternate, cfg, cfg2)
        with self.assertRaisesRegex(ValueError, "judge binding"):
            judge_binding(db, wave, alternate, cfg, cfg)
