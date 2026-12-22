"""Custodial replay of a 3.1 qualification. Never pass untrusted implementations here."""

import json
from collections import Counter
from functools import lru_cache

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition2.integrity import receipt
from edition3.campaign import TASKS
from edition3.evidence import WRITING, review_run, verify_inputs
from edition3.exports import ARMS, SCALES
from edition3.measure import coverage
from edition31.mutations import FAULTS, challenges
from edition31.oracle import trace
from edition31.scale import graph_metrics, growth, mapping, specification
from edition31.study import registration


def controls(db, ref, stage, support):
    admission = db.load(support["admission.json"], "admission/3")
    bundle = db.load(support["private_checks.json"], "recheck/3")
    require(
        admission["stage"] == ref == bundle["stage"]
        and admission["records"].keys() == stage["keys"].keys()
        and bundle["logs"].keys() == stage["sources"].keys(),
        "control population",
    )
    for k, row in admission["records"].items():
        spec = db.load(stage["keys"][k], "assignment/3")
        require(
            row["assignment"] == stage["keys"][k]
            and row["source"] == spec["source"]
            and row["files"] == len(db.load(spec["source"], "snapshot/1")["files"]),
            "exposure",
        )
        if TASKS[spec["task"]] == "comprehension":
            ev = db.load(row["result"], "evaluation/2")
            raw = db.load(ev["receipt"], "session/2")
            require(
                raw["metadata"] == {"synthetic": True}
                and not raw["authority"]
                and ev["valid"]
                and ev["accepted"]
                and raw["submissions"][-1]["answer"] == spec["truth"]
                and all(p["source"] == row["source"] for p in raw["submissions"])
                and [j["accepted"] for j in ev["judgments"]] == [False, True]
                and receipt(db, raw, ev, "comprehension"),
                "read challenge",
            )
    for file, path, task in [
        ("enterprise-proof.json", "enterprise/clean/", "development"),
        ("small-proof.json", "small/hexagonal/", "modification"),
    ]:
        demo = db.load(support[file], "seam/3")
        ev = db.load(demo["result"], "evaluation/2")
        raw = db.load(ev["receipt"], "session/2")
        require(
            demo["assignment"] == stage["keys"][path + task]
            and not json.loads(db.read(demo["rejected"]))["accepted"]
            and raw["metadata"] == {"synthetic": True}
            and not raw["authority"]
            and ev["valid"]
            and ev["accepted"]
            and receipt(db, raw, ev, task),
            "scripted control",
        )
    groups = db.load(stage["holdout"], "holdout-index/3")["groups"]

    @lru_cache(None)
    def fixture(k, s, t):
        reserve = db.load(groups[SCALES.index(s)], "holdout/3")["reserved"][t]
        rows = json.loads(db.read(k))
        return identity(b"".join(canonical(r) + b"\n" for r in rows)), fingerprint(
            rows + reserve
        )

    records = {}
    for name, logs in bundle["logs"].items():
        s, a = name.split("/")
        require(logs.keys() == WRITING, "control scope")
        checks = {}
        impact = {}
        for t, runs in logs.items():
            require(
                runs["assignment"] == stage["keys"][name + "/" + t], "control identity"
            )
            spec = db.load(runs["assignment"], "assignment/3")
            base, fixed, broken = [
                db.load(spec[k], "snapshot/1")["files"]
                for k in ("source", "reference", "adverse")
            ]
            digest, cases = fixture(spec["behavior"], s, t)
            swap = t == "modification"
            require(
                set(runs)
                == {"positive", "adverse", "assignment"}
                | ({"swap"} if swap else set()),
                "control set",
            )
            impact[t] = sorted(
                k for k in set(base) | set(fixed) if base.get(k) != fixed.get(k)
            )
            require(
                impact[t]
                and any(
                    p.endswith(".go") and not p.endswith("_test.go") for p in impact[t]
                ),
                "no production edit",
            )
            for kind in sorted(runs.keys() - {"assignment"}):
                run = runs[kind]
                adverse = kind == "adverse"
                files, expected, tests = (fixed, cases, [spec["test"], "TestCorpus"])
                if adverse:
                    files, expected, tests = (
                        {**broken, spec["path"]: fixed[spec["path"]]},
                        fingerprint([]),
                        [spec["test"]],
                    )
                if kind == "swap":
                    files, expected, tests = (
                        {**fixed, spec["seam"]: spec["substitute"]},
                        spec["alternate"],
                        ["TestCorpus"],
                    )
                require(
                    run["files"] == fingerprint(files)
                    and run["corpus"] == expected
                    and bool(run["exit"]) == adverse,
                    "mutant binding",
                )
                events = [
                    json.loads(line) for line in db.read(run["stdout"]).splitlines()
                ]
                db.read(run["stderr"])
                require(
                    all(
                        any(
                            e.get("Test") == test
                            and e["Action"] == ("fail" if adverse else "pass")
                            for e in events
                        )
                        for test in tests
                    ),
                    "native attribution",
                )
            checks[t] = dict(
                fixture=digest,
                source=fingerprint(base),
                solution=fingerprint(fixed),
                positive=runs["positive"],
                adverse=runs["adverse"],
                swap=runs.get("swap"),
            )
        base = stage["sources"][name]
        records[name] = db.save(
            dict(
                schema="controls/3",
                baseline=fingerprint(db.load(base, "snapshot/1")["files"]),
                receipts=dict(arm=a, scale=s, reference=base, checks=checks),
                killed=len(checks),
                runnable=len(checks),
                impact=impact,
            )
        )
    return records


