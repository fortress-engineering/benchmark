"""Explicit module/package targeting, scope and differential sensitivity gates."""

import json
import re
from pathlib import PurePosixPath
from campaigns.archive import fingerprint
from edition2.checkpoints import require
from execution.sandbox import execute
from suite.judge import strict


def mapping(files):
    modules = {
        PurePosixPath(p).parent for p in files if PurePosixPath(p).name == "go.mod"
    }
    packages = {}
    for path in sorted(files):
        p = PurePosixPath(path)
        if p.suffix != ".go":
            continue
        parent = next((q for q in p.parents if q in modules), None)
        require(parent is not None, "no module")
        target = "./" + str(p.parent.relative_to(parent))
        packages.setdefault(str(parent), {}).setdefault(target, []).append(p.name)
    require(packages and set(packages) == set(map(str, modules)), "module coverage")
    return packages


def native(db, source, expected, seconds=180):
    packages = mapping(db.snapshot(source))
    ledger = []
    events = []
    attribution = {}
    for root, targets in packages.items():
        prefix = ["go", "-C", root]
        listing = execute(
            db,
            source,
            prefix + ["list", "-json"] + list(targets),
            seconds,
            capacity=2**24,
        )
        ledger.append(db.save(listing))
        require(
            not listing["exit"] and not listing["reason"], "package discovery failed"
        )
        decoder = json.JSONDecoder()
        raw = listing["stdout"].strip()
        observed = {}
        while raw:
            item, pos = decoder.raw_decode(raw)
            raw = raw[pos:].strip()
            path = PurePosixPath(item["Dir"]).relative_to(PurePosixPath("/src") / root)
            pkg = item["ImportPath"]
            require(pkg not in attribution, "ambiguous package identity")
            attribution[pkg] = sorted(
                str(PurePosixPath(root) / path / name)
                for group in ("TestGoFiles", "XTestGoFiles")
                for name in item.get(group, [])
            )
            observed["./" + str(path)] = sorted(
                f
                for kind in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles")
                for f in item.get(kind, [])
            )
        require(observed == targets, "skipped, excluded or unknown files")
        tests = execute(
            db,
            source,
            prefix + ["test", "-count=1", "-json"] + list(targets),
            seconds,
            capacity=2**24,
        )
        ledger.append(db.save(tests))
        require(not tests["reason"], "incomplete execution")
        events.extend(strict(line) for line in tests["stdout"].splitlines() if line)
        if tests["exit"] and not any(e.get("Action") == "fail" for e in events):
            raise ValueError("unexplained failure")
    return dict(
        source=source,
        events=events,
        receipts=ledger,
        result=events_ok(events, expected),
        mapping=packages,
        test_sources=attribution,
    )


def events_ok(events, expected):
    def keys(action):
        return {(e["Package"], e.get("Test")) for e in events if e["Action"] == action}

    tests = set(map(tuple, expected))
    return bool(
        tests
        and not keys("fail")
        and tests <= keys("run") & keys("pass")
        and not tests & keys("skip")
        and all((pkg, None) in keys("pass") for pkg, _ in tests)
    )


def qualify(
    db,
    baseline,
    candidate,
    allowed,
    required,
    new_test,
    healthy,
    faulty,
    neutral,
    fault_id,
    introduced_path,
):
    """Run records come from isolated execution. The custodian supplies the fault and clean twin."""
    before, after = db.snapshot(baseline), db.snapshot(candidate)
    changed = {p for p in before.keys() | after.keys() if before.get(p) != after.get(p)}
    require(
        changed <= set(allowed)
        and all(
            before.get(p) == after.get(p)
            for p in before
            if p.endswith(("_test.go", "go.mod", "go.work", "go.sum"))
        )
        and not any(
            PurePosixPath(p).name in {"go.mod", "go.work", "go.sum"} for p in changed
        ),
        "scope",
    )
    pkg, test = new_test
    require(
        introduced_path in changed
        and introduced_path not in before
        and introduced_path.endswith("_test.go")
        and tuple(new_test) not in set(map(tuple, required))
        and re.search(
            rb"(?m)^func\s+" + re.escape(test.split("/")[0].encode()) + rb"\s*\(",
            db.read(after[introduced_path]),
        ),
        "unattributed test",
    )
    require(
        healthy["source"] == candidate
        and healthy["result"]
        and neutral["result"]
        and fault_id
        and faulty["source"] != candidate
        and new_test not in required,
        "controls",
    )
    for result in (healthy, neutral, faulty):
        require(
            result["receipts"]
            and introduced_path in result["test_sources"].get(pkg, [])
            and db.snapshot(result["source"]).get(introduced_path)
            == after[introduced_path],
            "test changed",
        )
        require(
            all(db.read(ref) for ref in result["receipts"]), "missing native receipt"
        )
    expected = list(required) + [new_test]
    require(
        all(events_ok(r["events"], expected) for r in (healthy, neutral)),
        "clean control",
    )
    for result in (healthy, neutral, faulty):
        raw = [json.loads(db.read(ref)) for ref in result["receipts"]]
        require(
            all(r["source"] == result["source"] and not r["reason"] for r in raw),
            "source binding",
        )
        events = [
            strict(line)
            for r in raw
            if r["command"][3] == "test"
            for line in r["stdout"].splitlines()
            if line
        ]
        require(events == result["events"], "altered native events")
    actions = {
        e["Action"]
        for e in faulty["events"]
        if e["Package"] == pkg and e.get("Test") == test
    }
    require(
        not faulty["result"]
        and {"run", "fail"} <= actions
        and not actions.intersection({"pass", "skip"}),
        "insensitive",
    )
    return dict(
        scope=True,
        native=True,
        sensitive=True,
        fault=fault_id,
        evidence=fingerprint([healthy, neutral, faulty]),
    )


def outcome(
    candidate,
    functional,
    scope,
    sensitivity,
    compatibility,
    assurance,
    adherence,
    certificate,
):
    gates = dict(
        functional=functional,
        scope=scope,
        sensitivity=sensitivity,
        compatibility=compatibility,
        assurance=assurance,
    )
    return dict(
        candidate=fingerprint(candidate),
        accepted=all(x is True for x in gates.values()),
        evidence=gates,
        adherence=adherence,
        certificate=certificate,
    )
