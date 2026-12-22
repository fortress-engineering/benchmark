"""Tests requiring no protected data, vendor archives or provider."""

import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch

from campaigns.archive import Archive, fingerprint
from edition3.campaign import schedule
from edition3.exports import ARMS, SCALES
from edition3.review import roles
from edition31.challenge import audit_cases
from edition31.evidence import verify
from edition31.exports import render
from edition31.oracle import LEVEL, invariants, trace
from edition31.population import (
    day,
    payment,
    population,
    positive,
    retail,
    warranty,
    work,
)
from edition31.propagation import interventions
from edition31.scale import graph_metrics, growth, mapping, specification
from edition31.study import limits


class Controls(unittest.TestCase):
    def test_profiles(self):
        with patch("edition3.exports.resources", return_value={}):
            for i, s in enumerate(SCALES):
                operations = []
                for a in ARMS:
                    files = render(None, s, a)
                    owners = mapping(i, a)
                    self.assertTrue(
                        all(row["owner"] in files for row in owners.values())
                    )
                    ops = {op for row in owners.values() for op in row["operations"]}
                    self.assertEqual(
                        ops & LEVEL.keys(), {op for op, n in LEVEL.items() if n <= i}
                    )
                    operations.append(ops)
                    self.assertEqual(
                        set(k for k in files if k.endswith("_test.go")),
                        set(k for k, v in roles(files).items() if v[0] == "testing"),
                    )
                self.assertTrue(all(v == operations[0] for v in operations))

    def test_wrong_arm(self):
        with self.assertRaises(ValueError):
            render(None, "small", "unknown")

    def test_expiry(self):
        for date, code in ((7, "ok"), (8, "expired")):
            seq = retail(0) + [warranty()[0], day(date), warranty()[1]]
            r = trace(0, {}, seq)
            self.assertEqual(r[-1]["Code"], code)
            self.assertEqual(r[-1]["State"] == r[-2]["State"], code != "ok")

    def test_atomic_charge(self):
        r = trace(1, {}, retail(0) + payment() + [work("unmatch", "one")])
        self.assertEqual(r[-1]["Code"], "sequence")
        self.assertEqual(r[-1]["State"], r[-2]["State"])
        r[-1]["State"]["Journal"][0]["Tax"] += 1
        with self.assertRaises(ValueError):
            invariants(r[-1]["State"])

    def test_level_rejection(self):
        for i in range(3):
            seq = [work(k) for k, n in LEVEL.items() if n > i]
            self.assertTrue(
                all(r["Code"] == "unknown_operation" for r in trace(i, {}, seq))
            )

    def test_review_boundaries(self):
        self.assertEqual(len(audit_cases(0, {}, positive)), 3)

    def test_trace_and_counterfactuals(self):
        rows, meta = population(0, {})
        stats = specification(0, rows, meta)
        witnesses = dict(interventions(0, {}, rows, stats))
        self.assertEqual(witnesses.keys(), stats["links"].keys())
        self.assertTrue(all(p["observed"] != "ok" for p in witnesses.values()))
        with self.assertRaises(ValueError):
            growth([stats] * 4)
        with self.assertRaises(ValueError):
            specification(0, rows[1:], meta)
        with self.assertRaises(ValueError):
            specification(0, rows, {**meta, "coverage": {}})

    def test_illegal_import(self):
        graph = dict(
            nodes=[".", "internal/core", "internal/memory"],
            edges=[(".", "internal/core"), ("internal/core", "internal/memory")],
            cycles=[],
        )
        with self.assertRaises(ValueError):
            graph_metrics(graph, "hexagonal")
        graph["edges"] = [(".", "internal/core"), ("internal/memory", "internal/core")]
        with self.assertRaises(ValueError):
            graph_metrics(graph, "hexagonal")

    def test_exclusions(self):
        d = roles(
            [
                "README.md",
                "main.go",
                "main_test.go",
                "go.mod",
                "internal/tables/country/en.json",
                "internal/tables/LICENSE-intl",
            ]
        )
        self.assertEqual(
            [k for k, v in d.items() if v == ("production", "authored")], ["main.go"]
        )

    def test_population_limits(self):
        rows = schedule(112)
        design = limits(rows)
        self.assertEqual(
            design["design"], dict(slots=880, seconds=420 * 3600, primary=320)
        )
        self.assertEqual(
            design["bounded"], dict(slots=600, seconds=300 * 3600, primary=240)
        )
        rows[0]["ceiling_ms"] += 1
        with self.assertRaises(ValueError):
            limits(rows)

    def test_reject_cross_edition(self):
        with TemporaryDirectory() as folder:
            db = Archive(Path(folder))
            wrong = db.save(dict(schema="seal/3", registration=fingerprint("old")))
            with self.assertRaises(ValueError):
                verify(db, wrong)
