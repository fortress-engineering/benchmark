"""Expand source definitions into complete versioned measurement contracts."""

import csv
import json
from pathlib import Path

from campaigns.archive import fingerprint, identity
from . import require, finite
from .agreement import ratio

DIMENSIONS = dict(
    C="correctness",
    R="reliability",
    D="development efficiency",
    P="architectural predictability",
    I="information efficiency",
    K="knowledge transfer",
    M="maintainability",
    S="scalability",
)
ROOT = Path(__file__).parent
STANDARD = "8c144e4f7e35c89396b451797e521a359fec6487"


def registry():
    with (ROOT / "objectives.psv").open(encoding="utf8") as f:
        rows = list(csv.DictReader(f, delimiter="|"))
    items = {}
    for row in rows:
        key = row["id"]
        rule = "-" in key
        measures = []
        for expr in row["formulas"].split(","):
            num, den = expr.lstrip("-").split("/")
            measures.append(
                dict(
                    numerator=num,
                    denominator=den,
                    unit=num + " per " + den,
                    prefer="lower" if expr.startswith("-") else "higher",
                )
            )
        primary = measures[0]
        require(
            key not in items and row["truth"] and row["guardrails"],
            "invalid definition",
        )
        dimension = DIMENSIONS[row["dimension"]]
        items[key] = dict(
            **row,
            principal=dimension,
            measures=measures,
            hypothesis=f"Under {row['challenge']}, the intervention will yield {primary['prefer']} {primary['unit']} than {row['alternative']}.",
            execution=(
                "rule"
                if rule
                else {
                    "A": "study",
                    "E": "retrospective",
                    "F": "qualification",
                    "R": "external",
                    "X": "additional",
                }[key[0]]
            ),
            historical=(
                "exploratory only" if key.startswith("E") else "new evidence required"
            ),
            formula_policy="Subtract no failed attempts. Divide only within an eligible cohort and never sum correlated proxies.",
            rule_revision=STANDARD if rule else None,
            status="unmeasured",
            owner="independent " + dimension + " reviewer",
            population="Frozen "
            + row["challenge"]
            + " opportunities by task, project, platform, arm and block",
            exclusions="Only independently inapplicable or documented invalid. Preserve exclusions and costs.",
            absent="Unknown on missing input or zero denominator. Preserve known subtotals and coverage.",
            comparison="Exact common conditions, oracle, support and population. No automatic legacy reuse.",
            inference="Census on fixed controls. Paired project then task uncertainty on sampled populations.",
            decision="Clear frozen margin against "
            + row["alternative"]
            + " and bound losses on "
            + row["guardrails"],
            risk="Selection or denominator drift. Do not infer general benefit from "
            + row["truth"]
            + " alone.",
        )
    require(len(items) == 68 and len([k for k in items if "-" in k]) == 23, "coverage")
    return dict(schema="registry/2.1", items=items)


# Only measurements with intrinsically continuous units may have fractional inputs.
CONTINUOUS = {
    "manual_minutes",
    "elapsed_seconds",
    "weighted_hops",
    "weight",
    "review_repair_minutes",
    "minutes",
    "total_minutes",
    "benefit",
    "seconds",
    "cpu_seconds",
    "impact",
    "resolved_impact",
    "absolute_error",
    "build_seconds",
    "recovery_minutes",
}
# A cost or number of interventions can exceed the number of successes.
UNBOUNDED = {
    "ARCH-DEPENDENCY-001": {"unrelated_owners"},
    "REPO-DOCS-001": {"manual_minutes"},
    "E03": {"elapsed_seconds"},
    "E04": {"input", "output", "cached", "uncached", "writes"},
    "E06": {"authored_bytes"},
    "E07": {"path_chars", "weighted_hops"},
    "A01": {"elapsed_seconds"},
    "A02": {"actions", "bytes"},
    "A03": {"review_repair_minutes"},
    "A04": {"minutes"},
    "A05": {"elapsed_seconds"},
    "A07": {"elapsed_seconds"},
    "A08": {"total_minutes"},
    "A09": {"elapsed_seconds"},
    "A10": {"benefit"},
    "F11": {"requests"},
    "F12": {"seconds", "cpu_seconds", "io_bytes", "retained_bytes"},
    "F13": {"interventions"},
    "F15": {"seconds"},
    "R01": {"absolute_error"},
    "R02": {"seconds"},
    "R03": {"critical", "access_failures", "seconds"},
    "R05": {"build_seconds"},
    "R06": {"escapes", "minutes", "recovery_minutes"},
    "X01": {"minutes"},
    "X04": {"changed", "propagated"},
}


