import tempfile
import unittest
from pathlib import Path
from campaigns.archive import Archive, fingerprint
from edition2 import study, qualification as q, design, controller, assurance


class Trials(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.db = Archive(self.root / "data")

    def test_study_flow(self):
        db = self.db
        baseline = db.save(
            dict(schema="snapshot/1", files={"guide.md": db.put(b"hello")})
        )
        assignment = dict(
            source=baseline,
            prompt="identify",
            task="locate",
            guidance="read",
            oracle="truth",
            alternatives=["guide.md"],
            counterexamples=["wrong"],
            reviewer="r",
            exposed=False,
            concealed=[db.put(b"secret")],
        )
        plan = design.freeze(
            db, [assignment], "owner", "r", ["author"], 42, "synthetic"
        )
        self.assertEqual(db.lookup("plan", plan), plan)
        with self.assertRaises(ValueError):
            design.freeze(db, [assignment], "owner", "r", ["r"], 42, "synthetic")
        editor = controller.Editor(
            db, baseline, {}, dict(files=2, path=32, blob=256, total=512), True
        )

        def grade(db, candidate):
            facts = dict(readonly=True, source=baseline, alternatives=["guide.md"])
            proof = dict(
                evidence=[db.put(b"observation")],
                candidate=fingerprint(candidate),
                oracle=fingerprint(facts),
                compatibility=True,
                assurance=True,
                sensitivity=True,
                adherence=False,
                certificate=False,
            )
            return study.verified_submission(db, candidate, facts, proof)

        run = controller.session(
            editor,
            "comprehension",
            [
                dict(role="developer", content="read"),
                dict(role="user", content="locate"),
            ],
            controller.Script(
                ['{"action":"list"}', '{"action":"finish","answer":"guide.md"}']
            ),
            grade,
        )
        self.assertTrue(run["accepted"])
        self.assertFalse(run["judgments"][0]["certificate"])
        self.assertNotIn(
            "secret", str(db.load(run["receipt"], "session/2")["transcript"])
        )
        rows = [
            dict(
                valid=True, slot=1, accepted=True, partial=True, elapsed=6, usage=None
            ),
            dict(
                valid=True, slot=2, accepted=False, partial=False, elapsed=8, usage=None
            ),
        ]
        report = study.rollup(rows)
        self.assertEqual(report["seconds_per_success"], 14)
        self.assertIsNone(report["tokens"]["output"]["per_success"])
        key = study.export(db, report, self.root)
        self.assertTrue((self.root / "v2" / key / "report.json").exists())
        with self.assertRaises(ValueError):
            study.export(db, dict(report, accepted=0), self.root)

    def test_workflows(self):
        self.assertEqual(len(q.operations()), 64)
        self.assertEqual(
            len(q.capability_matrix([("go", "1", "linux", "ffi")], ["good", "bad"])), 2
        )
        self.assertTrue(
            all(
                x["clean"] != x["mutant"] and x["unsupported"] is None
                for x in q.fault_samples().values()
            )
        )
        before = dict(state="a", parents=["p", "q"], checks={"x": "PASS"})
        changes = {}
        forecasts = {}
        observed = {}
        for k in q.MUTATIONS:
            changes[k] = dict(
                state=k,
                checks={"x": "FAIL"},
                bindings={"x": "new"},
                coverage=["x"],
                sequence=2,
                reasons={"x": k},
                retained_approvals=[],
            )
            forecasts[k] = dict(
                baseline=fingerprint(before),
                parents=before["parents"],
                sequence=1,
                mutation=k,
                reasons={"x": k},
            )
            observed[k] = {
                mode: dict(changes[k], meters={"wall_ns": 1}) for mode in q.MODES
            }
        self.assertTrue(
            all(
                not x["blocked"]
                for x in q.pillar_trials(before, changes, forecasts, observed).values()
            )
        )
        bad = observed["authority"]["resident"]
        bad["checks"] = {"x": "PASS"}
        self.assertTrue(
            q.pillar_trials(before, changes, forecasts, observed)["authority"][
                "blocked"
            ]
        )
        truth = q.finite_refunds()
        witness = next(iter(truth))
        wrong = {**truth, witness: [1, 0, 0]}
        result = q.trace_repair(
            truth,
            wrong,
            dict(
                first=1,
                witness=witness,
                affected=[witness],
                recorded=witness,
                after=truth,
            ),
        )
        self.assertTrue(all(result.values()))
        accepted = dict(
            work="x",
            obligations="a",
            oracle="b",
            truth_author="r",
            author="a",
            accepted=True,
            critical=False,
            correct=1,
        )
        delta = q.rule_benefit(
            [
                dict(
                    opportunity=1, control=accepted, treatment=dict(accepted, correct=0)
                )
            ],
            "correct",
            [1],
        )
        self.assertEqual(delta[0]["delta"], -1)

    def test_review_and_history(self):
        row = dict(
            end="b",
            start="a",
            identity="x",
            accepted=True,
            first_site="x",
            eligible_sites=["x"],
            retrieved=10,
            correction_ns=1,
            review_ns=5,
            elapsed_ns=6,
            private_context=[],
            forecast_ns=2,
            edit_ns=3,
        )
        self.assertTrue(
            design.handoff([row, dict(row, start="b", identity="y")])["delivered"]
        )
        with self.assertRaises(ValueError):
            design.handoff([row, row])
        clock = dict(review=2, correction=3, recheck=1)
        review = dict(
            reviewer="r",
            author="a",
            blind=True,
            recheck=True,
            findings=["extra"],
            interventions=1,
            accepted=True,
            human_minutes=clock,
            agent_minutes=clock,
            compute_minutes=clock,
        )
        observed = design.review_burden({"b": ["miss"]}, {"b": review})
        self.assertEqual((observed["missed"], observed["erroneous"]), (1, 1))
        plan = {
            "history": [
                dict(start="a", task=k, journal="db") for k in ("edit", "recover")
            ]
        }
        result = assurance.histories(
            plan,
            {
                "history": [
                    dict(
                        start="a",
                        end="b",
                        accepted=True,
                        consumers={"old": True},
                        task="edit",
                        journal="db",
                        minutes=3,
                        recovery=0,
                    )
                ]
            },
            ["old"],
        )
        self.assertFalse(result["history"]["intact"])
