"""Offline repair sensitivity against the original, known defective preimages."""

import json
from concurrent.futures import ThreadPoolExecutor

from campaigns.archive import Archive
from edition2.checkpoints import require
from execution.sandbox import execute
from suite.judge import strict


def events(raw):
    results = {}
    for line in raw["stdout"].splitlines():
        event = strict(line)
        if event.get("Test"):
            key = event["Package"] + "::" + event["Test"]
            results.setdefault(key, []).append(event["Action"])
    return results


def repair(db, derived, row):
    candidate = row["candidates"][-1]
    before = db.snapshot(row["baseline"])
    after = db.snapshot(candidate["source"])
    added = {
        p: k for p, k in after.items() if p.endswith("_test.go") and p not in before
    }
    require(added, "no new test")
    for key in list(before.values()) + list(added.values()):
        derived.put(db.read(key))
    frozen = derived.save(dict(schema="snapshot/1", files={**before, **added}))
    verdict = db.load(candidate["evidence"], "judgment/1")
    passed = events(json.loads(db.read(verdict["observations"]["native"]["evidence"])))
    probe = execute(
        derived,
        frozen,
        ["go", "test", "-json", "-count=1", "./..."],
        180,
        capacity=2097152,
    )
    failed = events(probe)
    names = [
        k
        for k in passed
        if "run" in passed[k]
        and "pass" in passed[k]
        and any(
            ("func " + k.split("::")[1].split("/")[0] + "(") in db.read(ref).decode()
            for ref in added.values()
        )
    ]
    killed = [k for k in names if {"run", "fail"} <= set(failed.get(k, []))]
    status = (
        "unresolved"
        if probe["reason"] or not names
        else "detected"
        if killed and probe["exit"]
        else "survived"
        if probe["exit"] == 0 and all("pass" in failed.get(k, []) for k in names)
        else "unresolved"
    )
    return dict(
        run=row["id"],
        profile=row["profile"],
        tests=names,
        detected=killed,
        status=status,
        before=frozen,
        after=candidate["source"],
        receipt=derived.save(probe),
    )


def analyze(db, derived, key):
    study = derived.load(key, "retrospective/2.1")
    repairs = [
        r
        for r in study["series"]["original"]["rows"]
        if r["task"] == "diagnostics" and r["accepted"]
    ]
    with ThreadPoolExecutor(2) as pool:
        reports = list(pool.map(lambda r: repair(db, derived, r), repairs))
    return derived.save(
        dict(schema="repair-replay/2", population=study["population"], reports=reports)
    )


if __name__ == "__main__":
    import sys

    print(analyze(Archive(sys.argv[1]), Archive(sys.argv[2]), sys.argv[3]))
