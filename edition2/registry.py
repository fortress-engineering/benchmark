"""Expand source definitions into complete versioned measurement contracts."""

import csv
import json
import math
from pathlib import Path

from campaigns.archive import fingerprint, identity
from edition2.checkpoints import require
from edition2.agreement import ratio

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


def calculate(key, observations, evidence, expected, load):
    """Audit independently fixed denominators and raw evidence handles before computing ratios."""
    item = registry()["items"][key]
    required = {m[k] for m in item["measures"] for k in ("numerator", "denominator")}
    require(set(observations) == required == set(evidence), "observation coverage")
    require(
        set(expected) == {m["denominator"] for m in item["measures"]}, "denominators"
    )
    for name, value in observations.items():
        if value is None:
            require(evidence[name] is None, "unexpected evidence")
            continue
        require(
            type(value) in (int, float)
            and math.isfinite(value)
            and (name == "benefit" or value >= 0),
            "invalid observation",
        )
        raw = load(evidence[name])
        require(
            identity(raw) == evidence[name] and json.loads(raw)[name] == value,
            "evidence mismatch",
        )
        if name in expected:
            require(expected[name] == value, "population drift")
    if key == "E04" and None not in observations.values():
        require(
            observations["input"]
            == observations["cached"]
            + observations["writes"]
            + observations["uncached"],
            "gross input partition",
        )
    result = {}
    for m in item["measures"]:
        x, y = (observations[m[k]] for k in ("numerator", "denominator"))
        if (
            ("-" in key and key not in {"ARCH-DEPENDENCY-001", "REPO-DOCS-001"})
            or (key, m["numerator"])
            in {
                ("A01", "first_owner"),
                ("A02", "correct"),
                ("A04", "intact"),
                ("A05", "accepted"),
                ("A06", "unchanged_callers"),
                ("A07", "accepted"),
                ("A09", "first_target"),
                ("F11", "compatible"),
                ("F13", "found"),
                ("F15", "correct"),
                ("R01", "resolved_impact"),
                ("R03", "unaided"),
                ("R05", "passed"),
                ("R05", "packaged"),
                ("R06", "retained"),
            }
            or key
            in {
                "R04",
                "E01",
                "E02",
                "E05",
                "E08",
                "E09",
                "E10",
                "F01",
                "F02",
                "F03",
                "F04",
                "F05",
                "F06",
                "F07",
                "F08",
                "F09",
                "F10",
                "F14",
                "X02",
                "X03",
            }
        ) and None not in (x, y):
            require(x <= y, "subset exceeds its denominator")
        result[m["unit"]] = ratio(x, y) if None not in (x, y) else None
    return dict(
        schema="measurement/2",
        definition=fingerprint(item),
        raw=observations,
        evidence=evidence,
        values=result,
    )


def standard(root, manifest):
    base = Path(root).resolve()
    source = json.loads((base / manifest).read_bytes())
    rules = {}
    for path in source["rules"]:
        target = (base / path).resolve()
        require(target.is_relative_to(base), "foreign source")
        rule = json.loads(target.read_bytes())
        require(rule["id"] not in rules and rule["statement"], "ambiguous rule")
        rules[rule["id"]] = dict(source=path, digest=fingerprint(rule))
    return dict(edition=source["edition"], manifest=fingerprint(source), rules=rules)


def amendments(old, new):
    return dict(
        previous=fingerprint(old),
        current=fingerprint(new),
        changes={
            k: (
                "added"
                if k not in old["rules"]
                else "retired"
                if k not in new["rules"]
                else "requalify"
                if old["rules"][k] != new["rules"][k]
                else "unchanged"
            )
            for k in sorted(old["rules"].keys() | new["rules"].keys())
        },
    )


if __name__ == "__main__":
    print(json.dumps(registry(), indent=2))
