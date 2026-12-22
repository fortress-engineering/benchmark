"""Independent expected counts and adverse controls. No participant data."""

import unittest

from campaigns.archive import Archive, fingerprint, identity
from measurements import assurance as qa, rules, transfer
from measurements.measure import measure, replay, instrument, coverage
from measurements.registry import registry, calculate, validate
from measurements.readiness import WITNESSES

CATALOG = "afa514f5e431ebf589e39a3dc26bb9ace7dc30615f8fa8d76f12322622e8c678"


def examples():
    for key, field in WITNESSES.items():
        value = (
            ["a"]
            if field == "durable_effects"
            else "unsupported"
            if field == "support_claim"
            else "a"
        )
        yield (
            key,
            {field: value},
            {field: value},
            [
                0
                if field in {"durable_effects", "continuation", "support_claim"}
                else 1,
                1,
            ],
        )
    yield (
        "ARCH-DEPENDENCY-001",
        dict(owners=["a"]),
        dict(modified=["a", "b", "c"], accepted=True),
        [2, 1],
    )
    yield (
        "REPO-DOCS-001",
        dict(facts=["a"]),
        dict(facts=["a"], minutes=[2, 3], accepted=False),
        [5, 0],
    )
    t = dict(limit_seconds=900, width=3, radius=1, workflow="minimal")
    r = dict(
        thread="1",
        elapsed_seconds=900,
        submissions=[
            dict(seconds=4, receipt="a", accepted=True),
            dict(seconds=8, receipt="b", accepted=False),
        ],
    )
    yield "E01", t, r, [0, 1]
    yield "E02", t, r, [1, 1, 1, 1]
    yield "E03", t, r, [900, 0]
    yield (
        "E04",
        t,
        dict(
            r,
            incomplete=False,
            turns={"a": dict(input=10, uncached=3, cached=6, writes=1, output=2)},
        ),
        [10, 0, 3, 0, 6, 0, 1, 0, 2, 0],
    )
    verdict = dict(label="x", accepted=True, adherent=True)
    yield (
        "E05",
        dict(
            opportunities=["a", "b", "c"],
            checkpoint="final",
            vocabulary=["x", "y"],
            kind="framework",
        ),
        dict(a=verdict, b=verdict, c=dict(verdict, label=None)),
        [1, 1, 1, 3],
    )
    tree = dict(
        files={
            "a": dict(bytes=8, authored=True, digest="a"),
            "b/c": dict(bytes=12, authored=False, digest="b"),
        },
        queries=[["a", "b/c", 2]],
        obligations=["x"],
    )
    actual = dict(files={"a": "a", "b/c": "b"}, verified=["x"])
    yield "E06", tree, actual, [8, 1]
    yield "E07", tree, actual, [4, 2, 6, 2]
    yield (
        "E08",
        t,
        dict(
            r, actions=dict(a="closed", b="malformed", c="outstanding"), incomplete=True
        ),
        [1, 2, 1, 1],
    )
    yield (
        "E09",
        dict(mutant="m"),
        dict(mutant="m", clean=True, executed=True, sensitive=False),
        [0, 1],
    )
    yield "E10", dict(scope=["a"]), dict(modified=["a", "b"]), [1, 2]
    query = dict(answers={"q": [dict(answer="x", locations=["file"])]}, deadline_ms=10)
    answer = dict(attempts={"q": [dict(answer="x", evidence=["file"], ms=2)]})
    yield (
        "A01",
        dict(query, A="a", B="b", practice="other", prior_ms=5),
        dict(answer, unseen=True, prior_ms=5, elapsed_seconds=4, accepted=True),
        [1, 1, 4, 1],
    )
    yield "A02", query, dict(answer, retrievals=[7, 8]), [1, 1, 2, 1, 15, 1]
    costs = dict(review=1, correction=2, recheck=3)
    review = dict(
        reviewer="a",
        author="b",
        blind=True,
        recheck=True,
        findings=["f"],
        interventions=0,
        accepted=True,
        human_minutes=costs,
        agent_minutes=costs,
        compute_minutes=costs,
    )
    yield (
        "A03",
        dict(clock="human_minutes", faults=dict(a=["f"])),
        dict(reviews=dict(a=review)),
        [6, 1],
    )
    step = dict(start="a", journal="j", task="t")
    yield (
        "A04",
        dict(steps=[step], consumers=["legacy"]),
        dict(
            steps=[
                dict(
                    step,
                    end="b",
                    minutes=8,
                    recovery=3,
                    accepted=True,
                    consumers=dict(legacy=True),
                )
            ]
        ),
        [1, 1, 11, 1],
    )
    yield "A05", t, r, [900, 0, 0, 1]
    yield "A06", dict(callers=dict(a="1", b="2")), dict(callers=dict(a="1")), [1, 2]
    yield "A07", t, r, [0, 1, 900, 0]
    yield (
        "A08",
        dict(workload=["a", "b"]),
        dict(
            adoption=5,
            work=dict(
                a=[dict(minutes=2, accepted=False), dict(minutes=3, accepted=True)],
                b=[dict(minutes=4, accepted=True)],
            ),
        ),
        [14, 2],
    )
    yield (
        "A09",
        dict(target="a", effect="b"),
        dict(first="c", effect="b", elapsed_seconds=8),
        [0, 1, 8, 1],
    )
    yield (
        "A10",
        dict(holdout="f", direction="lower", opportunities=["a", "b"]),
        dict(holdout="f", treatment=9, control=4, exceptions=["a"]),
        [-5, 1, 1, 2],
    )
    chain = dict(
        identity="one",
        end="x",
        accepted=True,
        first_site="a",
        eligible_sites=["a"],
        retrieved=0,
        correction_ns=0,
        review_ns=0,
        elapsed_ns=60_000_000_000,
    )
    yield (
        "X01",
        dict(branch="x"),
        dict(
            chain=[
                chain,
                dict(
                    chain,
                    identity="two",
                    start="x",
                    forecast_ns=1,
                    edit_ns=2,
                    private_context=[],
                ),
            ]
        ),
        [1, 1, 1, 1],
    )
    yield "X02", dict(fact="x"), dict(fact=None, status="unknown"), [0, 0, 0, 1, 1, 1]
    yield (
        "X03",
        dict(alternatives=["x"]),
        dict(prediction="y", stamp=1, first_edit=2),
        [0, 1],
    )
    yield (
        "X04",
        dict(owners=["a", "b"], direct=["a"], obligations=["o"]),
        dict(owners=["a", "b"], changed=["a", "c"]),
        [2, 1, 1, 2],
    )
    old, new = dict(f="1"), dict(f="2")
    yield (
        "F01",
        dict(original=old, intended=new, supported=True),
        dict(
            files=new,
            writes=["f"],
            consumers={k: True for k in ("old_old", "old_new", "new_old", "new_new")},
            journal="j",
            refused=False,
            owned=True,
            rerun=new,
            plan=["f"],
            interventions=0,
        ),
        [1, 1, 1, 1],
    )
    points = []
    for when in ["before", "after"]:
        for conflict in (False, True):
            external = dict(g="2") if conflict else {}
            image = {**old, **external}
            points.append(
                dict(
                    stage="commit",
                    when=when,
                    conflict=conflict,
                    image=image,
                    external=external,
                    status="rollback",
                    rerun=image,
                )
            )
    yield (
        "F02",
        dict(stages=["commit"], original=old, intended=new),
        dict(points=points),
        [4, 4],
    )
    truth = dict(state="a", checks=dict(x="PASS"), bindings=dict(x="a"), coverage=["x"])
    yield (
        "F03",
        truth,
        {k: dict(truth, meters=dict(wall_ns=2)) for k in qa.MODES},
        [0, 4],
    )
    before = dict(truth, parents=["p"], sequence=0)
    forecast = dict(
        baseline=fingerprint(before),
        parents=["p"],
        sequence=1,
        reasons=dict(x="changed"),
    )
    yield (
        "F04",
        dict(before=before),
        dict(
            forecast=forecast,
            after=dict(
                sequence=2,
                bindings=truth["bindings"],
                checks=dict(x="FAIL"),
                retained_approvals=[],
                reasons=forecast["reasons"],
            ),
        ),
        [1, 1, 1, 1],
    )
    yield "F05", dict(good=False), dict(verdict="PASS"), [1, 1, 0, 0, 0, 1]
    yield (
        "F06",
        dict(traces=dict(x=[1, 2], y=[1, 3]), output=2, bounded=True),
        dict(proposals=["x", "y"], predicted=dict(x=[1])),
        [1, 2, 1, 2, 1, 1],
    )
    for key, expected in {
        "F07": [1, 1],
        "F08": [1, 1, 1, 1],
        "F09": [1, 1],
        "F10": [1, 1],
        "F11": [1, 1, 2, 3],
        "F12": [3, 1, 4, 1, 5, 1, 6, 1],
        "F14": [1, 1, 1, 1],
        "F15": [1, 1, 3, 1],
    }.items():
        fields = dict.fromkeys(qa.CONTRACTS[key].split(), True)
        yield (
            key,
            fields,
            dict(
                fields,
                completed=["x", "y"],
                seconds=3,
                cpu_seconds=4,
                io_bytes=5,
                retained_bytes=6,
            ),
            expected,
        )
    yield (
        "F13",
        dict(blockers=["a", "b"]),
        dict(predicted=["b", "c"], forecast_at=2, trial_at=3, interventions=["x"]),
        [1, 2, 1, 2, 1, 1],
    )
    yield (
        "R01",
        dict(deadline=10, impact=8, effort=12),
        dict(verified=True, finished=11, forecast=9),
        [0, 8, 3, 1],
    )
    yield (
        "R02",
        dict(required=["a", "b"], preimage="p"),
        dict(changes=["a", "x"], restored="p", seconds=3),
        [1, 2, 1, 2, 3, 1],
    )
    person = dict(consent=True, experience="a", accessibility="b")
    yield (
        "R03",
        person,
        dict(
            person,
            completed=True,
            assisted=True,
            critical=["a"],
            access_failures=[],
            seconds=8,
            transferred=True,
        ),
        [0, 1, 1, 1, 0, 1, 8, 1],
    )
    baseline = dict(bytes="x", after="a", comments="b", trace=[1, 2])
    yield "R04", baseline, dict(baseline, no_op="x", trace=[2, 1]), [1, 1, 1, 1, 0, 1]
    system = dict(language="go", version="x")
    yield (
        "R05",
        system,
        dict(
            system,
            packaged=True,
            abi=False,
            bootstrap=True,
            upstream=True,
            consumers=True,
            builds=[1, 2],
        ),
        [0, 1, 1, 1, 3, 2],
    )
    yield (
        "R06",
        dict(consent=True, enrolled=["a", "b"], workload="x"),
        dict(
            consent=True,
            retained=["a"],
            workload="x",
            deployments=["a"],
            escapes=["b", "c"],
            minutes=[3],
            recoveries=[3, 4],
        ),
        [2, 1, 3, 1, 7, 2, 1, 2],
    )


