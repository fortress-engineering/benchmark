"""Edition 2 contracts applied to the third series. No ranking, imputation or live data."""

from collections import Counter
from itertools import combinations
from statistics import median, variance

from campaigns.archive import fingerprint
from edition2.agreement import convergence
from edition2.checkpoints import require
from edition2.inference import crossings, curve, paired, wilson
from edition2.integrity import evidence_summary, receipt
from edition2.registry import calculate, registry
from edition3.campaign import TASKS
from edition3.exports import ARMS, SCALES

# A contract is preserved even when no applicable observation exists at this release.
CHANNELS = {
    "E01": "session",
    "E02": "session",
    "E03": "session",
    "E04": "session",
    "E05": "double coding",
    "E06": "census",
    "E07": "census",
    "E08": "session",
    "E09": "mutation",
    "E10": "change review",
    "A01": "transfer",
    "A02": "comprehension",
    "A03": "separate blind correction study",
    "A04": "maintenance",
    "A05": "session",
    "A06": "replacement",
    "A07": "separate assistance study",
    "A08": "separate adoption study",
    "A09": "native commands",
    "A10": "separate intervention study",
    "X01": "handoff",
    "X02": "documentation audit",
    "X03": "prediction",
    "X04": "change review",
}


def coverage():
    defs = registry()["items"]
    return {
        k: dict(
            definition=fingerprint(d),
            scales=list(SCALES),
            channel=CHANNELS.get(
                k,
                "excluded Standard contrast"
                if "-" in k
                else "external product or field research",
            ),
            unit=d["formulas"],
        )
        for k, d in defs.items()
    }


def metric(db, item, values, source):
    spec = registry()["items"][item]
    require(db.read(source), "measurement source")
    keys = {
        k: db.save({"source": source, k: v}) if v is not None else None
        for k, v in values.items()
    }
    totals = {m["denominator"]: values[m["denominator"]] for m in spec["measures"]}
    return calculate(item, values, keys, totals, db.read)


def describe(data):
    return dict(
        n=len(data),
        median=median(data) if data else None,
        span=[min(data), max(data)] if data else None,
        variance=variance(data) if len(data) > 1 else None,
        values=data,
    )


def study_cell(db, observations, *, synthetic=False):
    # Retain infrastructure consumption outside the valid denominator.
    require(
        observations
        and len({r["evaluation"] for r in observations}) == len(observations),
        "duplicate or empty",
    )
    require(len({r["cell"] for r in observations}) == 1, "mixed cells")
    valid = []
    lost = 0
    overhead = 0
    threads = set()
    registrations = set()
    slots = set()
    all_sessions = []
    for r in observations:
        v = db.load(r["evaluation"], "evaluation/2")
        s = db.load(v["receipt"], "session/2")
        require(receipt(db, s, v, TASKS[r["task"]]), "mismatched telemetry")
        all_sessions.append(s)
        require(
            v["valid"] == (not s["invalid"])
            and v["accepted"]
            == bool(v["valid"] and v["judgments"] and v["judgments"][-1]["accepted"]),
            "altered disposition",
        )
        require(
            bool(s["authority"]) != synthetic
            and bool(s["metadata"].get("synthetic")) == synthetic,
            "mixed synthetic and scored sessions",
        )
        if s["authority"]:
            plan = db.load(s["authority"], "release/3")
            require(
                plan["slot"][:3] == r["cell"].split("/")
                and plan["slot"][2] == r["task"]
                and db.lookup("receipt", s["authority"]) == r["evaluation"],
                "mixed release",
            )
            registrations.add(plan["registration"])
            require(
                len(registrations) == 1 and plan["index"] not in slots,
                "mixed registrations or duplicate slot",
            )
            slots.add(plan["index"])
            thread = s["metadata"].get("thread")
            require(
                (thread or not v["valid"]) and (not thread or thread not in threads),
                "reused session",
            )
            if thread:
                threads.add(thread)
        if v["valid"]:
            valid.append((v, s))
            lost += int(v["lost"])
        else:
            overhead += sum(s["components_ns"].values())
    n = len(valid)
    total = sum(int(v["accepted"]) for v, s in valid)
    first = sum(
        int(bool(v["judgments"] and v["judgments"][0]["accepted"])) for v, s in valid
    )
    costs = [s["timing"]["elapsed_ns"] / 1e9 for _, s in valid]
    full = all(not s["incomplete"] and s["accounting"] for _, s in valid) and bool(
        valid
    )
    gross = {
        k: sum(s["accounting"][k] for _, s in valid)
        if full and all(s["accounting"].get(k) is not None for _, s in valid)
        else None
        for k in ("input", "uncached", "cached", "writes", "output")
    }
    base = dict(elapsed_seconds=sum(costs), accepted=total)
    # Loss after any correct submission and loss after a correct first attempt have distinct denominators.
    first_lost = sum(
        int(
            bool(v["judgments"] and v["judgments"][0]["accepted"] and not v["accepted"])
        )
        for v, s in valid
    )
    fields = {
        "E01": dict(accepted=total, valid=n),
        "E02": dict(first_pass=first, valid=n, lost=first_lost),
        "E03": base,
        "E04": dict(accepted=total, **gross),
        "A05": dict(valid=n, **base),
        "E08": dict(
            malformed=sum(s["timing"]["malformed"] for _, s in valid),
            completed=sum(s["timing"]["closed"] for _, s in valid),
            partial=sum(s["incomplete"] for _, s in valid),
            sessions=n,
        ),
    }
    anchor = db.save(dict(schema="analysis-input/3", rows=observations))
    return dict(
        source=anchor,
        synthetic=synthetic,
        telemetry=evidence_summary(all_sessions),
        invalid_accounting=[s["accounting"] for s in all_sessions if s["invalid"]],
        valid=n,
        invalid=len(observations) - n,
        invalid_ns=overhead,
        lost=lost,
        seconds=describe(costs),
        accepted=total,
        completion=wilson(total, n),
        metrics={k: metric(db, k, d, anchor) for k, d in fields.items()},
    )


