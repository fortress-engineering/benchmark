"""Matched, failure-inclusive comparisons. No overall score."""

import math
import random
from collections import defaultdict
from statistics import mean, variance, NormalDist

from campaigns.archive import fingerprint
from . import require, finite


def blocks(work, arms, seed):
    """One randomized complete serial block per project-task-repeat."""
    require(
        len(arms) == len(set(arms)) >= 2 and len(set(work)) == len(work),
        "nonunique design",
    )
    rng = random.Random(seed)
    groups = list(work)
    rng.shuffle(groups)
    rows = []
    for project, task, repeat in groups:
        order = rng.sample(list(arms), len(arms))
        for arm in order:
            rows.append(dict(project=project, task=task, repeat=repeat, arm=arm))
    return rows


def wilson(hits, n, alpha=0.05):
    require(
        type(hits) is type(n) is int
        and finite(alpha)
        and 0 <= hits <= n
        and 0 < alpha < 1,
        "interval inputs",
    )
    if not n:
        return None
    z = NormalDist().inv_cdf(1 - alpha / 2)
    center = hits + z * z / 2
    radius = z * math.sqrt(hits * (1 - hits / n) + z * z / 4)
    return [
        max(0, (center - radius) / (n + z * z)),
        min(1, (center + radius) / (n + z * z)),
    ]


def paired(rows, arms, bounds, seed, draws=4000, family=1, weights=None):
    """Input one bounded observation per planned unit. Explicit None required for missing."""
    require(
        len(arms) == 2
        and len(set(arms)) == 2
        and len(bounds) == 2
        and all(map(finite, bounds))
        and bounds[0] < bounds[1]
        and type(draws) is type(family) is int
        and family >= 1
        and draws >= 100 * family,
        "design",
    )
    groups = defaultdict(dict)
    for row in rows:
        key = row["project"], row["task"], row["repeat"]
        arm = row["arm"]
        x = row["value"]
        require(
            arm in arms
            and arm not in groups[key]
            and (x is None or (finite(x) and bounds[0] <= x <= bounds[1])),
            "duplicate or invalid",
        )
        groups[key][arm] = x
    project = defaultdict(lambda: defaultdict(list))
    raw = []
    for (p, t, i), pair in sorted(groups.items()):
        require(set(pair) == set(arms), "missing planned arm")
        a, b = map(pair.get, arms)
        delta = b - a if None not in (a, b) else None
        lo, hi = [
            (b if b is not None else bounds[j])
            - (a if a is not None else bounds[1 - j])
            for j in (0, 1)
        ]
        raw.append(dict(project=p, task=t, repeat=i, values=pair, difference=delta))
        project[p][t].append((lo, hi))
    require(project, "empty design")
    if weights is not None:
        require(
            set(weights) == {(p, t) for p in project for t in project[p]}
            and all(finite(x) and x > 0 for x in weights.values()),
            "weight population",
        )
    rng = random.Random(seed)

    def avg(p, j, draw=False):
        tasks = list(project[p])
        if draw:
            tasks = rng.choices(tasks, k=len(tasks))
        w = [weights[p, t] if weights else 1 for t in tasks]
        require(all(v > 0 for v in w), "weights")
        return sum(
            weight * mean(v[j] for v in project[p][t]) for t, weight in zip(tasks, w)
        ) / sum(w)

    effects = {p: [avg(p, j) for j in (0, 1)] for p in project}
    sensitivity = [mean(v[j] for v in effects.values()) for j in (0, 1)]
    complete = all(r["difference"] is not None for r in raw)
    interval = None
    # A conservative eligibility floor, not evidence of power or sampling quality.
    if (
        len(project) >= 10
        and complete
        and all(len(tasks) >= 2 for tasks in project.values())
    ):
        bootstrap = sorted(
            mean(avg(p, 0, True) for p in rng.choices(list(project), k=len(project)))
            for _ in range(draws)
        )
        k = int(draws * 0.025 / family)
        interval = [bootstrap[k], bootstrap[-k - 1]]
    return dict(
        raw=raw,
        projects=effects,
        sensitivity=sensitivity,
        estimate=sensitivity[0] if complete else None,
        interval=interval,
        family=family,
        project_variance=variance(v[0] for v in effects.values())
        if complete and len(project) > 1
        else None,
    )


def contrast(interval, gain, margin):
    require(
        finite(gain) and finite(margin) and gain >= 0 and margin > 0,
        "invalid decision thresholds",
    )
    if interval is None:
        return "unresolved"
    lo, hi = interval
    require(math.isfinite(lo) and math.isfinite(hi) and lo <= hi, "invalid interval")
    if lo > gain:
        return "benefit"
    if hi < -gain:
        return "harm"
    if lo > -margin and hi < margin:
        return "equivalent"
    return "unresolved"


def curve(adoption, baseline, treatment):
    """One currency or one clock, identical accepted workload at each index."""
    baseline, treatment = list(baseline), list(treatment)
    require(
        all(finite(x) and x >= 0 for x in baseline + treatment),
        "invalid costs",
    )
    require(finite(adoption) and adoption >= 0, "invalid adoption cost")
    net = -adoption
    values = [net]
    for a, b in zip(baseline, treatment, strict=True):
        net += a - b
        values.append(net)
    return dict(
        net=values,
        parity=next((i for i, v in enumerate(values) if v >= 0), None),
        positive=next((i for i, v in enumerate(values) if v > 0), None),
        sustained=next((i for i in range(len(values)) if min(values[i:]) > 0), None),
    )


