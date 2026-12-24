"""Balanced prospective population. No provider calls or assignment text."""

from collections import Counter
from dataclasses import dataclass, asdict
from typing import Optional
from campaigns.archive import fingerprint, check_id
from retail.exports import ARMS

SCALES = ("small", "moderate", "large", "enterprise")
FAMILIES = {"onboarding": 15, "feature": 30, "diagnosis": 30, "restructuring": 60}
CONTROL_INTERVAL = len(SCALES) * len(ARMS)


@dataclass(frozen=True)
class Task:
    kind: str
    version: str
    minutes: int
    repetition: int = 1
    after: Optional[str] = None
    briefing: Optional[str] = None


def tasks(stage):
    if stage in ("A", "B"):
        for family, minutes in FAMILIES.items():
            for version in (
                ["pilot"] if stage == "A" else ["anchor", "extension", "heldout"]
            ):
                yield Task(family, version, minutes)
    elif stage == "D":
        for family in ("feature", "restructuring"):
            for rep in range(2, 6):
                yield Task(family, "anchor", FAMILIES[family], rep)
    elif stage == "C":
        for family in ("feature", "restructuring"):
            yield Task("maintenance", family, 30, after=f"B/{family}/anchor/1")
            yield Task("handoff", family, 30, after=f"C/maintenance/{family}/1")
        yield Task("author", "brief", 15)
        yield Task("onboard", "without", 15)
        yield Task("onboard", "with", 15, briefing="C/author/brief/1")
        yield Task("replacement", "dependency", 60)
    else:
        raise ValueError("unknown stage")


def slot(stage, task, scale, arm):
    name = f"{stage}/{task.kind}/{task.version}/{task.repetition}"
    return dict(
        stage=stage,
        block=name + "/" + scale,
        scale=scale,
        arm=arm,
        id=name + "/" + scale + "/" + arm,
        **(
            asdict(task)
            | {
                field: getattr(task, field) + "/" + scale + "/" + arm
                if getattr(task, field)
                else None
                for field in ("after", "briefing")
            }
        ),
    )


def schedule(seed):
    """Within each task balance position and ordered carryover across levels.

    The seed is an independent private 256-bit draw frozen before enrollment.
    Only the scheduler sees allocation. A fresh thread handles every slot.
    """
    check_id(seed)
    design = ((0, 1, 3, 2), (1, 2, 0, 3), (2, 3, 1, 0), (3, 0, 2, 1))
    for stage in "ABDC":
        for task in tasks(stage):

            def rank(value):
                return fingerprint([seed, stage, asdict(task), value])

            labels = sorted(ARMS, key=rank)
            for scale, order in zip(sorted(SCALES, key=rank), design, strict=True):
                for j in order:
                    yield slot(stage, task, scale, labels[j])


def _pilot_link(link, design):
    if (
        type(link) is not dict
        or set(link) != {"parent", "offset", "hold"}
        or type(link["offset"]) is not int
        or link["offset"] % CONTROL_INTERVAL
        or not 0 < link["offset"] < design["bounds"]["A"]["count"]
        or check_id(link["parent"]) != fingerprint(design)
    ):
        raise ValueError("invalid continuation")
    check_id(link["hold"])


def plan(seed, *, validation=True, continuation=None):
    rows = list(schedule(seed))
    bounds = {}
    for stage in "ABDC":
        subset = [s for s in rows if s["stage"] == stage]
        bounds[stage] = dict(
            count=len(subset), minutes=sum(s["minutes"] for s in subset)
        )
    design = dict(
        schema="balanced-design/1",
        **({"validation": "guarded-replay/1"} if validation else {}),
        seed=seed,
        order=rows,
        bounds=bounds,
        controls=dict(
            offsets=list(range(0, len(rows) + 1, CONTROL_INTERVAL)),
            minutes=[15, 30],
            after_incident=True,
            scored=False,
        ),
    )
    if continuation is None:
        return design
    if validation is not True or type(continuation) is not dict:
        raise ValueError("invalid continuation")
    if set(continuation) == {"parent", "previous", "offset", "failure"}:
        # Bind the exact prior design. A successor cannot itself be a parent.
        previous = continuation["previous"]
        _pilot_link(previous, design)
        check_id(continuation["failure"])
        offset = continuation["offset"]
        first_change = next(
            i
            for i, r in enumerate(rows)
            if r["stage"] == "B" and r["kind"] != "onboarding"
        )
        if (
            type(offset) is not int
            or offset != first_change
            or offset % CONTROL_INTERVAL
            or check_id(continuation["parent"])
            != fingerprint(dict(design, continuation=previous))
        ):
            raise ValueError("invalid successor")
    else:
        _pilot_link(continuation, design)
    return dict(design, continuation=continuation)


def analyze_pilot(rows):
    """Review flags, never a release decision. No profile ranking from pilot."""
    if (
        len(rows) != 64
        or len({r["id"] for r in rows}) != 64
        or any(r["stage"] != "A" for r in rows)
    ):
        raise ValueError("pilot coverage")
    expected = {r["id"]: r["kind"] for r in schedule("0" * 64) if r["stage"] == "A"}
    reasons = []
    incidents = 0
    stages = Counter()
    counts = Counter()
    for r in rows:
        if (
            r["id"] not in expected
            or any(
                type(r[k]) is not bool
                for k in ("valid", "accepted", "contradiction", "interface")
            )
            or (r["accepted"] and not r["valid"])
        ):
            raise ValueError("invalid observation")
        kind = expected[r["id"]]
        incidents += int(not r["valid"])
        if not r["interface"]:
            reasons.append("interface")
        if r["contradiction"]:
            reasons.append("truth")
        counts[kind] += int(r["accepted"])
        if not r["accepted"]:
            if not r.get("stop"):
                raise ValueError("missing stop stage")
            stages[kind, r["stop"]] += 1

    if incidents > 2:
        reasons.append("invalid")
    for kind in FAMILIES:
        if counts[kind] <= 3:
            reasons.append("floor/" + kind)
        if counts[kind] >= 15:
            reasons.append("ceiling/" + kind)
    for (kind, stop), n in stages.items():
        if n >= 8:
            reasons.append("concentrated/" + kind + "/" + stop)
    return dict(accepted=dict(counts), incidents=incidents, review=sorted(set(reasons)))


def dependency(slot, receipts):
    """A structurally unavailable child never becomes a new independent draw."""
    for field in ("after", "briefing"):
        parent = slot[field]
        if not parent:
            continue
        record = receipts.get(parent)
        if record is None:
            return "pending"
        if record["valid"] is not True or record["accepted"] is not True:
            return "blocked"
        if field == "briefing" and record.get("card_reviewed") is not True:
            return "blocked"
    return "ready"
