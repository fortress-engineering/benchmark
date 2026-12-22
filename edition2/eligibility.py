"""Independent rule amendment, operational and adoption guards."""

from pathlib import Path
import json

from campaigns.archive import fingerprint
from edition2.agreement import ratio
from edition2.checkpoints import require
from edition2.registry import amendments


def reconcile(register, manifest):
    """Reject both a silent reduction and an unnoticed extension of the rule scope."""
    frozen = json.loads(Path(__file__).with_name("draft5.json").read_bytes())
    delta = amendments(frozen, manifest)
    keys = set(register["items"])
    change = {k: v for k, v in delta["changes"].items() if v != "unchanged"}
    missing = set(manifest["rules"]) - keys
    return dict(
        previous=delta["previous"],
        current=delta["current"],
        actions=change,
        missing=sorted(missing),
        eligible=not change
        and not missing
        and frozen["edition"] == manifest["edition"]
        and delta["previous"] == delta["current"],
    )


def compatible(prior, target, continuity):
    """Compare at cell granularity, treating service continuity separately from a model name."""
    require(
        prior["schema"] == target["schema"] == "series/2"
        and all(a["cells"] and a["common"] for a in (prior, target)),
        "series schema",
    )
    require(
        continuity["series"] == fingerprint(prior)
        and continuity["target"] == fingerprint(target),
        "unbound continuity",
    )
    reasons = []
    if prior["common"] != target["common"]:
        reasons.append("conditions")
    if not (
        continuity["verified"] is True
        and continuity["evidence"]
        and continuity["checked"] <= target["date"] <= continuity["expires"]
    ):
        reasons.append("service")
    if prior["withdrawn"]:
        reasons.append("withdrawn")
    results = {}
    for cell, definition in target["cells"].items():
        problems = list(reasons)
        before = prior["cells"].get(cell)
        if not before or before["definition"] != definition["definition"]:
            problems.append("changed cell")
        elif (
            before["assigned"] != before["valid"]
            or before["incident"]
            or not before["valid"]
        ):
            problems.append("population")
        if cell in continuity["exposed"]:
            problems.append("exposed")
        results[cell] = dict(eligible=not problems, reasons=problems)
    return results


def proxy_gain(training, holdout):
    """Out-of-sample incremental mean absolute error vs a frozen simpler predictor."""
    require(
        training and holdout and not set(training).intersection(holdout),
        "leaked project",
    )
    deltas = {}
    for key, row in holdout.items():
        actual = row["actual"]
        if None in (actual, row["simple"], row["extended"]):
            deltas[key] = None
        else:
            deltas[key] = abs(actual - row["simple"]) - abs(actual - row["extended"])
    return dict(
        projects=deltas,
        mean=ratio(sum(deltas.values()), len(deltas))
        if None not in deltas.values()
        else None,
    )


def installation(before, after, removed, approved, artifact, expected, receipt):
    """Qualification on externally captured manifests. Include changed user artifacts."""
    require(
        before and after and artifact and expected and receipt["host_clean"] is True,
        "unqualified installation",
    )
    pre = {p: r["digest"] for p, r in before.items()}
    current = {p: r["digest"] for p, r in after.items()}
    remaining = {p: r["digest"] for p, r in removed.items()}

    def diff(a, b):
        return sorted(p for p in set(a) | set(b) if a.get(p) != b.get(p))

    changed = diff(pre, current)
    residue = diff(pre, remaining)
    unexpected = sorted(set(changed) - set(approved))
    ready = receipt["first_verified_ns"]
    verified = (
        artifact == expected
        and ready is not None
        and ready >= 0
        and receipt["workflow"] is True
    )
    return dict(
        approved=verified
        and not unexpected
        and not residue
        and not receipt["privilege_surprise"]
        and receipt["upgrade"] is True
        and receipt["removal"] is True,
        installed_bytes=sum(after[p]["size"] for p in changed if p in after),
        first_verified_ns=ready,
        retained_bytes=sum(removed[p]["size"] for p in residue if p in removed),
        unexpected=unexpected,
        residue=residue,
    )


def operational_schedule(states, repetitions, seed):
    """Independently randomized order within matched cold/warm repetitions."""
    import random

    rng = random.Random(seed)
    rows = []
    require(
        repetitions >= 2 and states and len(set(states)) == len(states),
        "operation sample",
    )
    for i in range(repetitions):
        for state in rng.sample(list(states), len(states)):
            order = ["cold", "resident", "overlay", "applied"]
            shift = (i + seed) % len(order)
            for mode in order[shift:] + order[:shift]:
                rows.append(dict(state=state, mode=mode, repeat=i))
    return rows
