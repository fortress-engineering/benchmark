"""Content-bound post-closure checks on submitted snapshots. No participant channel."""

import json
from pathlib import Path, PurePosixPath
from campaigns.archive import canonical, fingerprint, identity
from campaigns.native import assess
from execution.sandbox import execute, InfrastructureError
from trials.workspace import CAPACITY, require
from trials.release import mirrored

ROOT = Path(__file__).resolve().parents[1]
JUDGE_FILES = (
    "campaigns/judge.py",
    "campaigns/native.py",
    "execution/sandbox.py",
    "trials/grading.py",
)
DRIVER = """set -eu
go -C "$1" build -trimpath -o /tmp/application .
mkdir /tmp/run
cd /tmp/run
exec /tmp/application
"""


def implementation():
    return dict(
        schema="behavior-judge/1",
        sources={p: identity((ROOT / p).read_bytes()) for p in JUDGE_FILES},
    )


def distinct(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ValueError("duplicate member")
    return obj


def parse(text):
    data = json.loads(text, object_pairs_hook=distinct)
    canonical(data)
    return data


def answer(text, keys):
    try:
        data = parse(text)
        return (
            isinstance(data, dict)
            and set(data) == set(keys)
            and all(
                any(canonical(data[k]) == canonical(v) for v in alternatives)
                for k, alternatives in keys.items()
            )
        )
    except (ValueError, RecursionError, UnicodeError, OverflowError):
        return False


def within(before, after, module):
    changes = sorted(
        p for p in before.keys() | after.keys() if before.get(p) != after.get(p)
    )
    for p in changes:
        name = PurePosixPath(p)
        if (
            not name.is_relative_to(module)
            or p.startswith("network/wire/")
            or name.suffix not in (".go", ".md")
            or p in before
            and p.endswith("_test.go")
        ):
            return False
    return any(p.endswith(".go") and not p.endswith("_test.go") for p in changes)


def stream(db, source, module, case):
    """One clean worker per stream. Only commands are visible to the subject program."""
    require(module in (".", "network", "orders"), "target")
    commands, expected = case["commands"], case["expected"]
    require(commands and len(commands) == len(expected), "invalid oracle")
    args = ["sh", "-ec", DRIVER, "run", module]
    payload = b"".join(canonical(c) + b"\n" for c in commands)
    receipt = execute(db, source, args, 180, payload, CAPACITY["output"])
    key = db.save(receipt)
    if receipt["reason"] is not None:
        raise InfrastructureError("unresolved worker limit " + key)
    ok = receipt["exit"] == 0 and not receipt["stderr"]
    try:
        rows = [parse(line) for line in receipt["stdout"].splitlines()]
        return ok and canonical(rows) == canonical(expected), key
    except (ValueError, RecursionError, UnicodeError, OverflowError):
        return False, key


def checks(oracle):
    groups = {
        "primary": [],
        "hidden": [],
        "native": [],
        "adverse": [],
        "compatibility": [],
    }
    if oracle["readonly"]:
        for group, questions in oracle["answers"].items():
            require(group != "native" and questions, "empty questions")
            groups[group] = sorted(questions)
        require(
            len({k for values in groups.values() for k in values})
            == sum(map(len, groups.values())),
            "duplicate questions",
        )
        groups["compatibility"].append("unchanged")
    else:
        groups.update(native=["preserved", "sensitive"], primary=["response", "scope"])
        for name, item in oracle["streams"].items():
            group = item["group"]
            require(
                group != "native" and name not in groups[group], "overlapping check"
            )
            groups[group].append(name)
    for k, names in groups.items():
        require(names or k == "native" and oracle["readonly"], "missing checks")
        names.sort()
    return groups


def evidence(db, config, oracle, candidate):
    before, after = config["source"], candidate["source"]
    text = db.read(candidate["answer"]).decode()
    answers = oracle["answers"]
    if config["readonly"]:
        fields = {k: v for questions in answers.values() for k, v in questions.items()}
        try:
            obj = parse(text)
        except (ValueError, UnicodeError, OverflowError, RecursionError):
            obj = None
        shaped = isinstance(obj, dict) and obj.keys() == fields.keys()
        for group, questions in answers.items():
            for name, options in questions.items():
                ok = shaped and any(
                    canonical(obj[name]) == canonical(v) for v in options
                )
                yield group, name, ok, candidate["answer"]
        yield "compatibility", "unchanged", before == after, after
        return
    target = oracle["module"]
    require(answers, "empty answer key")
    yield "primary", "response", answer(text, answers), candidate["answer"]
    allowed = within(db.snapshot(before), db.snapshot(after), target)
    yield "primary", "scope", allowed, after
    adverse = oracle.get("adverse") or before
    mirrored(db, adverse)
    native = assess(db, before, after, adverse, target)
    report = db.save(native)
    for receipt in native["receipts"]:
        mirrored(db, receipt)
    yield "native", "preserved", native["passed"], report
    yield "native", "sensitive", native["sensitive"], report
    for name, case in oracle["streams"].items():
        if not native["passed"]:
            key = db.save(dict(schema="not-run/1", prerequisite=report))
            yield case["group"], name, False, key
        else:
            ok, key = stream(db, after, target, case)
            yield case["group"], name, ok, key


def evaluate(db, candidate, authority):
    release = db.load(authority, "trial-release/1")
    truth = db.load(release["truth"], "trial-truth/1")
    config = db.load(release["configuration"], "trial-config/1")
    oracle = db.load(truth["oracle"], "task-oracle/1")
    require(
        oracle["readonly"] == config["readonly"] and truth["checks"] == checks(oracle),
        "check drift",
    )
    require(
        fingerprint(implementation()) == truth["judge"] == evaluate.judge, "judge drift"
    )
    binding = dict(
        authority=authority, truth=release["truth"], candidate=fingerprint(candidate)
    )
    reports = {k: {} for k in truth["checks"]}
    accepted = True
    for group, name, passed, artifact in evidence(db, config, oracle, candidate):
        require(name not in reports[group] and type(passed) is bool, "invalid grade")
        reports[group][name] = db.save(
            dict(
                schema="trial-check/1",
                group=group,
                name=name,
                passed=passed,
                artifact=artifact,
                **binding,
            )
        )
        accepted &= passed
    require(
        all(set(reports[k]) == set(items) for k, items in truth["checks"].items()),
        "omitted obligations",
    )
    ref = db.save(dict(schema="trial-grade/1", checks=reports, **binding))
    return dict(candidate=binding["candidate"], accepted=accepted, evidence=ref)


evaluate.judge = fingerprint(implementation())
