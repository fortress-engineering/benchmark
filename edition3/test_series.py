"""Public regression controls use only illustrative in-memory assignments."""

import json
import tempfile
from pathlib import Path
from unittest import TestCase
from unittest.mock import patch

from campaigns.archive import Archive, canonical, fingerprint
from edition2.controller import Script, session
from edition3 import campaign as c
from edition3 import measure as m
from edition3.exports import ARMS, SCALES, resources
from edition3.population import population
from edition3.qualification import compare
from edition3.review import boundary, review_file


class Design(TestCase):
    def test_counts(self):
        rows = c.schedule(55)
        self.assertEqual(rows, c.schedule(55))
        self.assertNotEqual(rows, c.schedule(56))
        self.assertEqual(
            c.population(rows),
            dict(
                primary=dict(slots=320, seconds=648000),
                dedicated=dict(slots=560, seconds=864000),
            ),
        )
        for i in range(0, len(rows), 4):
            block = rows[i : i + 4]
            self.assertEqual({x["arm"] for x in block}, set(ARMS))
            self.assertEqual(
                len({(x["scale"], x["task"], x["repeat"]) for x in block}), 1
            )

    def test_corruptions(self):
        for change in [
            dict(ceiling_ms=1),
            dict(parent=None),
            dict(project="elsewhere"),
            dict(repeat=False),
        ]:
            rows = c.schedule(0)
            next(r for r in rows if r["task"] == "handoff").update(change)
            with self.assertRaises(ValueError):
                c.population(rows)

    def test_legacy(self):
        rows, meta = population(0, {})
        self.assertEqual(meta["groups"]["legacy"], 289)
        wire = b"".join(canonical(w) + b"\n" for _, ws in rows for w in ws)
        compare(wire, rows)
        for mutation in (
            wire + b"{}\n",
            wire.replace(b'"ok"', b'"wrong"', 1),
            wire[:-2],
        ):
            with self.assertRaises((ValueError, StopIteration)):
                compare(mutation, rows)

    def test_unknown(self):
        with self.assertRaises(ValueError):
            review_file("internal/new.go", {}, {})
        with self.assertRaises(ValueError):
            boundary(0, ARMS[0], dict(nodes=["."], edges=[], cycles=[]))
        with tempfile.TemporaryDirectory() as tmp:
            Path(tmp, "address.zip").write_bytes(b"untrusted")
            with self.assertRaises(ValueError):
                resources(Path(tmp), 1)

    def test_matched(self):
        rows = [
            dict(
                task="development",
                scale=s,
                arm=a,
                repeat=i,
                value=int((j == 0) == (a == ARMS[0])),
            )
            for j, s in enumerate(SCALES)
            for a in ARMS
            for i in range(5)
        ]
        result = m.matched(rows, "development", (0, 1), 1)
        x = result["contrasts"][0]
        self.assertEqual(x["descriptive_reversals"], [["small", "moderate"]])
        self.assertFalse(x["supported_brackets"])
        rows[0]["value"] = None
        self.assertIsNone(
            m.matched(rows, "development", (0, 1), 1)["contrasts"][0]["differences"][0]
        )
        with self.assertRaises(ValueError):
            m.matched(rows[1:], "development", (0, 1), 1)

    def test_break_even(self):
        rows = [dict(matched=True, baseline=[2, 3], treatment=[3])] * 3
        self.assertEqual(m.adoption(3, rows)["sustained"], 2)
        with self.assertRaises(ValueError):
            m.adoption(3, [dict(rows[0], matched=False)])

    def test_registry(self):
        self.assertEqual(len(m.coverage()), 68)
        self.assertEqual({tuple(r["scales"]) for r in m.coverage().values()}, {SCALES})

    def test_scope(self):
        old = {"README.md": "a", "old_test.go": "a", "go.mod": "a"}
        for path in ("old_test.go", "go.mod", "internal/tables/a.go", "main.go"):
            with self.assertRaises(ValueError):
                c.scoped("replacement", old, {**old, "README.md": "b", path: "x"})


