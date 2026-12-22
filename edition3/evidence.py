"""Custodial verification. Never export a registration, its inputs or logs to Git."""

import json
from functools import lru_cache

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition2.integrity import receipt
from edition3.campaign import CONDITIONS, TASKS, freeze, key, population, schedule
from edition3.exports import ARMS, PINS, SCALES
from edition3.measure import coverage, deterministic

WRITING = {"diagnostics", "development", "modification", "replacement", "maintenance"}


def verify_inputs(db, stage):
    for name, ref in stage["custody"].items():
        db.read(ref)
        if name.endswith(".zip"):
            require(ref == PINS[name[:-4]][2], "vendor drift")
    groups = db.load(stage["holdout"], "holdout-index/3")["groups"]
    require(len(groups) == len(SCALES), "reserve")

    @lru_cache(None)
    def replay(ref):
        rows = json.loads(db.read(ref))
        require(rows and all(len(q) == len(a) for q, a in rows), "partial behavior")
        return identity(b"".join(canonical(x) + b"\n" for x in rows)), {
            fingerprint(q) for q, a in rows
        }

    @lru_cache(None)
    def source(ref):
        return fingerprint(db.load(ref, "snapshot/1")["files"])

    total = 0
    reserved = set()
    active = set()
    for i, s in enumerate(SCALES):
        reserve = db.load(groups[i], "holdout/3")
        require(
            reserve["level"] == i and set(reserve["reserved"]) == WRITING,
            "reserve scope",
        )
        for task, rows in reserve["reserved"].items():
            require(
                len(rows) == 5 and all(q and len(q) == len(a) for q, a in rows),
                "holdout length",
            )
            total += len(rows)
            reserved.update(fingerprint(q) for q, a in rows)
        for a in ARMS:
            ctl = db.load(stage["controls"][s + "/" + a], "controls/3")
            evidence = ctl["receipts"]
            require(
                (evidence["arm"], evidence["scale"]) == (a, s)
                and evidence["reference"]
                and set(evidence["checks"]) == WRITING
                and ctl["killed"] == ctl["runnable"] == len(WRITING),
                "missing control",
            )
            for t in TASKS:
                spec = db.load(stage["keys"][key(s, a, t)], "assignment/3")
                label = "maintenance" if t == "handoff" else t
                if label not in WRITING:
                    require(
                        source(spec["source"]) == ctl["baseline"]
                        and spec["behavior"] is None,
                        "read-only drift",
                    )
                    continue
                record = evidence["checks"][label]
                fixture, seq = replay(spec["behavior"])
                active.update(seq)
                require(
                    fixture == record["fixture"]
                    and source(spec["source"]) == record["source"]
                    and source(spec["reference"]) == record["solution"]
                    and spec["adverse"] != spec["reference"]
                    and record["positive"] != record["adverse"],
                    "control drift",
                )
                if label == "modification":
                    active.update(replay(spec["alternate"])[1])
                    require(
                        record["swap"] and db.read(spec["substitute"]), "replacement"
                    )
    require(
        total == len(reserved) and not reserved.intersection(active), "holdout leakage"
    )
    return total


def review_run(db, review, check, exercise, control):
    r = db.load(exercise["record"], "session/2")
    v = db.load(exercise["result"], "evaluation/2")
    require(
        v["receipt"] == exercise["record"]
        and v["valid"]
        and v["accepted"]
        and r["metadata"] == {"synthetic": True}
        and not r["authority"]
        and receipt(db, r, v, "development"),
        "script binding",
    )
    require(
        exercise["native"] == r["processes"]
        and len(r["processes"]) == 2
        and all(
            p["source"] == exercise["source"]
            and not p["exit"]
            and not p["reason"]
            and p["cpu_ns"]
            and p["peak_bytes"]
            for p in r["processes"]
        ),
        "missing worker",
    )
    require(
        review["profile"] == check["arm"]
        and review["scale"] == check["scale"]
        and review["source"] == check["source"]
        and len(review["inventory"]["files"]) == exercise["files"],
        "population mix",
    )
    return deterministic(db, review, check, exercise, control)


