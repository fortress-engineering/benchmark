"""External, finite truth fixtures. They test instruments, never certify a product."""

from collections import Counter, defaultdict
from itertools import product
from campaigns.archive import fingerprint
from . import require, finite
from .agreement import ratio

# Minimal discriminating witnesses. The key labels are separate from observations.
RULES = {
    "STD-ID-001": ("authored_id", "SALE-ITEM-3", "Sale--3"),
    "ARCH-DEPENDENCY-001": ("required_edges", ["a>b", "b>c"], ["a>b", "b>a"]),
    "ARCH-REALIZATION-001": ("calls_allowed_a_b", ["a>b"], ["a>alias_c"]),
    "ARCH-SEMANTIC-001": ("module_read_only", ["read"], ["read", "helper.write"]),
    "BEHAVIOR-FLOW-001": (
        "flow",
        ["trigger", "branch", "exit"],
        ["trigger", "trigger", "dead"],
    ),
    "BEHAVIOR-REALIZATION-001": (
        "intended_then_post",
        ["approve", "post"],
        ["approve", "reject"],
    ),
    "BEHAVIOR-BYPASS-001": (
        "required_guard",
        ["start", "guard", "save"],
        ["start", "save"],
    ),
    "PROGRAM-DOMAIN-001": ("nonnegative_return", 0, -1),
    "PROGRAM-STATE-001": ("alias_trace", ["open", "alias.use"], ["close", "alias.use"]),
    "PROGRAM-EFFECT-001": ("allowed_local", ["local"], ["helper.send"]),
    "PROGRAM-INFOFLOW-001": (
        "restricted",
        ["label", "release", "public"],
        ["label", "public"],
    ),
    "PROGRAM-ENVIRONMENT-001": ("timeout", ["refuse", "return"], ["crash"]),
    "PROGRAM-RETRY-001": ("effects_after_two_deliveries", ["a"], ["a", "a"]),
    "PROGRAM-RECOVERY-001": ("acknowledged_after_restart", ["a"], []),
    "ARCH-OWNERSHIP-001": ("territory", ["a"], ["a", "b"]),
    "TEST-TRACEABILITY-001": ("mandatory_markers", ["R1"], ["R1", "R1"]),
    "TEST-BOUNDARY-001": ("local_feature_tests", "sales/testing", "central/testing"),
    "REPO-MODULE-001": ("direct_child", "sales_data", "_sales"),
    "REPO-DOCS-001": ("code_only_companion", "_docs/code.md", "_docs/code_guide.md"),
    "REPO-REFERENCE-001": ("stable_provider_available", "SALES-1", "../../sales"),
    "SOURCE-PROFILE-001": ("unsupported_syntax_claim", "unassessed", "supported"),
    "SOURCE-ARTIFACT-001": ("unrelated_authorities", ["stock"], ["stock", "payroll"]),
    "CONTRACT-COHERENCY-001": ("consumer_v1", "provider_v1", "provider_v2"),
}


def fixtures():
    entries = {}
    for key, (field, good, bad) in RULES.items():
        for variant, truth, witness in [
            ("positive", "PASS", good),
            ("adverse", "FAIL", bad),
            ("ambiguous", "UNKNOWN", None),
            ("unsupported", "UNSUPPORTED", good),
            ("excluded", "NA", None),
        ]:
            case = dict(
                rule=key,
                field=field,
                witness=witness,
                support="outside"
                if variant == "unsupported"
                else "excluded"
                if truth == "NA"
                else "inside",
            )
            entries[fingerprint(case)] = dict(case=case, truth=truth, variant=variant)
    return entries


def detector(cases, reports):
    require(set(reports) <= set(cases), "unregistered evidence")
    groups = {}
    for key, item in cases.items():
        truth = item["truth"]
        actual = reports.get(key, "MISSING")
        require(
            actual in {"PASS", "FAIL", "UNKNOWN", "UNSUPPORTED", "NA", "MISSING"},
            "unknown verdict",
        )
        group = groups.setdefault(item["case"]["rule"], Counter())
        group[truth + "->" + actual] += 1
        group["planned"] += 1
        group["missing"] += actual == "MISSING"
        if truth == "NA":
            group["excluded"] += 1
            continue
        group["eligible"] += 1
        group["bad"] += truth == "FAIL"
        group["good"] += truth == "PASS"
        group["unknown"] += actual in ("UNKNOWN", "UNSUPPORTED")
        group["decisive"] += actual in ("PASS", "FAIL")
        group["false_good"] += truth == "FAIL" and actual == "PASS"
        group["false_bad"] += truth == "PASS" and actual == "FAIL"
        group["overclaim"] += truth in ("UNKNOWN", "UNSUPPORTED") and actual in (
            "PASS",
            "FAIL",
        )
    return {
        k: dict(
            matrix=dict(g),
            false_favorable=ratio(g["false_good"], g["bad"]),
            false_adverse=ratio(g["false_bad"], g["good"]),
            coverage=ratio(g["decisive"], g["eligible"]),
            blocked=bool(g["false_good"] or g["overclaim"] or g["missing"]),
        )
        for k, g in groups.items()
    }


