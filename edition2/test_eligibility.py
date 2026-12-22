import json
import unittest
from campaigns.archive import fingerprint
from edition2 import eligibility as gates
from edition2.registry import registry, ROOT


class Conditions(unittest.TestCase):
    def test_changes(self):
        prior = json.loads((ROOT / "draft5.json").read_bytes())
        self.assertTrue(gates.reconcile(registry(), prior)["eligible"])
        prior["rules"]["RESEARCH-001"] = {"source": "future"}
        amendment = gates.reconcile(registry(), prior)
        self.assertEqual(amendment["missing"], ["RESEARCH-001"])
        self.assertFalse(amendment["eligible"])
        one = dict(definition="a", assigned=5, valid=5, incident=False)
        series = {
            "schema": "series/2",
            "common": {"client": "c", "model": "m"},
            "date": 12,
            "withdrawn": False,
            "cells": {"a": one, "b": dict(one, definition="b")},
        }
        target = dict(series, cells={"a": one, "b": dict(one, definition="c")})
        continuity = dict(
            series=fingerprint(series),
            target=fingerprint(target),
            verified=True,
            evidence="service-record",
            checked=10,
            expires=15,
            exposed=[],
        )
        check = gates.compatible(series, target, continuity)
        self.assertTrue(check["a"]["eligible"])
        self.assertFalse(check["b"]["eligible"])
        self.assertFalse(
            gates.compatible(series, target, dict(continuity, expires=11))["a"][
                "eligible"
            ]
        )
        self.assertFalse(
            gates.compatible(series, target, dict(continuity, verified=False))["a"][
                "eligible"
            ]
        )
        self.assertFalse(
            gates.compatible(series, target, dict(continuity, exposed=["a"]))["a"][
                "eligible"
            ]
        )

    def test_external_operations(self):
        before = {"a": dict(digest="one", size=10)}
        after = dict(before, b=dict(digest="two", size=30))
        proof = dict(
            host_clean=True,
            first_verified_ns=100,
            privilege_surprise=False,
            workflow=True,
            upgrade=True,
            removal=True,
        )
        valid = gates.installation(
            before, after, before, ["b"], "release", "release", proof
        )
        self.assertTrue(valid["approved"])
        self.assertEqual(valid["installed_bytes"], 30)
        self.assertFalse(
            gates.installation(
                before, after, after, ["b"], "release", "release", proof
            )["approved"]
        )
        slots = gates.operational_schedule(["cold-change", "merge"], 4, 8)
        self.assertEqual(len(slots), 32)
        self.assertEqual(len(set(x["mode"] for x in slots[::4])), 4)
        comparison = {"unseen": dict(actual=4, simple=3, extended=2)}
        self.assertLess(gates.proxy_gain(["known"], comparison)["mean"], 0)
        with self.assertRaises(ValueError):
            gates.proxy_gain(["unseen"], comparison)
