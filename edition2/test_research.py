import itertools
import json
import math
import tempfile
import unittest
from collections import Counter
from pathlib import Path
from statistics import mean

from campaigns.archive import Archive, fingerprint
from edition2 import (
    registry as reg,
    agreement as ag,
    controller as ctl,
    assurance as qa,
)
from edition2 import projects, inference as st, design, inventory, native, operations


class Research(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.db = Archive(self.root / "archive")

    def test_catalog(self):
        items = reg.registry()["items"]
        prior = json.loads((reg.ROOT / "draft5.json").read_text())
        self.assertEqual(set(prior["rules"]), set(qa.RULES))
        self.assertEqual(
            set(items),
            set(qa.RULES)
            | {
                f"{k}{i:02}"
                for k, n in [("A", 10), ("E", 10), ("F", 15), ("R", 6), ("X", 4)]
                for i in range(1, n + 1)
            },
        )
        altered = json.loads(json.dumps(prior))
        altered["rules"]["STD-ID-001"]["digest"] = "changed"
        self.assertEqual(
            reg.amendments(prior, altered)["changes"]["STD-ID-001"], "requalify"
        )
        for key, spec in items.items():
            denominators = {v["denominator"]: 4 for v in spec["measures"]}
            data = {**{v["numerator"]: 2 for v in spec["measures"]}, **denominators}
            if key == "E04":
                data["input"] = 6
            handles = {k: self.db.save({k: x}) for k, x in data.items()}
            result = reg.calculate(key, data, handles, denominators, self.db.read)
            for item in spec["measures"]:
                self.assertEqual(
                    result["values"][item["unit"]], data[item["numerator"]] / 4
                )
            changed = dict(data)
            changed[next(iter(data))] = 42
            with self.assertRaises(ValueError):
                reg.calculate(key, changed, handles, denominators, self.db.read)
        self.assertIsNone(ag.ratio(3, 0))

    def test_entropy_exact(self):
        for n in range(2, 7):
            for x in itertools.product("abc", repeat=n):
                d = ag.distribution(x, "abc")
                pairs = list(itertools.combinations(x, 2))
                p = mean(a == b for a, b in pairs)
                self.assertAlmostEqual(p, d["agreement"])
                self.assertAlmostEqual(1 - p, d["aligned_bits"])
                expected = (
                    math.log2(n)
                    - sum(v * math.log2(v) for v in Counter(x).values()) / n
                )
                self.assertAlmostEqual(expected, d["bits"])
        self.assertIsNone(ag.distribution([])["agreement"])
        self.assertAlmostEqual(
            ag.distribution("abcde", "abcdefgh")["ceiling"], 0.774, places=3
        )
        rows = [
            dict(id=i, cell="a", label="A", adherent=True, accepted=i < 2)
            for i in range(5)
        ]
        observed = ag.convergence(rows, ["A", "B"], "discretionary")
        self.assertEqual(observed["joint"], [0.1, 0.1])
        self.assertEqual(observed["cohorts"]["accepted"]["agreement"], 1)
        rows[1]["label"] = None
        self.assertEqual(ag.convergence(rows, None, "prescribed")["joint"], [0, 0.1])
        rows[-1]["cell"] = "b"
        with self.assertRaises(ValueError):
            ag.convergence(rows, None, "prescribed")

    def test_review(self):
        panel = {"k": dict(kind="framework", source="s", choices=["x", "y"])}
        entry = dict(
            cause="alias",
            source="s",
            kind="framework",
            evidence="e",
            label="x",
            adherent=True,
            graph=[],
        )
        sheets = [
            dict(
                reviewer=r, items={"k": dict(entry, label=r)}, panel=fingerprint(panel)
            )
            for r in "xy"
        ]
        result = ag.adjudicate(panel, sheets, {}, ["a"], "xyz")
        self.assertIsNone(result["records"]["k"]["decision"])
        decision = dict(entry, reviewer="z", reason="independent trace")
        self.assertTrue(
            ag.adjudicate(panel, sheets, {"k": decision}, ["a"], "xyz")["records"]["k"][
                "disagreement"
            ]
        )
        for invalid in ([sheets[0]] * 2, [sheets[0], dict(sheets[1], items={})]):
            with self.assertRaises(ValueError):
                ag.adjudicate(panel, invalid, {}, ["a"], "xyz")
        a = dict(
            witness="trace",
            roles={"a": "owner", "b": "sink"},
            trace=[
                ("a", "write", "b", "T1", "commit"),
                ("a", "emit", "b", "T2", "send"),
            ],
        )
        g = ag.graph(a, dict(a, trace=a["trace"][::-1]))
        self.assertEqual(g["similarity"], 1)
        self.assertEqual(g["ordered"], 0.5)
        self.assertLess(ag.graph(a, dict(a, trace=a["trace"] * 2))["similarity"], 1)
        self.assertIsNone(ag.graph(a, dict(a, roles={}))["similarity"])

    def test_statistics(self):
        self.assertAlmostEqual(st.wilson(5, 5)[0], 0.5655, places=4)
        self.assertAlmostEqual(st.wilson(0, 5)[1], 0.4345, places=4)
        work = [(p, t, r) for p in range(10) for t in (1, 2) for r in range(t)]
        rows = [
            dict(x, value=x["task"] * x["arm"]) for x in st.blocks(work, [0, 1], 19)
        ]
        findings = st.paired(rows, [0, 1], (0, 2), 1, 300)
        self.assertEqual(findings["estimate"], 1.5)
        self.assertTrue(findings["interval"][0] <= 1.5 <= findings["interval"][1])
        rows[0]["value"] = None
        self.assertIsNone(st.paired(rows, [0, 1], (0, 2), 1, 300)["estimate"])
        with self.assertRaises(ValueError):
            st.paired(rows[1:], [0, 1], (0, 2), 1)
        self.assertEqual(st.curve(180, [7] * 40, [1] * 40)["positive"], 31)
        self.assertIsNone(st.curve(1, [1], [2])["positive"])
        self.assertEqual(
            st.frontier({"a": [2, 1], "b": [1, 1], "c": [2, 2]}, [1, -1])["frontier"],
            ["a"],
        )
        self.assertEqual(st.crossings({1: [-2, -1], 3: [1, 2]}), [(1, 3)])
        self.assertEqual(st.contrast([-2, 2], 1, 1), "unresolved")
        self.assertEqual(
            st.trend([dict(id=1, series=1), dict(id=2, series=2)], 1)[0]["judgment"],
            "ineligible",
        )
        self.assertEqual(
            design.factorial({"00": 0, "01": 1, "10": 2, "11": 4})["interaction"], 1
        )

    def test_decisions(self):
        spec = dict(
            rule="a",
            population="b",
            problem="c",
            alternative="d",
            mechanism="m",
            primary="p",
            unit="seconds",
            stop=8,
            holdout="x",
            owner="r",
            gain=2,
            equivalence=1,
            loss_limits={"failure": 0.1},
            analysis="paired",
            versions="1",
        )
        proof = dict(
            registration=st.register(spec),
            holdout="x",
            loss_bounds={"failure": 0},
            interval=[3, 4],
            effect=3.5,
            missing=0,
            affected="a",
            scale=1,
            losers=[],
            contradictions=[],
            explanations=[],
            critical=False,
            coverage=True,
            independent=True,
            evidence="e",
            burden_interval=[1, 3],
        )
        for state, delta in [
            ("adopt", {}),
            ("reject", dict(interval=[-4, -3], effect=-3.5)),
            ("block", dict(critical=True)),
            ("defer", dict(missing=1)),
            ("defer", dict(evidence=None)),
            ("revise", dict(loss_bounds={"failure": 1})),
            ("convention", dict(interval=[-0.5, 0.5], effect=0)),
        ]:
            self.assertEqual(
                st.decide(spec, dict(proof, **delta))["disposition"], state
            )

    def test_scale_and_action_gate(self):
        db = self.db
        wide = {f"unit/{i}.txt": db.put(b"line") for i in range(1100)}
        path = "deep/" * 42 + "main.txt"
        wide[path] = db.put(b"a" * 300000)
        wide["contract.json"] = db.put(b"{}")
        baseline = db.save(dict(schema="snapshot/1", files=wide))
        manifest = {
            k: ("contract" if k.endswith(".json") else "data", "generated", v)
            for k, v in wide.items()
        }
        caps = dict(files=1300, path=500, blob=500000, total=900000, output=200000)
        reserve = dict(files=10, path=10, blob=100, total=1000)
        ctl.preflight(db, baseline, manifest, caps, reserve, [])
        with self.assertRaises(ValueError):
            ctl.preflight(db, baseline, manifest, caps, reserve, [wide[path]])
        editor = ctl.Editor(db, baseline, {}, caps)
        editor.edit("write", path, dict(text="b" * 310000))
        self.assertEqual(len(editor.text(path)), 310000)
        with self.assertRaises(ValueError):
            editor.edit("write", "../a", dict(text="x"))
        for raw, kind in [
            ("", "empty"),
            ("[]", "shape"),
            ('{"action":"read"}', "fields"),
            ("{} comments", "trailing"),
            ('{"x":1,"x":2}', "duplicate"),
            ('{"action":"list","offset":true}', "offset"),
            ("{", "invalid_json"),
        ]:
            self.assertEqual(ctl.decode(raw, {})[0], kind)

    def test_closed_session(self):
        baseline = self.db.save(
            dict(schema="snapshot/1", files={"file": self.db.put(b"x")})
        )
        caps = dict(files=5, path=100, blob=100000, total=200000, output=100000)

        def execute(actions):
            editor = ctl.Editor(self.db, baseline, {}, caps)

            def grader(db, entry):
                return dict(
                    candidate=fingerprint(entry),
                    accepted=db.read(entry["answer"]) == b"yes",
                    evidence=db.save(entry),
                )

            result = ctl.session(
                editor,
                "modification",
                [
                    dict(role="developer", content="instructions"),
                    dict(role="user", content="task"),
                ],
                ctl.Script(actions),
                grader,
            )
            return result, self.db.load(result["receipt"], "session/2")

        steps = [
            "invalid",
            json.dumps(dict(action="write", path="second", text="line" * 13000)),
            json.dumps(dict(action="replace", path="file", old="x", text="new")),
            '{"action":"submit","answer":"yes"}',
        ]
        outcome, receipt = execute(steps)
        self.assertTrue(outcome["accepted"] and receipt["incomplete"])
        self.assertEqual(len(receipt["tools"]), 2)
        self.assertIn("recovery", receipt["components_ns"])
        outcome, _ = execute(steps + ['{"action":"finish","answer":"no"}'])
        self.assertTrue(outcome["lost"])
        self.assertEqual(execute([])[1]["status"], "timeout")
        self.assertEqual(
            sum(receipt["components_ns"].values()),
            receipt["events"][-1]["ns"] - receipt["events"][0]["ns"],
        )

    def test_inventory(self):
        data = {
            "a.py": "# comment\ndef f(x):\n if x: return True\n return False",
            "d/d.json": "[1,2]",
            "guide.md": "Guide",
            "tests.py": "assert True",
        }
        for name, body in data.items():
            p = self.root / "files" / name
            p.parent.mkdir(exist_ok=True, parents=True)
            p.write_text(body)
        roles = {
            k: (r, "authored")
            for k, r in zip(data, ["production", "data", "documentation", "testing"])
        }
        out = inventory.census(
            self.root / "files",
            roles,
            verified=["a"],
            obligations=["a", "b"],
            queries=[("a.py", "d/d.json", 2)],
        )
        self.assertEqual(out["weighted_hops"], 3)
        self.assertEqual(out["files"]["d/d.json"]["records"], 2)
        self.assertEqual(out["complexity"]["p90"], 2)
        self.assertIsNone(out["density"]["authored/production"])
        self.assertEqual(inventory.change(out, out, {}, [], {}, {}, None)["paths"], [])

    def test_truth_and_adverse(self):
        cases = qa.fixtures()
        self.assertEqual(len(cases), 115)
        from edition2.rules import evaluate_cases, detector

        reports = evaluate_cases(cases, detector)
        self.assertTrue(
            all(not x["blocked"] for x in qa.detector(cases, reports).values())
        )
        self.assertTrue(
            all(
                x["blocked"]
                for x in qa.detector(cases, dict.fromkeys(cases, "PASS")).values()
            )
        )
        self.assertTrue(all(x["blocked"] for x in qa.detector(cases, {}).values()))
        for name, contract in qa.CONTRACTS.items():
            fields = contract.split()
            good = {k: "expected-" + k for k in fields}
            self.assertTrue(
                qa.matrix({name: good}, {name: dict(good, evidence="p")}, fields)[
                    "complete"
                ]
            )
            for key in fields:
                self.assertFalse(
                    qa.matrix(
                        {name: good},
                        {name: {**good, key: "altered", "evidence": "s"}},
                        fields,
                    )["complete"]
                )
        families = ("value", "state", "trace", "cross", "omission", "retry", "recovery")
        fault = {x: (x, "runnable") for x in families}
        self.assertTrue(
            all(
                v["rate"] == 1
                for v in qa.mutations(
                    fault,
                    {
                        x: dict(fault=x, executed=True, sensitive=True, clean=True)
                        for x in fault
                    },
                ).values()
            )
        )
        self.assertFalse(
            native.events_ok(
                [{"Package": "wrong", "Test": "T", "Action": "pass"}], [("a", "T")]
            )
        )

    def test_pillars(self):
        old = {"data": "a", "src": "0"}
        new = dict(old, src="1")
        result = dict(
            files=new,
            rerun=new,
            writes=["src"],
            consumers=dict.fromkeys(("old_old", "old_new", "new_old", "new_new"), True),
            journal=True,
            owned=True,
            plan=["src"],
            interventions=0,
        )
        self.assertEqual(qa.migration(old, new, result)["status"], "automatic")
        self.assertTrue(
            qa.migration(old, new, dict(result, files={"src": "1"}))["blocked"]
        )
        stages = ["plan", "write", "commit"]
        records = {}
        for case in itertools.product(stages, ("before", "after"), (False, True)):
            extra = {"data": "external"} if case[-1] else {}
            image = {**old, **extra}
            records[case] = (image, extra, "rollback", image)
        self.assertFalse(qa.interruptions(stages, old, new, records)["blocked"])
        records[case] = (old, extra, "rollback", old)
        self.assertTrue(qa.interruptions(stages, old, new, records)["blocked"])
        truth = dict(
            state="x", checks={"c": "FAIL"}, bindings={"c": "id"}, coverage=["c"]
        )
        for mutation in (
            "source",
            "selector",
            "dependency",
            "generated",
            "environment",
            "authority",
        ):
            obs = {
                key: dict(truth, meters={"wall_ns": 3})
                for key in ("cold", "resident", "overlay", "applied")
            }
            self.assertEqual(qa.snapshot(truth, obs)["speedup"]["cold"], 1)
            obs["overlay"].update(state=mutation, checks={"c": "PASS"})
            self.assertTrue(qa.snapshot(truth, obs)["blocked"])
            self.assertIsNone(qa.snapshot(truth, obs)["speedup"])
        before = dict(parents=["a", "b"], checks={"x": 1, "y": 1})
        prediction = dict(
            baseline=fingerprint(before),
            parents=before["parents"],
            sequence=1,
            reasons={"x": "edit"},
        )
        after = dict(
            checks={"x": 2, "y": 2},
            sequence=2,
            reasons={"x": "source"},
            retained_approvals=["y"],
        )
        self.assertTrue(qa.progress(before, prediction, after)["blocked"])
        self.assertEqual(qa.progress(before, prediction, after)["recall"], 0.5)
        trace = {1: [1, 2], 2: [2, 2], 3: [3, 4]}
        self.assertEqual(qa.diagnose(trace, {1: [1]}, [1, 3], 2)["precision"], 0.5)
        self.assertIsNone(qa.diagnose(trace, {}, [], 2, False)["recall"])

    def test_programs(self):
        plan = projects.schedule(["A", "B"], ["X", "Y"], 23)
        self.assertEqual(len(plan), 32)
        self.assertEqual(sum(r["ceiling_ms"] for r in plan), 17 * 3600000)
        self.assertEqual(len(design.transfer(["p", "q"], ["A", "B"], 2, 42)), 16)
        record = projects.reserve(self.db, list(projects.SIZES), "synthetic")
        self.assertEqual(
            len(self.db.load(record, "reserve/2")["rows"]), 2 * len(projects.PROGRAMS)
        )
        self.assertFalse(
            design.responses({"x": [dict(answer="a", locations=["b"])]}, {}, 30)["x"][
                "first"
            ]
        )
        actual = operations.workload(
            {"x": 1}, {"x": dict(reply=1, completed=True, ns=10)}, 100
        )
        self.assertTrue(actual["complete"])
        self.assertTrue(operations.readiness(["a"], ["a"], [], [])["false_ready"])
        self.assertEqual(
            operations.field(
                {
                    "a": [
                        dict(
                            consent=True,
                            workload="w",
                            escapes=1,
                            deployments=4,
                            minutes=1,
                            contributions=1,
                            recovery_minutes=3,
                            incidents=1,
                            retained=1,
                            enrolled=2,
                        )
                    ]
                }
            )["a"]["retention"],
            0.5,
        )

    def test_contrasts(self):
        a = dict.fromkeys(design.COMMON, "standard")
        a.update(
            arm="a",
            model="gpt-6.3-astra",
            effort="low",
            time="development",
            ceiling=1800000,
            subscription_only=True,
            profile="clean",
            native_verified=True,
            requirements_complete=True,
            supported=True,
            tool_receipt="e",
            inventory="i",
            source="s",
            guidance="g",
            minimum=True,
            canonical=True,
            editor="e",
            optional=False,
            complete=True,
            permissions="read",
            setup_metered=True,
        )
        for mode in design.MODES:
            b = dict(a, arm="b", optional=mode == "assistance")
            self.assertTrue(design.contrast(mode, [a, b]))
            with self.assertRaises(ValueError):
                design.contrast(mode, [a, dict(b, effort="medium")])
        with self.assertRaises(ValueError):
            design.contrast(
                "assistance", [a, dict(a, arm="b", source="other", optional=True)]
            )