class InMemory(TestCase):
    def setUp(self):
        t = tempfile.TemporaryDirectory()
        self.addCleanup(t.cleanup)
        self.db = db = Archive(t.name)
        self.src = c.snapshot(db, {"README.md": db.put(b"Guide")})
        self.truth = db.save({"x": 1})
        self.spec = dict(
            task="comprehension", prompt="example", source=self.src, truth=self.truth
        )

    def test_exclusion(self):
        with self.assertRaises(ValueError):
            c.materialize(self.db, dict(self.spec, truth=self.db.put(b"Guide")))
        ed, _, msgs = c.materialize(self.db, self.spec)
        self.assertTrue(ed.readonly)
        self.assertNotIn(self.truth, str(msgs))
        with self.assertRaises(ValueError):
            ed.edit("delete", "README.md", {})

    def scripted(self, answers):
        ed, t, msgs = c.materialize(self.db, self.spec)
        items = [
            json.dumps(dict(action="submit", answer=json.dumps(x))) for x in answers
        ]
        r = session(
            ed, t, msgs, Script(items), c.Auditor(self.spec, ed.source, "script")
        )
        return dict(evaluation=self.db.save(r), cell="small/clean/" + t, task=t)

    def test_partial(self):
        v = self.scripted([{"x": 1}, {"x": True}])
        result = m.study_cell(self.db, [v], synthetic=True)
        self.assertEqual((result["lost"], result["accepted"]), (1, 0))
        self.assertIsNone(result["metrics"]["E04"]["raw"]["input"])
        with self.assertRaises(ValueError):
            m.study_cell(self.db, [v])
        with self.assertRaises(ValueError):
            m.study_cell(self.db, [v, v], synthetic=True)

    def test_timeout(self):
        row = self.scripted([])
        result = m.study_cell(self.db, [row], synthetic=True)
        self.assertEqual(result["valid"], 1)
        self.assertEqual(result["metrics"]["E08"]["raw"]["partial"], 1)

    def test_agreement(self):
        rows = [
            dict(
                id=n,
                cell="sample",
                label="A",
                accepted=(n != 2),
                adherent=True,
                checkpoint=t,
                evidence=self.truth,
            )
            for n in range(3)
            for t in ("first", "final")
        ]
        r = m.decisions(self.db, rows, ["A", "B"], "discretionary")
        self.assertEqual(r["first"]["report"]["joint"], [1 / 3, 1 / 3])
        with self.assertRaises(ValueError):
            m.decisions(self.db, rows[:-1], ["A", "B"], "discretionary")

    def test_independent_ledger(self):
        plan = self.db.save(
            dict(schema="ledger/3", metric="X03", units={"x": {"predictions": 1}})
        )
        row = dict(
            schema="observation/3",
            plan=plan,
            unit="x",
            reviewers=["u", "v"],
            sources=[self.truth],
            values=dict(correct=0, predictions=1),
        )
        r = m.linked(self.db, "X03", plan, {"x": self.db.save(row)})
        self.assertEqual(r["metric"]["raw"]["correct"], 0)
        for alt in (
            dict(reviewers=["u", "u"]),
            dict(values=dict(correct=1, predictions=2)),
        ):
            with self.assertRaises(ValueError):
                m.linked(self.db, "X03", plan, {"x": self.db.save(dict(row, **alt))})

    @patch("edition3.campaign.client_id", return_value="mock")
    def test_gate(self, _):
        db = self.db
        keys = {}
        for s in SCALES:
            for a in ARMS:
                for t in c.TASKS:
                    keys[c.key(s, a, t)] = db.save(
                        dict(
                            self.spec,
                            schema="assignment/3",
                            scale=s,
                            arm=a,
                            task=t,
                            reference=self.src,
                            adverse=self.src,
                            behavior=None,
                            alternate=None,
                            substitute=None,
                        )
                    )
        inputs = db.save(
            dict(schema="inputs/3", keys=keys, holdout=self.truth, schedule_seed=7)
        )
        qa = db.save(dict(schema="qualification-set/3", inputs=inputs))
        reg = c.freeze(db, 7, keys, qa, self.truth)
        with self.assertRaises(ValueError):
            c.prepare(db, reg, 0, {}, None)
        db.replica = db
        anchor = db.save(dict(schema="seal/3", registration=reg, qualification=qa))
        db.pin("seal", anchor, anchor)
        gates = {
            n: db.save(
                dict(
                    schema="gate/3",
                    gate=n,
                    registration=reg,
                    client="mock",
                    passed=True,
                    owner="dummy",
                    tariff=fingerprint(None),
                    conditions=fingerprint(c.CONDITIONS),
                    evidence=self.truth,
                )
            )
            for n in c.GATES
        }
        with self.assertRaises(ValueError):
            c.prepare(db, reg, 0, gates, {"different": True})
        authority, (release, editor, task, msg), judge = c.prepare(
            db, reg, 0, gates, None
        )
        self.assertEqual(authority, fingerprint(release))
        self.assertFalse((db.root / "refs/start").exists())
        db.pin("correction", reg, self.truth)
        with self.assertRaises(ValueError):
            c.prepare(db, reg, 1, gates, None)