def impact(universe, predicted, actual):
    u, p, a = map(set, (universe, predicted, actual))
    require(p | a <= u, "out of scope")
    return dict(
        hit=sorted(p & a),
        missed=sorted(a - p),
        unnecessary=sorted(p - a),
        true_negative=sorted(u - p - a),
        precision=ratio(len(p & a), len(p)),
        recall=ratio(len(p & a), len(a)),
    )


def progress(before, forecast, after):
    require(
        forecast["baseline"] == fingerprint(before)
        and forecast["parents"] == before["parents"]
        and before["sequence"] < forecast["sequence"] < after["sequence"]
        and all(forecast["reasons"].values()),
        "unbound or late prediction",
    )
    universe = before["checks"].keys() | after["checks"].keys()
    actual = {k for k in universe if before["checks"].get(k) != after["checks"].get(k)}
    for field in ("bindings", "authority"):
        if field in before or field in after:
            require(
                set(before[field]) <= universe and set(after[field]) <= universe,
                "unbound approval",
            )
            actual |= {
                k for k in universe if before[field].get(k) != after[field].get(k)
            }
    result = impact(universe, forecast["reasons"], actual)
    stale = sorted(actual.intersection(after["retained_approvals"]))
    return dict(
        **result,
        stale=stale,
        blocked=bool(stale),
        unexplained=[k for k in sorted(actual) if not after["reasons"].get(k)],
    )


def snapshot(truth, observations):
    modes = {"cold", "resident", "overlay", "applied"}
    require(set(observations) == modes and truth["checks"], "query population")
    mismatches = []
    unsafe = []
    for mode, row in observations.items():
        require(
            finite(row["meters"]["wall_ns"]) and row["meters"]["wall_ns"] >= 0,
            "wall counter",
        )
        if any(
            fingerprint(row[k]) != fingerprint(truth[k])
            for k in ("state", "checks", "bindings", "coverage")
        ):
            mismatches.append(mode)
            if any(
                x == "PASS"
                and (
                    truth["checks"].get(k) != "PASS"
                    or row["bindings"].get(k) != truth["bindings"].get(k)
                    or row["state"] != truth["state"]
                    or row["coverage"] != truth["coverage"]
                )
                for k, x in row["checks"].items()
            ):
                unsafe.append(mode)
    return dict(
        differences=sorted(mismatches),
        unsafe=sorted(unsafe),
        blocked=bool(mismatches),
        resources={k: v["meters"] for k, v in observations.items()},
        speedup={
            k: ratio(observations["cold"]["meters"]["wall_ns"], v["meters"]["wall_ns"])
            for k, v in observations.items()
        }
        if not mismatches
        else None,
    )


def migration(original, intended, result):
    """Compare complete maps of relative location to byte digest, including data."""
    files = result["files"]

    def delta(a, b):
        return {k for k in a.keys() | b.keys() if a.get(k) != b.get(k)}

    planned = delta(original, intended)
    actual = delta(original, files)
    unauthorized = (actual | set(result["writes"])) - planned
    lost = {k for k in original if k not in files and k in intended}
    compatible = all(
        result["consumers"].get(k) is True
        for k in ("old_old", "new_old", "old_new", "new_new")
    )
    intact = (
        files == intended
        and compatible
        and result["journal"]
        and result["owned"] is True
        and not result["refused"]
        and result["rerun"] == files
    )
    require(
        type(result["refused"]) is bool
        and type(result["interventions"]) is int
        and result["interventions"] >= 0,
        "migration disposition",
    )
    if unauthorized or lost:
        status = "unsafe"
    elif not actual and result["refused"] and not result["writes"]:
        status = "refusal"
    elif not intact or set(result["plan"]) != planned:
        status = "partial"
    else:
        status = "assisted" if result["interventions"] else "automatic"
    return dict(
        status=status,
        unapproved=sorted(unauthorized),
        lost=sorted(lost),
        omitted=sorted(planned - actual),
        compatible=compatible,
        blocked=status == "unsafe",
    )