def additional(db, inputs, support):
    """Check both signs, the substituted provider and two complete scripted evaluations."""
    stage = db.load(inputs, "inputs/3")
    admission = db.load(support["admission.json"], "admission/3")
    require(
        admission["stage"] == inputs
        and set(admission["records"]) == set(stage["keys"]),
        "incomplete preflight",
    )
    for k, row in admission["records"].items():
        spec = db.load(stage["keys"][k], "assignment/3")
        require(
            row["assignment"] == stage["keys"][k]
            and row["source"] == spec["source"]
            and row["files"] == len(db.load(row["source"], "snapshot/1")["files"]),
            "subject drift",
        )
        if TASKS[spec["task"]] == "comprehension":
            ev = db.load(row["result"], "evaluation/2")
            raw = db.load(ev["receipt"], "session/2")
            require(
                raw["metadata"] == {"synthetic": True}
                and ev["valid"]
                and ev["accepted"]
                and raw["submissions"][-1]["answer"] == spec["truth"]
                and all(x["source"] == row["source"] for x in raw["submissions"])
                and [x["accepted"] for x in ev["judgments"]] == [False, True],
                "answer key drift",
            )
    bundle = db.load(support["private_checks.json"], "recheck/3")
    require(
        bundle["stage"] == inputs and set(bundle["logs"]) == set(stage["controls"]),
        "replay population",
    )
    groups = db.load(stage["holdout"], "holdout-index/3")["groups"]

    @lru_cache(None)
    def corpus(scale, task, ref):
        reserve = db.load(groups[SCALES.index(scale)], "holdout/3")["reserved"][task]
        return fingerprint(json.loads(db.read(ref)) + reserve)

    for name, group in bundle["logs"].items():
        require(set(group) == WRITING, "control coverage")
        for task, data in group.items():
            ref = stage["keys"][name + "/" + task]
            require(data["assignment"] == ref, "crossed assignment")
            spec = db.load(ref, "assignment/3")
            fixed = db.load(spec["reference"], "snapshot/1")["files"]
            broken = db.load(spec["adverse"], "snapshot/1")["files"]
            alt = (
                {**fixed, spec["seam"]: spec["substitute"]}
                if task == "modification"
                else None
            )
            for kind, files in [
                ("positive", fixed),
                ("adverse", {**broken, spec["path"]: fixed[spec["path"]]}),
                ("swap", alt),
            ]:
                if files is None:
                    continue
                run = data[kind]
                negative = kind == "adverse"
                expected = (
                    spec["alternate"]
                    if kind == "swap"
                    else fingerprint([])
                    if negative
                    else corpus(spec["scale"], task, spec["behavior"])
                )
                require(run["corpus"] == expected, "missing reserve cases")
                require(
                    run["files"] == fingerprint(files)
                    and bool(run["exit"]) == negative,
                    "fault mismatch",
                )
                events = [json.loads(x) for x in db.read(run["stdout"]).splitlines()]
                names = (
                    ["TestCorpus"]
                    if kind == "swap"
                    else [spec["test"]]
                    if negative
                    else [spec["test"], "TestCorpus"]
                )
                require(
                    all(
                        any(
                            e.get("Test") == n
                            and e["Action"] == ("fail" if negative else "pass")
                            for e in events
                        )
                        for n in names
                    ),
                    "control events",
                )
                db.read(run["stderr"])
    proof = db.load(support["enterprise-proof.json"], "seam/3")
    require(
        not json.loads(db.read(proof["rejected"]))["accepted"]
        and proof["assignment"] == stage["keys"]["enterprise/clean/development"],
        "adverse",
    )
    for ref, task in [
        (proof["result"], "development"),
        (support["small"], "modification"),
    ]:
        result = db.load(ref, "evaluation/2")
        raw = db.load(result["receipt"], "session/2")
        require(
            raw["metadata"] == {"synthetic": True}
            and result["valid"]
            and result["accepted"]
            and receipt(db, raw, result, task),
            "scripted evaluation",
        )


def qualify(db, inputs, records, persistence, support):
    stage = db.load(inputs, "inputs/3")
    reserved = verify_inputs(db, stage)
    additional(db, inputs, support)
    rows = []
    expected = {s + "/" + a for s in SCALES for a in ARMS}
    require(
        set(records) == set(persistence) == set(stage["controls"]) == expected,
        "incomplete matrix",
    )
    for s in SCALES:
        common = set()
        for a in ARMS:
            name = s + "/" + a
            review, check, exercise = records[name]
            ctl = db.load(stage["controls"][name], "controls/3")
            require((s, a) == (review["scale"], review["profile"]), "misfiled source")
            pg = persistence[name]
            require(pg["legacy_control"] and pg["requests"] > 0, "missing rollback")
            common.add(
                (
                    check["tests"]["oracle"],
                    check["log"]["wire"]["wire"],
                    pg["reply"],
                    pg["requests"],
                )
            )
            rows.append(review_run(db, review, check, exercise, ctl))
        require(len(common) == 1, "behavioral divergence")
    for ref in support.values():
        db.read(ref)
    return dict(
        schema="qualification-set/3",
        inputs=inputs,
        rows=rows,
        persistence=persistence,
        registry=coverage(),
        support=support,
        reserved=reserved,
    )


def seal(db, qa):
    stage = db.load(qa["inputs"], "inputs/3")
    q = db.save(qa)
    plan = freeze(db, stage["schedule_seed"], stage["keys"], q, stage["holdout"])
    ref = db.save(dict(schema="seal/3", registration=plan, qualification=q))
    db.pin("seal", ref, ref)
    return ref


def verify(db, ref):
    """Re-derive the private matrix on a restored working copy, without network or a client."""
    anchor = db.load(ref, "seal/3")
    plan = anchor["registration"]
    require(
        db.lookup("seal", ref) == ref and db.lookup("registration", plan) == plan,
        "missing pins",
    )
    r = db.load(plan, "registration/3")
    require(
        not r["authorized"]
        and r["conditions"] == CONDITIONS
        and r["slots"] == schedule(r["seed"])
        and r["counts"] == population(r["slots"])
        and r["qualifications"] == anchor["qualification"],
        "registration mismatch",
    )
    q = db.load(anchor["qualification"], "qualification-set/3")
    inputs = db.load(q["inputs"], "inputs/3")
    require(
        inputs["keys"] == r["keys"]
        and inputs["holdout"] == r["holdout"]
        and inputs["schedule_seed"] == r["seed"],
        "foreign keys",
    )
    records = {}
    for row in q["rows"]:
        items = db.load(row["evidence"], "offline/3")["records"]
        name = row["scale"] + "/" + row["arm"]
        require(items[3] == inputs["controls"][name], "control substitution")
        records[name] = [
            db.load(k, schema)
            for k, schema in zip(
                items[:3], ("review/3", "qualification/3", "rehearsal/3"), strict=True
            )
        ]
    regenerated = qualify(db, q["inputs"], records, q["persistence"], q["support"])
    require(
        fingerprint(regenerated) == anchor["qualification"]
        and seal(db, regenerated) == ref,
        "replay mismatch",
    )
    return dict(
        seal=ref,
        registration=plan,
        qualification=anchor["qualification"],
        counts=r["counts"],
        reserved=q["reserved"],
        applications=len(records),
    )