class MemoryArchive(Archive):
    """Exercise Archive.save/load without requiring filesystem hard link support."""

    def __init__(self):
        self.objects = {}

    def put(self, data):
        key = identity(data)
        self.objects[key] = data
        return key

    def read(self, key):
        return self.objects[key]


class Measurements(unittest.TestCase):
    def setUp(self):
        self.db = MemoryArchive()
        self.items = registry()["items"]

    def panel(self, key, cases, mode="control", exclusions=()):
        db = self.db
        units = {
            i: db.save(
                dict(
                    schema="measurement-truth/1",
                    unit=i,
                    objective=key,
                    truth=t,
                    source=db.save(t),
                    inapplicable="outside scope" if i in exclusions else None,
                )
            )
            for i, (t, r) in cases.items()
        }
        plan = db.save(
            dict(
                schema="measurement-plan/1",
                objective=key,
                mode=mode,
                units=units,
                definition=fingerprint(self.items[key]),
                authors=["a"],
                reviewers=["b", "c"],
                arm="clean",
                scale="small",
                cell="group",
                protocol=db.put(b"protocol"),
            )
        )
        observations = {}
        for i, (t, r) in cases.items():
            if r is None:
                observations[i] = None
                continue
            row = dict(
                schema="measurement-record/1",
                plan=plan,
                unit=i,
                status="valid",
                events=r,
                source=db.save([i, r]),
            )
            reviews = {
                k: db.save(
                    dict(
                        schema="measurement-review/1",
                        reviewer=k,
                        payload=fingerprint(row),
                        source=db.save([k, i, r]),
                    )
                )
                for k in ("b", "c")
            }
            observations[i] = db.save(dict(row, reviews=reviews))
        return plan, observations

    def test_every_objective(self):
        self.assertEqual(fingerprint(registry()), CATALOG)
        seen = set()
        for key, t, r, expected in examples():
            with self.subTest(key=key):
                self.assertNotIn(key, seen)
                seen.add(key)
                result = measure(self.db, *self.panel(key, {"x": (t, r)}))
                self.assertEqual(replay(self.db, result["source"]), result)
                data = result["metric"]
                self.assertEqual(data["definition"], coverage()[key]["definition"])
                for i, m in enumerate(self.items[key]["measures"]):
                    x, y = expected[2 * i : 2 * i + 2]
                    self.assertEqual(
                        [data["raw"][m[k]] for k in ("numerator", "denominator")],
                        [x, y],
                    )
                    self.assertEqual(data["values"][m["unit"]], x / y if y else None)
                with self.assertRaises(ValueError):
                    instrument(key, t, {})
        self.assertEqual(seen, set(self.items))

    def test_source_binding_and_missing(self):
        t, r = next((t, r) for key, t, r, _ in examples() if key == "E01")
        plan, refs = self.panel(
            "E01", {"a": (t, r), "b": (t, None), "c": (t, None)}, "control", {"c"}
        )
        cell = measure(self.db, plan, refs)
        self.assertEqual(cell["missing"], ["b"])
        self.assertEqual(cell["eligible"], 2)
        self.assertTrue(cell["blocked"])
        self.assertIsNone(cell["metric"]["values"]["accepted per valid"])
        self.assertEqual(cell["known"]["valid"], 1)
        with self.assertRaisesRegex(ValueError, "replicated scored evidence"):
            measure(self.db, *self.panel("E01", {"a": (t, r)}, "competitor"))
        with self.assertRaisesRegex(ValueError, "submission limit"):
            instrument(
                "E01",
                t,
                dict(
                    r,
                    submissions=[
                        dict(seconds=i, receipt=str(i), accepted=i == 4)
                        for i in range(1, 5)
                    ],
                ),
            )
        row = self.db.load(refs["a"], "measurement-record/1")
        row["events"]["submissions"] = []
        with self.assertRaises(ValueError):
            measure(self.db, plan, dict(refs, a=self.db.save(row)))
        with self.assertRaises(ValueError):
            measure(self.db, plan, {"a": refs["a"]})
        with self.assertRaises(ValueError):
            measure(self.db, *self.panel("E01", {"a": (t, r), "b": (t, r)}))
        with self.assertRaises(ValueError):
            instrument(
                "E01",
                t,
                dict(r, submissions=[dict(seconds=900, accepted=True, receipt="q")]),
            )

    def test_restrictions(self):
        for key, t, r, _ in examples():
            if key.startswith(("R", "F")) or "-" in key:
                with self.assertRaises(ValueError):
                    measure(self.db, *self.panel(key, {"x": (t, r)}, "competitor"))
            if key in ("R03", "R06"):
                with self.assertRaises(ValueError):
                    instrument(key, t, dict(r, consent=False))
        cases = qa.fixtures()
        self.assertEqual(len(cases), 115)
        report = qa.detector(cases, rules.evaluate_cases(cases, rules.detector))
        self.assertFalse(any(x["blocked"] for x in report.values()))
        self.assertTrue(all(x["blocked"] for x in qa.detector(cases, {}).values()))

    def test_invalid_counts_and_forgery(self):
        for key, x in [
            ("E01", dict(accepted=True, valid=1)),
            ("E01", dict(accepted=1.5, valid=2)),
            ("E03", dict(accepted=1, elapsed_seconds=float("inf"))),
            (
                "E04",
                dict(
                    accepted=1, input=1, cached=2, uncached=None, writes=0, output=None
                ),
            ),
            ("X01", dict(correct=2, handoffs=1, minutes=3)),
            ("X02", dict(accurate=1, stale=1, assessed=1, claims=1, unknown=0)),
            ("A10", dict(benefit=-2, units=1, exceptions=3, opportunities=1)),
        ]:
            with self.assertRaises(ValueError):
                validate(key, self.items[key], x)
        raw = dict(accepted=1, valid=1)
        evidence = {k: self.db.save({k: True}) for k in raw}
        with self.assertRaises(ValueError):
            calculate("E01", raw, evidence, dict(valid=1), self.db.read)

    def test_transfer(self):
        plan = transfer.transfer(["a", "b"], ["p", "q"], 2, 42)
        rows = [
            dict(
                assignment=a,
                editor=str(i),
                unseen=True,
                prior_ms=a["prior_ms"],
                value=int(a["profile"] == "a" and a["practice"] == "same"),
            )
            for i, a in enumerate(plan)
        ]
        result = transfer.gains(plan, rows, [0, 1], 5)
        self.assertEqual(result["gains"]["a"]["estimate"], 1)
        self.assertEqual(result["contrasts"][0]["result"]["estimate"], -1)
        self.assertIsNone(result["contrasts"][0]["result"]["interval"])
        rows[0]["editor"] = rows[1]["editor"]
        with self.assertRaises(ValueError):
            transfer.gains(plan, rows, [0, 1], 5)

    def test_adverse_pillars(self):
        cases = {k: (t, r) for k, t, r, _ in examples()}
        t, r = cases["F01"]
        values, detail = instrument("F01", t, dict(r, writes=["f", "foreign"]))
        self.assertTrue(detail["blocked"])
        self.assertEqual(values["automatic"], 0)
        t, r = cases["F02"]
        r["points"][1]["rerun"] = {}
        values, detail = instrument("F02", t, r)
        self.assertTrue(detail["blocked"])
        self.assertEqual(values["safe"], 3)
        with self.assertRaises(ValueError):
            instrument("F02", t, dict(points=r["points"][:-1]))
        t, r = cases["F03"]
        r["overlay"]["bindings"] = {"x": "wrong"}
        values, detail = instrument("F03", t, r)
        self.assertEqual(detail["unsafe"], ["overlay"])
        self.assertIsNone(detail["speedup"])
        t, r = cases["F04"]
        r["after"]["retained_approvals"] = ["x"]
        self.assertTrue(instrument("F04", t, r)[1]["blocked"])
        r["forecast"]["sequence"] = r["after"]["sequence"]
        with self.assertRaises(ValueError):
            instrument("F04", t, r)

    def test_incomplete_and_failed_sessions(self):
        cases = {k: (t, r) for k, t, r, _ in examples()}
        t, r = cases["E03"]
        delivered = dict(
            r, thread="2", elapsed_seconds=4, submissions=r["submissions"][:1]
        )
        cell = measure(
            self.db, *self.panel("E03", {"timeout": (t, r), "pass": (t, delivered)})
        )
        self.assertEqual(cell["metric"]["values"]["elapsed_seconds per accepted"], 904)
        t, r = cases["E04"]
        second = dict(
            r, thread="2", turns={"other": dict(r["turns"]["a"], writes=None)}
        )
        cell = measure(
            self.db, *self.panel("E04", {"first": (t, r), "partial": (t, second)})
        )
        self.assertIsNone(cell["metric"]["raw"]["writes"])
        self.assertEqual(cell["known"]["writes"], 1)
        self.assertEqual(cell["metric"]["raw"]["input"], 20)
