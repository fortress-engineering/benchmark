"""Reduce one reviewed competitor opportunity to sufficient statistics.

The oracle supplies expected values separately from observed events. A missed
opportunity is distinct from a missing receipt. See measure.measure for pooling.
"""

from math import comb
from pathlib import PurePosixPath
from campaigns.archive import fingerprint
from . import finite, require
from .agreement import convergence
from .assurance import histories
from .transfer import handoff, responses, review_burden


def flag(x):
    require(type(x) is bool, "expected boolean verdict")
    return int(x)


def ids(values):
    require(
        isinstance(values, list)
        and all(isinstance(x, str) and x for x in values)
        and len(set(values)) == len(values),
        "duplicate or invalid identifiers",
    )
    return set(values)


def cost(x):
    require(finite(x) and x >= 0, "invalid meter")
    return x


def session(key, t, r):
    limit = t["limit_seconds"]
    require(limit in (900, 1800, 3600) and type(limit) is int, "invalid task ceiling")
    seconds = cost(r["elapsed_seconds"])
    require(seconds <= limit, "outside task clock")
    events = r["submissions"]
    require(isinstance(events, list) and len(events) <= 3, "submission limit")
    ids([event["receipt"] for event in events])
    previous = 0
    for event in events:
        at = cost(event["seconds"])
        require(
            previous <= at <= seconds and at < limit and event["receipt"],
            "late or unanchored submission",
        )
        previous = at
        flag(event["accepted"])
    accepted = int(bool(events) and events[-1]["accepted"])
    if key == "E01":
        return dict(accepted=accepted, valid=1)
    if key == "E02":
        first = int(bool(events) and events[0]["accepted"])
        return dict(first_pass=first, valid=1, lost=first * (1 - accepted))
    if key == "E03":
        return dict(accepted=accepted, elapsed_seconds=seconds)
    if key in ("A05", "A07"):
        require(
            t["width"] and t["radius"] if key == "A05" else t["workflow"],
            "unregistered treatment",
        )
        return dict(accepted=accepted, elapsed_seconds=seconds, valid=1)
    if key == "E08":
        actions = r["actions"]
        require(
            set(actions.values()) <= {"closed", "malformed", "outstanding"},
            "unknown action status",
        )
        return dict(
            completed=sum(x != "outstanding" for x in actions.values()),
            malformed=list(actions.values()).count("malformed"),
            sessions=1,
            partial=flag(r["incomplete"]),
        )
    fields = ("input", "uncached", "cached", "writes", "output")
    turns = r["turns"]
    require(isinstance(turns, dict) and all(turns), "turn identities")
    total = dict.fromkeys(fields, 0)
    for row in turns.values():
        require(set(row) == set(fields), "token counters")
        for k, v in row.items():
            require(v is None or (type(v) is int and v >= 0), "invalid counter")
            total[k] = total[k] + v if None not in (total[k], v) else None
        parts = [row[k] for k in ("cached", "uncached", "writes")]
        known = sum(v for v in parts if v is not None)
        require(
            row["input"] is None
            or (known <= row["input"] and (None in parts or known == row["input"])),
            "turn partition",
        )
    if flag(r["incomplete"]) or not turns:
        total = dict.fromkeys(fields, None)
    return dict(accepted=accepted, **total)


def decisions(t, r):
    expected = ids(t["opportunities"])
    require(expected and set(r) == expected, "missing decision")
    sample = [dict(id=i, cell=t["checkpoint"], **r[i]) for i in sorted(r)]
    require(t["checkpoint"] in {"first", "final"}, "unregistered checkpoint")
    report = convergence(sample, t["vocabulary"], t["kind"])
    cohort = report["cohorts"]["adherent"]
    return dict(
        equal=sum(comb(n, 2) for n in cohort["counts"].values()),
        classified_pairs=comb(cohort["classified"], 2),
        useful=report["matching_useful"],
        valid_pairs=report["pairs"],
    ), report


def census(key, t, r):
    files = t["files"]
    require(
        files
        and set(files) == set(r["files"])
        and all(
            p
            and str(PurePosixPath(p)) == p
            and not p.startswith("/")
            and ".." not in PurePosixPath(p).parts
            and "\\" not in p
            and p != "."
            and r["files"][p] == files[p]["digest"]
            for p in files
        ),
        "inventory drift",
    )
    if key == "E06":
        require(
            ids(t["obligations"]) == ids(r["verified"]) and t["obligations"],
            "unverified behavior",
        )
        return dict(
            authored_bytes=sum(
                cost(f["bytes"]) for f in files.values() if flag(f["authored"])
            ),
            obligations=len(t["obligations"]),
        )
    total = weight = 0
    for source, target, w in t["queries"]:
        require(
            source in files and target in files and cost(w) > 0,
            "invalid retrieval query",
        )
        a = PurePosixPath(source).parts
        b = PurePosixPath(target).parts
        common = 0
        for x, y in zip(a, b):
            if x != y:
                break
            common += 1
        total += w * (len(a) + len(b) - 2 * common)
        weight += w
    return dict(
        path_chars=sum(map(len, files)),
        files=len(files),
        weighted_hops=total,
        weight=weight,
    )