def mutations(db, i, a, files, logs):
    require(len(logs) == i + 1, "fault count")
    for record, (label, sites), seq in zip(
        logs, FAULTS[: i + 1], challenges(i), strict=True
    ):
        p, old, new = sites[ARMS.index(a)]
        k = "internal/" + p + ".go"
        raw = db.read(files[k])
        require(
            record["fault"] == label
            and record["site"] == k
            and record["original"] == files[k]
            and record["mutated"] == identity(raw.replace(old.encode(), new.encode()))
            and raw.count(old.encode()) == 1,
            "mutant source",
        )
        answers = trace(i, {}, seq)
        first = record["first"]
        require(
            record["commands"] == seq
            and record["clean"] == fingerprint(answers) != record["adverse"]
            and first["index"] == record["differences"][0]
            and first["expected"] == answers[first["index"]] != first["observed"],
            "mutant witness",
        )


def qualify(db, ref, records, support):
    stage = db.load(ref, "inputs/3")
    keys = {s + "/" + a for s in SCALES for a in ARMS}
    require(stage["sources"].keys() == records.keys() == keys, "population")
    for digest in support.values():
        db.read(digest)
    ctl = controls(db, ref, stage, support)
    reserved = verify_inputs(db, {**stage, "controls": ctl})
    proof = {
        k: json.loads(db.read(support[k + ".json"]))
        for k in ("persistence", "recovery", "independent-a", "independent-b")
    }
    ledger = proof["independent-a"] | proof["independent-b"]
    measured = []
    tiers = []
    for i, s in enumerate(SCALES):
        rows = [json.loads(x) for x in db.read(support[s + ".jsonl"]).splitlines()]
        equal = set()
        for a in ARMS:
            name = s + "/" + a
            rec = records[name]
            review, check, exercise = [
                db.load(rec[k], schema)
                for k, schema in [
                    ("review", "review/3.1"),
                    ("check", "qualification/3.1"),
                    ("exercise", "rehearsal/3"),
                ]
            ]
            inv = review["inventory"]
            graph = graph_metrics(inv["topology"], a)
            expected_trace = mapping(i, a)
            for group in expected_trace.values():
                group["dispatch"] = {
                    op: sorted(
                        path
                        for path, entry in inv["files"].items()
                        if op in (entry.get("facts", {}).get("Operations") or [])
                    )
                    for op in group["operations"]
                }
                require(all(group["dispatch"].values()), "dispatch")
            require(
                review["trace"] == expected_trace
                and review["graph"] == graph
                and (review["scale"], review["profile"]) == (s, a),
                "profile",
            )
            info = check["tests"]
            if a == ARMS[0]:
                tiers.append(specification(i, rows, info))
                paths = json.loads(db.read(support[s + "/propagation.json"]))
                require(
                    paths.keys() == tiers[i]["links"].keys(), "intervention coverage"
                )
                for label, p in paths.items():
                    n, _, j = tiers[i]["links"][label]
                    source, target = [x.split(":")[1] for x in label.split()]
                    seq, want = rows[n]
                    pos = p["omit"]
                    require(
                        p["case"] == n
                        and p["consumer"] == j
                        and 0 <= pos < j
                        and seq[pos]["Op"] == source
                        and seq[j]["Op"] == target
                        and p["commands"] == seq[:pos] + seq[pos + 1 : j + 1]
                        and len(p["replies"]) == j
                        and p["observations"]
                        == dict.fromkeys(ARMS, fingerprint(p["replies"])),
                        "intervention binding",
                    )
                    after = p["replies"][-1]
                    require(
                        p["expected"] == want[j]["Code"] == "ok"
                        and p["observed"] == after["Code"]
                        and (
                            p["observed"] != "ok"
                            or any(
                                after["State"].get(field)
                                != want[j]["State"].get(field)
                                != want[j - 1]["State"].get(field)
                                for field in p["changed"]
                            )
                        ),
                        "unchanged consumer",
                    )
            require(
                stage["oracles"][s] == info["oracle"]
                and inv["obligations"] == tiers[i]["operations"]
                and not inv["missing"],
                "unmatched oracle",
            )
            native = [json.loads(line) for line in db.read(rec["native"]).splitlines()]
            require(
                sorted(
                    e["Test"] for e in native if e.get("Test") and e["Action"] == "pass"
                )
                == check["log"]["passed"],
                "native cases",
            )
            require(db.read(rec["coverage"]).startswith(b"mode:"), "coverage")
            pg = proof["persistence"][name]
            recovery = proof["recovery"][name]
            seq, wants = rows[
                info["controls"][["warranty", "billing", "aftercare", "integration"][i]]
            ]
            require(
                pg["legacy_control"]
                and pg["prior"]
                == proof["persistence"][SCALES[max(0, i - 1)] + "/" + a]["application"]
                and pg["requests"]
                and pg["application"] == check["log"]["win_digest"]
                and recovery["requests"] == fingerprint(seq)
                and recovery["replies"] == fingerprint(wants)
                and recovery["length"] == len(seq)
                and 0 < recovery["split"] < len(seq)
                and seq[recovery["split"] - 1]["Op"]
                == ["validate", "bill", "pick", "lease"][i],
                "durability",
            )
            equal.add(
                (
                    fingerprint(info),
                    check["log"]["wire"]["wire"],
                    fingerprint(check["log"]["windows_streams"]),
                    pg["reply"],
                    pg["requests"],
                    fingerprint(recovery),
                )
            )
            require(exercise["source"] == stage["sources"][name], "unmatched export")
            files = db.load(exercise["source"], "snapshot/1")["files"]
            logs = json.loads(db.read(rec["mutations"]))
            mutations(db, i, a, files, logs)
            control = db.load(ctl[name], "controls/3")
            item = review_run(db, review, check, exercise, control)
            prod = {k: d for k, d in inv["files"].items() if d["role"] == "production"}
            require(
                len(prod) == review["statistics"]["production_files"]
                and all(
                    d["justification"] == ledger[a][k]
                    and not d["facts"]["Generated"]
                    and (d["blocks"]["hit"] or not d["analysis"]["Functions"])
                    for k, d in prod.items()
                ),
                "fidelity",
            )
            common = [
                k
                for k in prod
                if k.split("/")[0] == "internal"
                and k.split("/")[1] in ("forms", "trade", "tables")
            ]
            item.update(
                review["statistics"],
                common_files=len(common),
                common_bytes=sum(len(db.read(files[k])) for k in common),
                longest=graph["longest"],
                fanout=graph["fanout"],
                impact=control["impact"],
                additional_mutants=len(logs),
                roles=dict(Counter(d["role"] for d in inv["files"].values())),
            )
            measured.append(item)
        require(len(equal) == 1, "profile differential")
    return dict(
        schema="qualification-set/3.1",
        inputs=ref,
        records=records,
        support=support,
        rows=measured,
        scales=tiers,
        growth=growth(tiers),
        instruments=coverage(),
        reserved=reserved,
    )


def seal(db, qa):
    q = db.save(qa)
    r = db.save(registration(db, db.load(qa["inputs"], "inputs/3"), q))
    seal = db.save(dict(schema="seal/3.1", registration=r, qualification=q))
    for kind, k in [("registration", r), ("seal", seal)]:
        db.pin(kind, k, k)
    return seal


def verify(db, ref):
    anchor = db.load(ref, "seal/3.1")
    r = anchor["registration"]
    require(
        db.lookup("seal", ref) == ref and db.lookup("registration", r) == r,
        "missing pin",
    )
    q = db.load(anchor["qualification"], "qualification-set/3.1")
    plan = db.load(r, "registration/3.1")
    stage = db.load(q["inputs"], "inputs/3")
    require(registration(db, stage, anchor["qualification"]) == plan, "registration")
    require(
        fingerprint(qualify(db, q["inputs"], q["records"], q["support"]))
        == anchor["qualification"],
        "replay",
    )
    return dict(
        seal=ref,
        registration=r,
        qualification=anchor["qualification"],
        applications=len(q["records"]),
        growth=q["growth"],
        reserved=q["reserved"],
        counts=plan["counts"],
    )
