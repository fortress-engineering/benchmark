"""Independent malformed, omission, denial and accounting controls."""

import copy
import tempfile
import unittest
from pathlib import Path

from campaigns.archive import Archive, fingerprint
from edition2 import study, controller, integrity, timing


class ObservationChecks(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.db = db = Archive(Path(tmp.name) / "db")
        self.source = db.save(
            dict(schema="snapshot/1", files={"names.txt": db.put(b"one\ntwo\n")})
        )
        editor = controller.Editor(
            db,
            self.source,
            {},
            dict(files=4, path=50, blob=500, total=1000, output=1600),
        )
        self.messages = [
            dict(role="developer", content="guide"),
            dict(role="user", content="task"),
        ]
        actions = [
            '{"action":"read","path":"names.txt"}',
            '{"action":"search","text":"one"}',
            '{"action":"list"} trailer',
            '{"action":"submit","answer":"yes"}',
        ]

        def grade(db, c):
            expected = dict(readonly=True, source=self.source, alternatives=["yes"])
            independent = dict(
                evidence=[db.put(b"evidence")],
                candidate=fingerprint(c),
                oracle=fingerprint(expected),
                sensitivity=True,
                assurance=True,
                compatibility=True,
                adherence=None,
                certificate=None,
            )
            return study.verified_submission(db, c, expected, independent)

        self.verdict = controller.session(
            editor, "comprehension", self.messages, controller.Script(actions), grade
        )
        self.record = db.load(self.verdict["receipt"], "session/2")

    def test_observations(self):
        r = self.record
        self.assertTrue(integrity.receipt(self.db, r, self.verdict, "comprehension"))
        self.assertEqual(
            (r["navigation"]["unique"], r["navigation"]["repeated"]), (2, 1)
        )
        self.assertEqual(r["timing"]["classes"], {"ok": 3, "trailing": 1})
        self.assertEqual(r["timing"]["closed"], 4)
        self.assertTrue(self.verdict["accepted"] and r["incomplete"])
        self.assertEqual(integrity.evidence_summary([r])["unavailable"], 1)
        self.assertEqual(timing.cause(r), "unresolved")
        with self.assertRaises(ValueError):
            timing.cause(
                r,
                dict(
                    receipt=fingerprint(r),
                    reviewer="r",
                    evidence="elapsed",
                    counterexample="",
                    cause="model",
                ),
            )

    def test_tampering(self):
        for key in (
            "components_ns",
            "accounting",
            "navigation",
            "submissions",
            "tools",
        ):
            row = copy.deepcopy(self.record)
            if key == "submissions":
                row[key][0]["ns"] += 1
            elif key == "tools":
                row[key][0]["response_index"] = 0
            else:
                row[key] = {}
            with self.assertRaises(ValueError):
                integrity.receipt(self.db, row, self.verdict, "comprehension")
        bad = copy.deepcopy(self.verdict)
        bad["judgments"][0]["evidence"]["compatibility"] = None
        with self.assertRaises(ValueError):
            integrity.receipt(self.db, self.record, bad, "comprehension")

    def test_comparison_population(self):
        db = self.db
        truth = db.put(b"key")
        envelope = dict(source=self.source, assignment="shared", guidance="shared")
        spec = dict(
            subjects=[db.save(envelope)] * 2,
            keys=[
                db.save(
                    dict(
                        arm=arm,
                        source=self.source,
                        task="locate",
                        prompt="shared",
                        guidance="shared",
                        oracle=truth,
                        concealed=[truth],
                    )
                )
                for arm in "ab"
            ],
        )
        variants = [dict(arm="a"), dict(arm="b")]
        self.assertTrue(integrity.cohort(db, spec, variants))
        spec["keys"].pop()
        spec["subjects"].pop()
        with self.assertRaises(ValueError):
            integrity.cohort(db, spec, variants)