def decisions(db, rows, vocabulary, origin):
    require(
        rows
        and len(rows) % 2 == 0
        and len({r["cell"] for r in rows}) == 1
        and all(
            r["evidence"]
            and db.read(r["evidence"])
            and r["checkpoint"] in ("first", "final")
            for r in rows
        ),
        "evidence",
    )
    result = {}
    for at in ("first", "final"):
        sample = [r for r in rows if r["checkpoint"] == at]
        require(
            len(sample) == len(rows) // 2
            and {r["id"] for r in sample} == {r["id"] for r in rows},
            "incomplete checkpoints",
        )
        report = convergence(sample, vocabulary, origin)
        c = report["cohorts"]["adherent"]
        aligned = c["classified"] * (c["classified"] - 1) // 2
        values = dict(
            equal=sum(n * (n - 1) // 2 for n in c["counts"].values()),
            classified_pairs=aligned,
            useful=report["matching_useful"],
            valid_pairs=report["pairs"],
        )
        result[at] = dict(
            report=report, metric=metric(db, "E05", values, db.save(sample))
        )
    return result


def contrasts(series):
    """Series[scale][arm] = estimate and [lower, upper]. Bounds must belong to matched differences."""
    out = []
    for a, b in combinations(ARMS, 2):
        points = {}
        diffs = []
        for i, s in enumerate(SCALES):
            left, right = series[s][a], series[s][b]
            interval = series[s].get(a + "-" + b)
            delta = None if left is None or right is None else left - right
            if interval is not None:
                require(
                    delta is not None and interval[0] <= delta <= interval[1],
                    "inconsistent effect",
                )
            points[i] = interval
            diffs.append(delta)
        out.append(
            dict(
                arms=[a, b],
                differences=diffs,
                changes=[
                    y - x if x is not None and y is not None else None
                    for x, y in zip(diffs, diffs[1:])
                ],
                descriptive_reversals=[
                    [SCALES[i], SCALES[i + 1]]
                    for i, (x, y) in enumerate(zip(diffs, diffs[1:]))
                    if x is not None and y is not None and x * y < 0
                ],
                supported_brackets=[
                    [SCALES[i], SCALES[j]] for i, j in crossings(points)
                ],
            )
        )
    return out


REVIEWED = {"E10", "A01", "A02", "A04", "A06", "A09", "X01", "X02", "X03", "X04"}


def linked(db, item, plan, observations):
    """Consume a committed, independently coded ledger. Missing rows must be explicit."""
    require(item in REVIEWED, "wrong channel")
    design = db.load(plan, "ledger/3")
    units = design["units"]
    require(
        design["metric"] == item and units and set(units) == set(observations),
        "planned units",
    )
    names = {
        m[k]
        for m in registry()["items"][item]["measures"]
        for k in ("numerator", "denominator")
    }
    total = dict.fromkeys(names, 0)
    for k, ref in observations.items():
        x = db.load(ref, "observation/3")
        require(
            x["plan"] == plan
            and x["unit"] == k
            and len(set(x["reviewers"])) == 2
            and all(x["reviewers"])
            and x["sources"]
            and all(db.read(r) for r in x["sources"]),
            "unreviewed evidence",
        )
        raw = x["values"]
        require(
            set(raw) == names
            and units[k]
            and all(raw[d] == v for d, v in units[k].items()),
            "unit contract",
        )
        metric(db, item, raw, ref)
        for n, v in raw.items():
            if v is None or total[n] is None:
                total[n] = None
            else:
                total[n] += v
    source = db.save(
        dict(schema="ledger-input/3", plan=plan, observations=observations)
    )
    return dict(source=source, metric=metric(db, item, total, source))


def matched(rows, task, bounds, seed):
    """Compare a single endpoint in randomized blocks, without treating tiers as projects."""
    require(task in TASKS and len(rows) == 80, "partial task")
    pairs = {}
    series = {}
    for s in SCALES:
        cells = [r for r in rows if r["scale"] == s]
        require(
            {(r["arm"], r["repeat"], r["task"]) for r in cells}
            == {(a, n, task) for a in ARMS for n in range(5)},
            "incomplete blocks",
        )
        series[s] = {}
        for a in ARMS:
            vals = [r["value"] for r in cells if r["arm"] == a]
            series[s][a] = sum(vals) / len(vals) if None not in vals else None
        for a, b in combinations(ARMS, 2):
            group = [dict(r, project="orders") for r in cells if r["arm"] in (a, b)]
            effect = paired(group, [b, a], bounds, seed, family=24)
            series[s][a + "-" + b] = effect["interval"]
            pairs["/".join([s, a, b])] = effect
    return dict(series=series, pairs=pairs, contrasts=contrasts(series))


def adoption(overhead, work):
    """Compare equal accepted objectives including failed attempt costs, in one declared unit."""
    require(
        work and all(r["matched"] and r["baseline"] and r["treatment"] for r in work),
        "unmatched workloads",
    )

    def amounts(side):
        for row in work:
            attempts = row[side]
            require(
                all(x is not None and x >= 0 for x in attempts),
                "unobserved expenditure",
            )
            yield sum(attempts)

    return curve(overhead, amounts("baseline"), amounts("treatment"))


def deterministic(db, review, check, exercise, control):
    inv = review["inventory"]
    require(
        fingerprint(check) == review["evidence"]
        and review["source"] == control["baseline"]
        and db.load(exercise["source"], "snapshot/1")["files"]
        == {k: d["sha256"] for k, d in inv["files"].items()},
        "mixed offline sources",
    )
    native = exercise["native"]
    refs = [db.save(x) for x in (review, check, exercise, control)]
    root = db.save(dict(schema="offline/3", records=refs))
    graph = inv["topology"]
    authored = inv["origins"]["authored"]
    paths = sum(map(len, inv["files"]))
    weight = len(review["trace"])
    named = {k: v for k, v in inv["files"].items() if v["origin"] == "authored"}
    measurement = {
        "E06": dict(authored_bytes=authored, obligations=len(inv["obligations"])),
        "E07": dict(
            path_chars=paths,
            files=len(inv["files"]),
            weighted_hops=round(inv["weighted_hops"] * weight),
            weight=weight,
        ),
        "E09": dict(killed=control["killed"], runnable=control["runnable"]),
    }
    attrs = Counter()
    for d in named.values():
        for label in d["responsibilities"]:
            attrs[label] += 1
    return dict(
        arm=review["profile"],
        scale=review["scale"],
        evidence=root,
        metrics={k: metric(db, k, v, root) for k, v in measurement.items()},
        files=len(inv["files"]),
        authored_files=len(named),
        go_files=sum(p.endswith(".go") for p in named),
        data_files=sum(p.endswith(".json") for p in inv["files"]),
        authored=authored,
        production=inv["roles"]["production"],
        data=inv["roles"].get("data", 0),
        bytes=inv["content_bytes"],
        listing=inv["listing_bytes"],
        mean_hops=inv["weighted_hops"],
        paths=paths,
        depth=max(r["depth"] for r in inv["naming"]["files"].values()),
        breadth=max(inv["breadth"].values()),
        obligations=len(inv["obligations"]),
        bytes_per_operation=authored / len(inv["obligations"]),
        packages=len(graph["nodes"]),
        edges=len(graph["edges"]),
        cycles=len(graph["cycles"]),
        coupling=graph["density"],
        propagated=sum(len(v["affected"]) for v in graph["nodes"].values()),
        complexity_p90=inv["complexity"]["p90"],
        statements=sum(
            d["analysis"]["Executable"]
            for d in named.values()
            if d["role"] == "production"
        ),
        complexity_peak=inv["complexity"]["p100"],
        cross_file_roles=dict(attrs),
        multi_owner_files=sum(len(d["responsibilities"]) > 1 for d in named.values()),
        commands=check["tests"]["commands"],
        sessions=check["tests"]["sessions"],
        wire_ms=check["log"]["wire"]["elapsed_ns"] / 1e6,
        linux_bytes=check["log"]["size"],
        build_ms=native[0]["wall_ms"],
        test_ms=native[1]["wall_ms"],
        build_cpu_ns=native[0]["cpu_ns"],
        test_cpu_ns=native[1]["cpu_ns"],
        peak_bytes=max(p["peak_bytes"] for p in native),
        native_tests=len(check["log"]["passed"]),
        test_mutations=control["runnable"],
        detected=control["killed"],
    )
