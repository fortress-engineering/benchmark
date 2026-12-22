import itertools
import math
import unittest
from collections import Counter
from statistics import mean

from campaigns.archive import fingerprint
from measurements import agreement as ag, inference as st


class Analysis(unittest.TestCase):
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
        scales = ("small", "moderate", "large", "enterprise")
        values = dict(zip(scales, [[-2, -1]] * 2 + [[1, 2]] * 2))
        with self.assertRaises(ValueError):
            st.crossings(values)
        self.assertEqual(st.crossings(values, scales), [("moderate", "large")])
        del values["moderate"]
        self.assertEqual(st.crossings(values, scales), [])
        self.assertAlmostEqual(ag.distribution("aab", "ab")["ceiling"], 0.918295834)
        self.assertEqual(st.contrast([-2, 2], 1, 1), "unresolved")
        self.assertEqual(
            st.trend([dict(id=1, series=1), dict(id=2, series=2)], 1)[0]["judgment"],
            "ineligible",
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

    def test_population_and_robustness(self):
        summary = st.describe([None, 1, 2, 3, 4, 10000])
        self.assertEqual(
            [summary["median"], summary["mad"], summary["missing"]], [3, 1, 1]
        )
        plan = st.blocks([("p", "t", i) for i in range(2)], ["a", "b"], 3)
        values = [dict(r, value=1 if r["arm"] == "b" else None) for r in plan]
        result = st.matched(plan, values, ["a", "b"], [0, 1], 10)
        self.assertEqual(result["sensitivity"], [0, 1])
        self.assertIsNone(result["estimate"])
        with self.assertRaises(ValueError):
            st.matched(plan, values[2:], ["a", "b"], [0, 1], 10)
        with self.assertRaises(ValueError):
            st.matched(
                plan, [dict(r, value=True) for r in plan], ["a", "b"], [0, 1], 10
            )
