"""Counterbalanced practice, retrieval, continuation and independent review."""

from . import require, finite
from .agreement import ratio
from .inference import blocks, paired


def transfer(profiles, projects, repeats, seed):
    require(
        profiles
        and len(set(projects)) == len(projects) >= 2
        and type(repeats) is int
        and repeats > 0,
        "transfer projects",
    )
    work = [
        (b, a, i) for a in projects for b in projects if a != b for i in range(repeats)
    ]
    assignments = blocks(
        work, [(p, k) for p in profiles for k in ("same", "other")], seed
    )
    return [
        dict(
            profile=r["arm"][0],
            practice=r["arm"][1],
            A=r["task"],
            B=r["project"],
            repeat=r["repeat"],
            prior_ms=900000,
            sequence=("practice", "locate", "feature", "handoff"),
        )
        for r in assignments
    ]


def responses(key, answers, deadline):
    """Key lists complete permissible evidence sets. Include first wrong attempts."""
    require(
        key and finite(deadline) and deadline > 0 and set(answers) <= set(key),
        "unexpected answer",
    )
    result = {}
    for question, options in key.items():
        require(
            options
            and all(v["locations"] and v["answer"] is not None for v in options),
            "incomplete answer key",
        )
        attempts = answers.get(question, [])
        require(
            all(finite(a["ms"]) and 0 <= a["ms"] < deadline for a in attempts)
            and all(a["ms"] <= b["ms"] for a, b in zip(attempts, attempts[1:])),
            "answer timing",
        )
        correct = [
            a
            for a in attempts
            if a["evidence"]
            and any(
                a["answer"] == item["answer"]
                and set(a["evidence"]) == set(item["locations"])
                for item in options
            )
        ]
        result[question] = dict(
            first=bool(correct and correct[0] == attempts[0]),
            correct=bool(correct),
            time=correct[0]["ms"] if correct else None,
            wrong=len(attempts) - len(correct),
            unanswered=not attempts,
        )
    return result


def handoff(chain):
    require(
        all(
            s["identity"]
            and type(s["accepted"]) is bool
            and all(
                type(s[k]) is int and s[k] >= 0
                for k in ("retrieved", "correction_ns", "review_ns", "elapsed_ns")
            )
            for s in chain
        )
        and len(chain) > 1
        and len({s["identity"] for s in chain}) == len(chain),
        "not independent",
    )
    for before, after in zip(chain, chain[1:]):
        require(
            before["end"] == after["start"]
            and after["private_context"] == []
            and 0 <= after["forecast_ns"] < after["edit_ns"]
            and before["end"],
            "contamination or late forecast",
        )
    return dict(
        delivered=all(x["accepted"] for x in chain),
        wrong_first=sum(x["first_site"] not in x["eligible_sites"] for x in chain),
        **{
            k: sum(x[k] for x in chain)
            for k in ("retrieved", "correction_ns", "review_ns", "elapsed_ns")
        },
    )


def review_burden(planned, reviews):
    require(planned and set(planned) == set(reviews), "incomplete reviews")
    missed = erroneous = accepted = interventions = 0
    effort = {}
    for key, truth in planned.items():
        r = reviews[key]
        require(
            r["reviewer"]
            and r["author"]
            and r["reviewer"] != r["author"]
            and r["blind"] is True
            and r["recheck"] is True
            and type(r["accepted"]) is bool,
            "review independence",
        )
        missed += len(set(truth) - set(r["findings"]))
        erroneous += len(set(r["findings"]) - set(truth))
        accepted += r["accepted"]
        interventions += r["interventions"]
        for k in ("human_minutes", "agent_minutes", "compute_minutes"):
            require(
                all(
                    finite(r[k][stage]) and r[k][stage] >= 0
                    for stage in ("review", "correction", "recheck")
                ),
                "invalid review cost",
            )
            effort[k] = effort.get(k, 0) + sum(
                r[k][stage] for stage in ("review", "correction", "recheck")
            )
    return dict(
        missed=missed,
        erroneous=erroneous,
        interventions=interventions,
        accepted=accepted,
        total=effort,
        per_success={k: ratio(v, accepted) for k, v in effort.items()},
    )


def triage(issues, decisions, deadline):
    require(decisions.keys() <= issues.keys(), "foreign issue")
    resolved = [
        k for k, r in decisions.items() if r["verified"] and r["finished"] <= deadline
    ]
    return dict(
        resolved_impact=sum(issues[k]["impact"] for k in resolved),
        impact=sum(v["impact"] for v in issues.values()),
        forecast_errors={
            k: abs(r["forecast"] - issues[k]["effort"]) for k, r in decisions.items()
        },
        routing_errors=[
            k for k, r in decisions.items() if r["level"] < issues[k]["minimum_level"]
        ],
        backlog={
            k: deadline - v["opened"] for k, v in issues.items() if k not in resolved
        },
        critical_misses=[
            k for k, v in issues.items() if v["critical"] and k not in resolved
        ],
    )


def gains(plan, rows, bounds, seed, family=1):
    """Estimate same-practice minus other-practice for each profile.

    Use paired profile gain differences on the same planned transfer blocks.
    Repeated editor attempts are never independent projects.
    """
    from itertools import combinations

    require(plan and len(plan) == len(rows), "incomplete transfer design")
    profiles = sorted({r["profile"] for r in plan})
    units = {(r["B"], r["A"], r["repeat"]) for r in plan}
    expected = {
        (p, k, b, a, i)
        for p in profiles
        for k in ("other", "same")
        for b, a, i in units
    }
    samples = {p: [] for p in profiles}
    editors = set()
    for assignment, observation in zip(plan, rows, strict=True):
        p = assignment["profile"]
        k = assignment["practice"]
        b = assignment["B"]
        a = assignment["A"]
        i = assignment["repeat"]
        require(
            (p, k, b, a, i) in expected
            and a != b
            and assignment == observation["assignment"],
            "transfer block",
        )
        expected.remove((p, k, b, a, i))
        require(
            observation["editor"]
            and observation["editor"] not in editors
            and observation["unseen"] is True
            and observation["prior_ms"] == assignment["prior_ms"],
            "practice exposure",
        )
        editors.add(observation["editor"])
        samples[p].append(
            dict(project=b, task=a, repeat=i, arm=k, value=observation["value"])
        )
    require(not expected, "missing transfer arm")
    results = {
        p: paired(sample, ["other", "same"], bounds, seed, family=family)
        for p, sample in samples.items()
    }
    span = bounds[1] - bounds[0]
    contrasts = []
    for p, q in combinations(profiles, 2):
        data = [
            dict(
                project=r["project"],
                task=r["task"],
                repeat=r["repeat"],
                arm=profile,
                value=r["difference"],
            )
            for profile in (p, q)
            for r in results[profile]["raw"]
        ]
        contrasts.append(
            dict(
                arms=[p, q],
                result=paired(data, [p, q], [-span, span], seed, family=family),
            )
        )
    return dict(gains=results, contrasts=contrasts)