def study(key, t, r):
    if key in {"E01", "E02", "E03", "E04", "E08", "A05", "A07"}:
        return session(key, t, r)
    if key in {"E06", "E07"}:
        return census(key, t, r)
    if key == "E09":
        require(
            t["mutant"] == r["mutant"] and r["clean"] is True and r["executed"] is True,
            "unqualified mutant replay",
        )
        return dict(killed=flag(r["sensitive"]), runnable=1)
    if key == "E10":
        scope, modified = ids(t["scope"]), ids(r["modified"])
        return dict(unrelated=len(modified - scope), modified=len(modified))
    if key in {"A01", "A02"}:
        answers = responses(t["answers"], r["attempts"], t["deadline_ms"])
        first = sum(a["first"] for a in answers.values())
        if key == "A01":
            require(
                t["A"] != t["B"]
                and t["practice"] in ("same", "other")
                and t["prior_ms"] == r["prior_ms"]
                and r["unseen"] is True,
                "unmatched practice or exposure",
            )
            return dict(
                queries=len(answers),
                first_owner=first,
                elapsed_seconds=r["elapsed_seconds"],
                accepted=flag(r["accepted"]),
            )
        return dict(
            queries=len(answers),
            correct=first,
            actions=len(r["retrievals"]),
            bytes=sum(cost(x) for x in r["retrievals"]),
        )
    if key == "A03":
        require(
            t["clock"] in {"human_minutes", "agent_minutes", "compute_minutes"},
            "unknown cost unit",
        )
        summary = review_burden(t["faults"], r["reviews"])
        return dict(
            review_repair_minutes=summary["total"][t["clock"]],
            accepted=summary["accepted"],
        )
    if key == "A04":
        require(t["steps"] and ids(t["consumers"]), "empty history")
        history = histories(
            {"chain": t["steps"]}, {"chain": r["steps"]}, t["consumers"]
        )["chain"]
        return dict(
            intact=int(history["intact"]), minutes=history["minutes"], assigned=1
        )
    if key == "A06":
        require(
            t["callers"] and set(r["callers"]) <= set(t["callers"]), "caller population"
        )
        return dict(
            unchanged_callers=sum(
                bool(d) and r["callers"].get(k) == d for k, d in t["callers"].items()
            ),
            planned=len(t["callers"]),
        )
    if key == "A08":
        require(
            ids(t["workload"]) == set(r["work"])
            and r["work"]
            and all(
                attempts
                and [flag(v["accepted"]) for v in attempts]
                == [0] * (len(attempts) - 1) + [1]
                for attempts in r["work"].values()
            ),
            "volume mismatch",
        )
        return dict(
            total_minutes=cost(r["adoption"])
            + sum(
                cost(v["minutes"]) for attempts in r["work"].values() for v in attempts
            ),
            accepted=len(r["work"]),
        )
    if key == "A09":
        require(t["target"] and t["effect"], "command oracle")
        return dict(
            first_target=int(r["first"] == t["target"]),
            tasks=1,
            verified=int(r["effect"] == t["effect"]),
            elapsed_seconds=r["elapsed_seconds"],
        )
    if key == "A10":
        require(
            t["holdout"] == r["holdout"]
            and t["holdout"]
            and t["direction"] in ("higher", "lower")
            and finite(r["treatment"])
            and finite(r["control"]),
            "intervention",
        )
        require(ids(r["exceptions"]) <= ids(t["opportunities"]), "unknown exception")
        return dict(
            benefit=(r["treatment"] - r["control"])
            * (1 if t["direction"] == "higher" else -1),
            units=1,
            exceptions=len(ids(r["exceptions"]) & ids(t["opportunities"])),
            opportunities=len(t["opportunities"]),
        )
    if key == "X01":
        require(
            r["chain"][0]["end"] == t["branch"] and len(r["chain"]) == 2,
            "unbound handoff",
        )
        return dict(
            correct=flag(handoff(r["chain"])["delivered"]),
            handoffs=1,
            minutes=r["chain"][1]["elapsed_ns"] / 60e9,
        )
    if key == "X02":
        require(
            t["fact"] is not None and r["status"] in ("current", "stale", "unknown"),
            "claim",
        )
        unknown = int(r["status"] == "unknown")
        return dict(
            accurate=int(
                r["status"] == "current"
                and fingerprint(r["fact"]) == fingerprint(t["fact"])
            ),
            assessed=1 - unknown,
            unknown=unknown,
            claims=1,
            stale=int(r["status"] == "stale"),
        )
    if key == "X03":
        require(
            cost(r["stamp"]) < cost(r["first_edit"])
            and t["alternatives"]
            and None not in t["alternatives"],
            "late or unkeyed prediction",
        )
        return dict(
            correct=int(
                fingerprint(r["prediction"]) in map(fingerprint, t["alternatives"])
            ),
            predictions=1,
        )
    if key == "X04":
        owners = ids(t["owners"])
        direct = ids(t["direct"])
        modified = ids(r["owners"])
        require(direct and direct | modified <= owners, "ownership")
        return dict(
            changed=len(ids(r["changed"])),
            obligations=len(ids(t["obligations"])),
            propagated=len(modified - direct),
            owners=len(owners),
        )
    raise ValueError("unsupported study")