def crossings(points, ranks=None):
    """Use numerical coordinates or an explicit increasing sequence of scale names."""
    require(
        all(
            interval is None
            or (
                len(interval) == 2
                and all(map(finite, interval))
                and interval[0] <= interval[1]
            )
            for interval in points.values()
        ),
        "invalid matched interval",
    )
    if ranks is None:
        require(all(map(finite, points)), "explicit scale ranks required")
        ranks = sorted(points)
    require(
        isinstance(ranks, (list, tuple))
        and len(set(ranks)) == len(ranks)
        and points.keys() <= set(ranks),
        "invalid scale ranks",
    )
    ordered = [(scale, points.get(scale)) for scale in ranks]
    return [
        (a, b)
        for (a, x), (b, y) in zip(ordered, ordered[1:])
        if x and y and (x[1] < 0 < y[0] or y[1] < 0 < x[0])
    ]


def frontier(values, directions):
    require(
        values
        and directions
        and all(type(d) is int and d in (-1, 1) for d in directions),
        "directions",
    )
    data = {
        k: [v * d for v, d in zip(row, directions, strict=True)]
        for k, row in values.items()
        if all(map(finite, row))
    }
    return dict(
        missing=sorted(set(values) - set(data)),
        frontier=[
            k
            for k, x in data.items()
            if not any(
                y != x and all(b >= a for a, b in zip(x, y)) for y in data.values()
            )
        ],
    )


def trend(releases, margin):
    return [
        dict(
            before=a["id"],
            after=b["id"],
            judgment=contrast(b["paired_interval"], margin, margin)
            if a["series"] == b["series"] and b["paired_to"] == a["id"]
            else "ineligible",
        )
        for a, b in zip(releases, releases[1:])
    ]


def register(spec):
    fields = (
        "rule",
        "population",
        "problem",
        "alternative",
        "mechanism",
        "primary",
        "unit",
        "stop",
        "holdout",
        "owner",
        "gain",
        "equivalence",
        "loss_limits",
        "analysis",
        "versions",
    )
    require(
        all(k in spec and (spec[k] or spec[k] == 0) for k in fields)
        and spec["loss_limits"]
        and all(v >= 0 for v in spec["loss_limits"].values())
        and spec["gain"] >= 0
        and 0 < spec["equivalence"] <= spec["gain"]
        and math.isfinite(spec["gain"])
        and all(math.isfinite(x) for x in spec["loss_limits"].values()),
        "incomplete decision registration",
    )
    return fingerprint(dict(schema="question/2", **spec))


def decide(spec, proof):
    require(
        proof["registration"] == register(spec)
        and proof["holdout"] == spec["holdout"]
        and set(proof["loss_bounds"]) == set(spec["loss_limits"]),
        "unbound decision",
    )
    for field in (
        "effect",
        "interval",
        "missing",
        "affected",
        "scale",
        "losers",
        "contradictions",
        "explanations",
        "critical",
        "coverage",
        "independent",
        "evidence",
        "burden_interval",
    ):
        require(field in proof, "incomplete findings")
    require(
        all(
            v is None or (type(v) in (int, float) and math.isfinite(v))
            for v in proof["loss_bounds"].values()
        ),
        "invalid loss bounds",
    )
    if proof["burden_interval"] is not None:
        contrast(proof["burden_interval"], 0, 1)
    test = contrast(proof["interval"], spec["gain"], spec["equivalence"])
    require(
        type(proof["critical"]) is bool
        and type(proof["independent"]) is bool
        and type(proof["coverage"]) is bool
        and type(proof["missing"]) is int
        and proof["missing"] >= 0,
        "invalid decision flags",
    )
    if proof["effect"] is not None:
        require(finite(proof["effect"]), "effect")
        if proof["interval"] is not None:
            require(
                proof["interval"][0] <= proof["effect"] <= proof["interval"][1],
                "effect outside interval",
            )
    if proof["critical"]:
        status = "block"
    elif (
        proof["missing"]
        or not proof["evidence"]
        or proof["effect"] is None
        or not proof["coverage"]
        or not proof["independent"]
        or any(v is None for v in proof["loss_bounds"].values())
    ):
        status = "defer"
    elif test == "harm":
        status = "reject"
    elif any(v > spec["loss_limits"][k] for k, v in proof["loss_bounds"].items()):
        status = "revise"
    elif test == "benefit":
        status = "adopt"
    elif (
        test == "equivalent"
        and proof["burden_interval"]
        and proof["burden_interval"][0] > 0
    ):
        status = "convention"
    else:
        status = "defer"
    return dict(
        schema="decision/2", registration=spec, findings=proof, disposition=status
    )


def describe(values):
    """Report median and median absolute deviation with the full denominator."""
    from statistics import median

    data = list(values)
    observed = [x for x in data if x is not None]
    require(all(map(finite, observed)), "nonfinite observation")
    center = median(observed) if observed else None
    return dict(
        n=len(observed),
        population=len(data),
        missing=len(data) - len(observed),
        median=center,
        mad=median(abs(x - center) for x in observed) if observed else None,
        span=[min(observed), max(observed)] if observed else None,
        variance=variance(observed) if len(observed) > 1 else None,
        values=data,
    )


def matched(plan, observations, arms, bounds, seed, **options):
    """Reject an omitted *whole* block. Call paired only on a frozen, complete design."""

    def units(rows):
        return {(r["project"], r["task"], r["repeat"], r["arm"]) for r in rows}

    require(
        len(observations) == len(plan) == len(units(plan))
        and units(observations) == units(plan),
        "planned population",
    )
    return paired(observations, arms, bounds, seed, **options)
