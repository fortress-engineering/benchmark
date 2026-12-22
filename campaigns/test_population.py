"""Controls for population balance, ancestry, cap and non-replacement."""

import unittest
from collections import Counter
from .population import ARMS, analyze_pilot, dependency, plan


class Design(unittest.TestCase):
    def setUp(self):
        self.schedule = plan("1" * 64)
        self.rows = self.schedule["order"]

    def test_balance(self):
        self.assertEqual(len(self.rows), 512)
        self.assertEqual(sum(v["minutes"] for v in self.rows), 18000)
        self.assertEqual(len({r["id"] for r in self.rows}), 512)
        self.assertEqual(self.schedule, plan("1" * 64))
        self.assertNotEqual(self.schedule, plan("2" * 64))
        visits = set()
        for n in range(0, len(self.rows), 16):
            segment = self.rows[n : n + 16]
            for j in range(4):
                self.assertEqual({r["arm"] for r in segment[j::4]}, set(ARMS))
            pairs = []
            for j in range(0, 16, 4):
                block = segment[j : j + 4]
                self.assertEqual(len({r["block"] for r in block}), 1)
                self.assertEqual({r["arm"] for r in block}, set(ARMS))
                pairs.extend((a["arm"], b["arm"]) for a, b in zip(block, block[1:]))
            self.assertEqual(len(set(pairs)), 12)
            for r in segment:
                for field in ("after", "briefing"):
                    if r[field]:
                        self.assertIn(r[field], visits)
                        self.assertTrue(
                            r[field].endswith("/" + r["scale"] + "/" + r["arm"])
                        )
                visits.add(r["id"])
        rep = Counter(
            (r["kind"], r["scale"], r["arm"])
            for r in self.rows
            if r["stage"] in "BD" and r["version"] == "anchor"
        )
        self.assertEqual(set(rep.values()), {1, 5})

    def test_interleaving_and_separate_control_budget(self):
        controls = self.schedule["controls"]
        self.assertEqual(controls["offsets"], list(range(0, 513, 16)))
        self.assertTrue(controls["after_incident"])
        self.assertFalse(controls["scored"])
        self.assertEqual(len(controls["offsets"]) * sum(controls["minutes"]), 1485)
        for start, end in zip(controls["offsets"], controls["offsets"][1:]):
            segment = self.rows[start:end]
            self.assertEqual(len({s["block"].rsplit("/", 1)[0] for s in segment}), 1)
            self.assertEqual(Counter(s["arm"] for s in segment), {a: 4 for a in ARMS})
            for i in range(0, 16, 4):
                self.assertEqual(len({s["arm"] for s in segment[i : i + 4]}), 4)

    def test_flags(self):
        rows = [
            dict(
                r,
                valid=True,
                accepted=j % 2 == 0,
                interface=True,
                contradiction=False,
                stop=str(j % 5),
            )
            for j, r in enumerate(self.rows[:64])
        ]
        self.assertEqual(analyze_pilot(rows)["review"], [])
        with self.assertRaises(ValueError):
            analyze_pilot(rows[:-1] + [rows[0]])
        for r in rows:
            r.update(accepted=False, valid=False, stop="same")
        rows[-1].update(interface=False, contradiction=True)
        flags = analyze_pilot(rows)["review"]
        self.assertTrue(
            {
                "floor/feature",
                "concentrated/diagnosis/same",
                "invalid",
                "truth",
                "interface",
            }
            <= set(flags)
        )
        for r in rows:
            r.update(accepted=True, valid=True)
        self.assertIn("ceiling/onboarding", analyze_pilot(rows)["review"])

    def test_fork(self):
        r = next(r for r in self.rows if r["briefing"])
        self.assertEqual(dependency(r, {}), "pending")
        evidence = {r["briefing"]: dict(valid=True, accepted=True)}
        self.assertEqual(dependency(r, evidence), "blocked")
        evidence[r["briefing"]]["card_reviewed"] = True
        self.assertEqual(dependency(r, evidence), "ready")
        evidence[r["briefing"]]["accepted"] = False
        self.assertEqual(dependency(r, evidence), "blocked")
