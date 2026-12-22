"""Freeze eligible work before access. No model or credential integration here."""

import secrets
from campaigns.archive import fingerprint
from edition2.checkpoints import require, CAP
from edition2.projects import PROGRAMS, PROFILES
from edition2.agreement import ratio
from edition2.inference import blocks
from edition2.registry import registry

COMMON = (
    "platform",
    "model",
    "effort",
    "image",
    "client",
    "time",
    "language",
    "instructions",
    "ceiling",
    "truth",
    "dataset",
    "obligations",
    "history",
    "load",
    "assignment",
    "concurrency",
    "controller",
    "meter",
)
MODES = {"architecture", "assistance", "product"}
PROGRAM_TRACKS = {
    "transfer": ("practice", "locate", "feature", "handoff"),
    "maintenance": ("feature", "policy", "repair", "handoff", "rollback"),
    "portability": ("adoption", "replace", "rollback"),
    "impact": ("predict", "feature", "review", "repair"),
    "diagnosis": ("trace", "repair", "review"),
    "scale": ("locate", "feature", "replace", "discover"),
    "review": ("review", "repair", "review"),
}


def contrast(mode, variants):
    require(mode in MODES and len(variants) >= 2, "no contrast")
    first = variants[0]
    require(len({v["arm"] for v in variants}) == len(variants), "duplicate arm")
    for v in variants:
        require(
            all(v[k] == first[k] and v[k] is not None for k in COMMON),
            "asymmetric conditions",
        )
        require(
            v["model"] == "gpt-6.3-astra"
            and v["effort"] == "low"
            and v["ceiling"] == CAP[v["time"]]
            and v["subscription_only"] is True,
            "configuration",
        )
        require(
            v["profile"] in PROFILES
            or (
                v["profile"] == "fortress"
                and v["rc_evidence"]
                and v["independent_readiness"]
                and v["canonical"]
            ),
            "unqualified profile",
        )
        require(
            v["native_verified"]
            and v["requirements_complete"]
            and v["supported"]
            and v["tool_receipt"]
            and v["inventory"],
            "incomplete arm",
        )
        if mode == "assistance":
            require(
                all(
                    v[k] == first[k]
                    for k in ("source", "guidance", "profile", "minimum", "canonical")
                )
                and v["canonical"],
                "tool contrast changed source",
            )
        if mode == "architecture":
            require(
                v["editor"] == first["editor"] and not v["optional"], "asymmetric tools"
            )
        if mode == "product":
            require(
                v["complete"]
                and v["permissions"] == first["permissions"]
                and v["setup_metered"],
                "partial workflow",
            )
    if mode == "assistance":
        require(
            len(variants) == 2
            and {bool(v["optional"]) for v in variants} == {False, True},
            "no tool delta",
        )
    return fingerprint(
        dict(mode=mode, variants=variants, registry=fingerprint(registry()))
    )


def freeze(db, assignments, owner, independent, authors, seed, design):
    """Use independent labels. Only subject envelopes may enter fresh workspaces."""
    require(
        independent not in set(authors) | {owner}
        and independent
        and owner
        and assignments,
        "custody",
    )
    public = []
    hidden = []
    for a in assignments:
        require(
            a["task"] in PROGRAMS
            and a["oracle"]
            and a["alternatives"]
            and a["counterexamples"]
            and a["reviewer"] == independent
            and not a["exposed"],
            "holdout",
        )
        envelope = dict(
            source=a["source"], assignment=a["prompt"], guidance=a["guidance"]
        )
        require(
            not set(db.snapshot(a["source"]).values()).intersection(a["concealed"]),
            "truth in source",
        )
        for key in a["concealed"]:
            db.read(key)
        public.append(db.save(envelope))
        hidden.append(db.save(dict(**a, nonce=secrets.token_hex(32))))
    slots = [
        (a.get("arm"), a["task"], a.get("repeat", 0), a.get("project"), a.get("block"))
        for a in assignments
    ]
    require(len(set(slots)) == len(slots), "duplicate slot")
    plan = db.save(
        dict(
            schema="study/2",
            design=design,
            subjects=public,
            keys=hidden,
            independent=independent,
            owner=owner,
            seed=seed,
        )
    )
    db.pin("plan", plan, plan)
    return plan


def transfer(profiles, projects, repeats, seed):
    require(len(set(projects)) >= 2 and repeats > 0, "transfer projects")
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
            sequence=PROGRAM_TRACKS["transfer"],
        )
        for r in assignments
    ]


def responses(key, answers, deadline):
    """Key lists complete permissible evidence sets. Include first wrong attempts."""
    require(key and set(answers) <= set(key), "unexpected answer")
    result = {}
    for question, options in key.items():
        attempts = answers.get(question, [])
        require(
            all(0 <= a["ms"] <= deadline for a in attempts)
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
        len(chain) > 1 and len({s["identity"] for s in chain}) == len(chain),
        "not independent",
    )
    for before, after in zip(chain, chain[1:]):
        require(
            before["end"] == after["start"]
            and after["private_context"] == []
            and after["forecast_ns"] < after["edit_ns"],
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
    require(set(planned) == set(reviews), "incomplete reviews")
    missed = erroneous = accepted = interventions = 0
    effort = {}
    for key, truth in planned.items():
        r = reviews[key]
        require(
            r["reviewer"] != r["author"] and r["blind"] and r["recheck"],
            "review independence",
        )
        missed += len(set(truth) - set(r["findings"]))
        erroneous += len(set(r["findings"]) - set(truth))
        accepted += r["accepted"]
        interventions += r["interventions"]
        for k in ("human_minutes", "agent_minutes", "compute_minutes"):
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


def orthogonal(variant, alternate):
    """Explicitly identify bundled changes when a one-factor contrast is impossible."""
    require(
        variant["oracle"] == alternate["oracle"]
        and variant["consumer"] == alternate["consumer"],
        "behavioral target changed",
    )
    return sorted(
        k
        for k in variant.keys() | alternate.keys()
        if variant.get(k) != alternate.get(k)
    )


def factorial(values):
    require(set(values) == {"00", "01", "10", "11"}, "factorial design")
    a, b, c, d = [values[k] for k in ("00", "01", "10", "11")]
    return dict(
        first=((c - a) + (d - b)) / 2,
        second=((b - a) + (d - c)) / 2,
        interaction=d - c - b + a,
    )