def interruptions(stages, original, intended, records):
    cases = set(product(stages, ("before", "after"), (False, True)))
    require(cases and set(records) == cases, "missing durable boundary")
    outcomes = {}
    for point, (image, external, status, rerun) in records.items():
        require(
            bool(external) == point[-1] and type(point[-1]) is bool,
            "missing conflict injection",
        )
        valid = {"rollback": original, "resume": intended}
        if external:
            valid["conflict"] = original
        outcomes[str(point)] = (
            status in valid
            and image == {**valid[status], **external}
            and rerun == image
        )
    return dict(
        points=outcomes, safe=sum(outcomes.values()), blocked=not all(outcomes.values())
    )


def diagnose(traces, predicted, proposals, observed, bounded=True):
    """External replay maps input IDs to ordered checkpoint values and terminal output."""
    require(traces and set(predicted) <= set(traces), "unregistered trace")
    possible = {x for x, path in traces.items() if path[-1] == observed}
    proposed = set(proposals)
    return dict(
        exact=sum(predicted.get(k) == v[:-1] for k, v in traces.items()),
        decidable=len(traces),
        feasible=sorted(proposed & possible),
        infeasible=sorted(proposed - possible),
        precision=ratio(len(proposed & possible), len(proposed)),
        recall=ratio(len(proposed & possible), len(possible)) if bounded else None,
        recorded=None,
    )


def histories(planned, observed, consumers):
    require(observed.keys() <= planned.keys(), "unknown history")
    results = {}
    for history, steps in planned.items():
        previous = steps[0]["start"]
        observations = observed.get(history, [])
        require(len(observations) <= len(steps), "extra changes")
        failures = []
        for i, (key, row) in enumerate(zip(steps, observations)):
            require(
                all(finite(row[k]) and row[k] >= 0 for k in ("minutes", "recovery"))
                and row["end"],
                "invalid history",
            )
            if (
                previous != row["start"]
                or row["accepted"] is not True
                or row["journal"] != key["journal"]
                or set(row["consumers"]) != set(consumers)
                or not all(v is True for v in row["consumers"].values())
                or row["task"] != key["task"]
            ):
                failures.append(i)
            previous = row["end"]
        results[history] = dict(
            intact=len(observations) == len(steps) and not failures,
            failures=failures,
            missing=len(steps) - len(observations),
            minutes=sum(r["minutes"] + r["recovery"] for r in observations),
        )
    return results


def matrix(truth, receipts, fields):
    """Closed native, language, install, interface, data and later product cells."""
    require(truth and fields and set(receipts) <= set(truth), "invalid population")
    results = {}
    for key, expected in truth.items():
        actual = receipts.get(key)
        if expected is None:
            results[key] = "inapplicable"
        elif not actual:
            results[key] = "missing"
        elif not actual.get("evidence") or any(k not in actual for k in fields):
            results[key] = "unknown"
        else:
            results[key] = (
                "passed"
                if all(
                    fingerprint(actual[k]) == fingerprint(expected[k]) for k in fields
                )
                else "failed"
            )
    return dict(
        cells=results,
        counts=dict(Counter(results.values())),
        complete="passed" in results.values()
        and set(results.values()) <= {"inapplicable", "passed"},
    )


CONTRACTS = {
    "F07": "language version platform boundary native interoperability semantics",
    "F08": "records provenance regenerated classification stale executable",
    "F09": "operation authority state verdict scope effects progress cancellation writes",
    "F10": "reader digest interpretation refusal origin",
    "F11": "old_journal result rollback retry bytes events",
    "F12": "state proof coverage",
    "F14": "incident authority suppression recurrence waiver",
    "F15": "platform artifact installed upgrade removed residual privilege",
    "R01": "impact effort deadline severity routing",
    "R02": "ancestry selected tree deployed rollback edits",
    "R03": "consent experience accessibility unaided errors",
    "R04": "no_op intended bytes comments revision trace refusal",
    "R05": "language version abi bootstrap packages compiler tests diagnostics",
    "R06": "consent workload rollout releases incidents cohorts",
}


def mutations(truth, evidence):
    require(set(evidence) <= set(truth), "unknown mutation")
    result = defaultdict(Counter)
    for k, (family, category) in truth.items():
        row = evidence.get(k)
        group = result[family]
        if category != "runnable":
            group[category] += 1
        elif (
            row is None
            or row["fault"] != k
            or row["clean"] is not True
            or not row["executed"]
        ):
            group["unresolved"] += 1
        else:
            group["killed" if row["sensitive"] else "survived"] += 1
    return {
        k: dict(counts=dict(v), rate=ratio(v["killed"], v["killed"] + v["survived"]))
        for k, v in result.items()
    }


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
