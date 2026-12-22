"""Externally observed product trials. Centralized challenge and capability contracts."""

from collections import Counter
from itertools import product
from campaigns.archive import fingerprint
from edition2.agreement import ratio
from edition2.assurance import matrix, CONTRACTS, snapshot, progress
from edition2.checkpoints import require

MUTATIONS = (
    "implementation",
    "declaration",
    "selector",
    "dependency",
    "environment",
    "generated",
    "relocate_edit",
    "merge_parent",
    "authority",
    "waiver",
    "ignored",
    "proof",
)
MODES = ("cold", "resident", "overlay", "applied")
SURFACES = ("human_cli", "structured_cli", "mcp", "editor")
OPERATIONS = ("audit", "test", "format", "plan")
CONDITIONS = ("ordinary", "wrong_scope", "interrupted", "restricted")
CORPUS = ("license-index", "strling", "unfamiliar")


def operations(surfaces=SURFACES):
    return ["/".join(cell) for cell in product(surfaces, OPERATIONS, CONDITIONS)]


def capability_matrix(technologies, variants):
    require(
        technologies and all(len(t) == 4 for t in technologies),
        "language/version/platform/interface",
    )
    return [fingerprint([list(t), v]) for t, v in product(technologies, variants)]


def pillar_trials(baseline, changes, forecasts, observed):
    require(
        set(changes) == set(forecasts) == set(observed) == set(MUTATIONS),
        "incomplete challenge matrix",
    )
    results = {}
    for key, truth in changes.items():
        prediction = forecasts[key]
        require(
            prediction["mutation"] == key and truth["state"] != baseline["state"],
            "mutation identity",
        )
        impact = progress(baseline, prediction, truth)
        evidence = snapshot(truth, observed[key])
        results[key] = dict(
            progress=impact,
            snapshot=evidence,
            blocked=impact["blocked"] or evidence["blocked"],
        )
    return results


def corpus(entries):
    """Immutable user-approved external exports only. No automatic fetch or migration."""
    require(set(entries) == set(CORPUS), "case set")
    for name, row in entries.items():
        require(
            all(
                row.get(k)
                for k in (
                    "license",
                    "source",
                    "history",
                    "toolchain",
                    "consumers",
                    "oracle",
                    "revision",
                    "inventory",
                    "scope",
                    "workloads",
                )
            ),
            "unfrozen case",
        )
        require(
            row["prior_exposure"] == (name != "unfamiliar"),
            "familiarity classification",
        )
    return fingerprint(entries)


def field_trial(key, truth, records):
    require(key in CONTRACTS, "no external contract")
    if key in ("R03", "R06"):
        require(
            all(v.get("consent") is True for v in records.values()), "missing consent"
        )
    return matrix(truth, records, CONTRACTS[key].split())


def fault_samples():
    """Finite ledger witnesses. Each family has a valid twin, mutant and unsupported variant."""
    cases = {}
    for family, bad in {
        "value": dict(balance=11),
        "state": dict(status="open"),
        "trace": dict(trace=["emit", "commit"]),
        "cross": dict(consumer=9),
        "omission": dict(trace=["commit"]),
        "retry": dict(effects=["refund", "refund"]),
        "recovery": dict(restart=0),
    }.items():
        expected = dict(
            balance=10,
            status="closed",
            trace=["commit", "emit"],
            consumer=10,
            effects=["refund"],
            restart=10,
        )
        cases[family] = dict(
            clean=expected, mutant={**expected, **bad}, unsupported=None
        )
    return cases


def rule_benefit(rows, effect, opportunities):
    """One controlled mechanism. Never inspect the rule verdict when estimating value."""
    require(
        len(rows) == len(opportunities)
        and {x["opportunity"] for x in rows} == set(opportunities),
        "missing external outcome",
    )
    changes = []
    for row in rows:
        a, b = row["control"], row["treatment"]
        require(
            a["obligations"] == b["obligations"]
            and a["work"] == b["work"]
            and a["oracle"] == b["oracle"]
            and a["truth_author"] != a["author"]
            and b["truth_author"] != b["author"],
            "self scoring or unmatched work",
        )
        changes.append(
            dict(
                opportunity=row["opportunity"],
                delta=b[effect] - a[effect]
                if None not in (a[effect], b[effect])
                else None,
                control=a["accepted"],
                treatment=b["accepted"],
                critical=a["critical"] or b["critical"],
            )
        )
    return changes


def finite_refunds(limit=8):
    """Independent input -> (subtotal, net, recorded refund) for forward and reverse work."""
    require(1 <= limit <= 100, "bounded oracle")
    rows = {}
    for count, price, rebate in product(
        range(1, limit + 1), range(1, limit + 1), range(3)
    ):
        gross = count * price
        net = max(0, gross - rebate)
        rows[f"{count}/{price}/{rebate}"] = [gross, net, net]
    return rows


def trace_repair(truth, observed, answer):
    """Reported cause must name an actual earliest mismatch, not merely a plausible value."""
    require(truth.keys() == observed.keys(), "different domain")
    failures = {
        k: next(
            i
            for i, (x, y) in enumerate(zip(truth[k], observed[k], strict=True))
            if x != y
        )
        for k in truth
        if truth[k] != observed[k]
    }
    witness = answer["witness"]
    return dict(
        reproduced=witness in failures,
        localized=witness in failures and failures[witness] == answer["first"],
        downstream=set(answer["affected"]) == set(failures),
        repaired=answer["after"] == truth,
        recorded=answer["recorded"] == witness,
    )


def decision_trial(contract, observations):
    """Holdout subject keys stay private. Require the full prespecified decision panel."""
    require(set(contract) == set(observations), "missing opportunity")
    result = Counter()
    for k, truth in contract.items():
        observation = observations[k]
        require(observation["stamp"] < observation["first_edit"], "late answer")
        result["eligible"] += 1
        result["correct"] += observation["prediction"] in truth["alternatives"]
        result["unanswered"] += observation["prediction"] is None
        result["wrong_edit"] += observation["edit"] not in truth["sites"]
    return dict(result, accuracy=ratio(result["correct"], result["eligible"]))