def validate(key, item, observations):
    """Validate each opportunity before aggregation so offsetting errors cannot cancel."""
    required = {m[k] for m in item["measures"] for k in ("numerator", "denominator")}
    require(set(observations) == required, "observation coverage")
    for name, value in observations.items():
        if value is not None:
            require(
                finite(value)
                and (name in CONTINUOUS or type(value) is int)
                and (name == "benefit" or value >= 0),
                "invalid observation " + name,
            )
    if key == "E04":
        parts = [observations[n] for n in ("cached", "writes", "uncached")]
        gross = observations["input"]
        if gross is not None:
            known = sum(v for v in parts if v is not None)
            require(
                known <= gross and (None in parts or known == gross),
                "gross input partition",
            )
    for m in item["measures"]:
        num, den = m["numerator"], m["denominator"]
        if num not in UNBOUNDED.get(key, set()):
            subset(observations, num, den)
    for a, b in {
        "E05": [("classified_pairs", "valid_pairs"), ("useful", "equal")],
        "F01": [("supported", "targets"), ("supported_automatic", "automatic")],
        "F14": [("recurrences", "events")],
        "X02": [("assessed", "claims")],
    }.get(key, []):
        subset(observations, a, b)
    if None not in observations.values():
        x = observations
        if key == "F01":
            require(
                x["automatic"] - x["supported_automatic"]
                <= x["targets"] - x["supported"],
                "automatic partition",
            )
        if key == "F05":
            require(
                x["bad"] + x["good"] == x["eligible"]
                and x["false_bad"] + x["false_good"] + x["unknown"] <= x["eligible"],
                "certification partition",
            )
        if key == "X02":
            require(
                x["assessed"] + x["unknown"] == x["claims"]
                and x["accurate"] + x["stale"] <= x["assessed"],
                "claim partition",
            )


def subset(data, name, parent):
    x, y = data[name], data[parent]
    require(None in (x, y) or x <= y, name + " exceeds " + parent)


def calculate(key, observations, evidence, expected, load):
    """Audit independently fixed denominators and raw evidence handles before computing ratios."""
    item = registry()["items"][key]
    validate(key, item, observations)
    require(set(evidence) == set(observations), "evidence coverage")
    require(
        set(expected) == {m["denominator"] for m in item["measures"]}, "denominators"
    )
    for name, value in observations.items():
        if value is None:
            require(evidence[name] is None, "unexpected evidence")
            continue
        raw = load(evidence[name])
        require(identity(raw) == evidence[name], "evidence digest mismatch")
        recorded = json.loads(raw)[name]
        require(
            type(recorded) is type(value) and recorded == value, "evidence mismatch"
        )
        if name in expected:
            require(
                type(expected[name]) is type(value) and expected[name] == value,
                "population drift",
            )
    result = {}
    for m in item["measures"]:
        x, y = (observations[m[k]] for k in ("numerator", "denominator"))
        result[m["unit"]] = ratio(x, y) if None not in (x, y) else None
    return dict(
        schema="measurement/2",
        definition=fingerprint(item),
        raw=observations,
        evidence=evidence,
        values=result,
    )


if __name__ == "__main__":
    print(json.dumps(registry(), indent=2))
