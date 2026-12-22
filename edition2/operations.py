"""Resource, migration and evidence records from independent observers."""

from collections import Counter
from edition2.agreement import ratio
from edition2.inventory import describe
from edition2.assurance import impact, matrix, migration, CONTRACTS
from edition2.checkpoints import require


def meters(rows, expected):
    """One process-tree meter per isolated worker. Never add peaks."""
    require(
        rows
        and {r["id"] for r in rows} == set(expected)
        and len(rows) == len(expected),
        "worker population",
    )
    totals = {}
    for field in (
        "wall_ns",
        "cpu_ns",
        "peak_bytes",
        "read_bytes",
        "write_bytes",
        "installed_bytes",
        "retained_bytes",
    ):
        known = [r[field] for r in rows if r[field] is not None]
        require(all(type(n) is int and n >= 0 for n in known), "resource units")
        totals[field] = dict(
            distribution=describe(known),
            missing=len(rows) - len(known),
            value=(max(known) if field == "peak_bytes" else sum(known))
            if len(known) == len(rows)
            else None,
        )
    return totals


def workload(planned, observed, wall_ns):
    require(planned and observed.keys() <= planned.keys() and wall_ns > 0, "load")
    good = [
        k for k, v in observed.items() if v["reply"] == planned[k] and v["completed"]
    ]
    return dict(
        attempted=len(planned),
        correct=len(good),
        missing=len(planned) - len(observed),
        latency_ns=describe(observed[k]["ns"] for k in good),
        throughput=len(good) * 1e9 / wall_ns,
        complete=len(good) == len(planned),
    )


def adoption(targets, receipts):
    require(targets and receipts.keys() <= targets.keys(), "scope")
    result = {}
    for k, v in targets.items():
        result[k] = (
            migration(v["original"], v["intended"], receipts[k])
            if k in receipts
            else dict(status="missing")
        )
    supported = [k for k, v in targets.items() if v["supported"]]
    automatic = {k for k, v in result.items() if v["status"] == "automatic"}
    return dict(
        outcomes=result,
        all_targets=ratio(len(automatic), len(targets)),
        supported=ratio(len(automatic.intersection(supported)), len(supported)),
        unexpected=sorted(automatic - set(supported)),
    )


def finding_lifecycle(truth, observations):
    results = matrix(truth, observations, CONTRACTS["F14"].split())
    recurrence = {k for k, v in truth.items() if v["recurrence"]}
    return dict(
        results=results,
        recurrence=ratio(
            sum(results["cells"][k] == "passed" for k in recurrence), len(recurrence)
        ),
        silent=[
            k
            for k, v in truth.items()
            if v["active"] and observations.get(k, {}).get("state") == "fixed"
        ],
    )


def readiness(inventory, blockers, predicted, interventions):
    result = impact(inventory, predicted, blockers)
    return dict(
        **result,
        interventions=len(interventions),
        false_ready=bool(blockers and not predicted),
    )


def field(cohorts):
    result = {}
    for label, rows in cohorts.items():
        require(
            rows and all(r["consent"] and r["workload"] for r in rows),
            "consented workload required",
        )
        totals = Counter()
        for r in rows:
            for k in (
                "escapes",
                "deployments",
                "minutes",
                "contributions",
                "recovery_minutes",
                "incidents",
                "retained",
                "enrolled",
            ):
                totals[k] += r[k]
        result[label] = dict(
            raw=dict(totals),
            escape_rate=ratio(totals["escapes"], totals["deployments"]),
            retention=ratio(totals["retained"], totals["enrolled"]),
            onboarding=ratio(totals["minutes"], totals["contributions"]),
            recovery=ratio(totals["recovery_minutes"], totals["incidents"]),
        )
    return result


def measure_worker(db, source, command, seconds):
    """Pinned isolated worker. Read cgroup v2 I/O, preserving absent telemetry as unknown."""
    from execution.sandbox import execute

    # Fixed wrapper. Commands are approved vectors, never shell fragments from a subject.
    wrapper = '''"$@"
status=$?
printf '\\n#io#' >&2
cat /sys/fs/cgroup/io.stat >&2
exit "$status"'''
    result = execute(db, source, ["sh", "-c", wrapper, "meter", *command], seconds)
    values = {}
    if "#io#" in result["stderr"] and not result["reason"]:
        report = result["stderr"].rsplit("#io#", 1)[1]
        for line in report.splitlines():
            for token in line.split():
                name, _, amount = token.partition("=")
                if name in ("rbytes", "wbytes") and amount.isdigit():
                    values[name] = values.get(name, 0) + int(amount)
    return dict(
        id=db.save(result),
        wall_ns=result["wall_ms"] * 1000000,
        cpu_ns=result["cpu_ns"],
        peak_bytes=result["peak_bytes"],
        read_bytes=values.get("rbytes"),
        write_bytes=values.get("wbytes"),
        installed_bytes=None,
        retained_bytes=None,
    )
