"""Register a balanced comparison and check release integrity before model access."""

from collections import Counter, defaultdict
import json

from campaigns.archive import fingerprint, identity
from edition2.checkpoints import require
from edition2.controller import timeline
from edition2.timing import navigation, observations
from evaluation.accounting import charges


def cohort(db, spec, variants):
    """All subjects and keys are frozen. No draw or removal after inspection."""
    cells = defaultdict(list)
    names = {v["arm"] for v in variants}
    require(len(spec["keys"]) == len(spec["subjects"]) > 0, "unpaired manifest")
    for sealed, public in zip(spec["keys"], spec["subjects"], strict=True):
        key = json.loads(db.read(sealed))
        envelope = json.loads(db.read(public))
        require(
            envelope
            == dict(
                source=key["source"], assignment=key["prompt"], guidance=key["guidance"]
            ),
            "envelope mismatch",
        )
        require(
            key["oracle"] in key["concealed"] and db.read(key["oracle"]),
            "missing concealed oracle",
        )
        cells[key["arm"]].append(
            (key["task"], key.get("repeat", 0), key.get("block"), key.get("project"))
        )
    require(
        set(cells) == names
        and all(
            Counter(group) == Counter(next(iter(cells.values())))
            for group in cells.values()
        ),
        "unmatched assignments",
    )
    for group in cells.values():
        require(
            len(group) == len(set(group)) and len({(r[0], r[3]) for r in group}) == 1,
            "mixed assignment",
        )
    return cells


def receipt(db, record, verdict, task):
    require(
        record["components_ns"] == timeline(record["events"])
        and record["timing"] == observations(record, task),
        "timing tamper",
    )
    require(
        record["navigation"] == navigation(record["transcript"], record["tools"]),
        "exposure tamper",
    )
    meter = charges(record["usage"]) if record["usage"] else None
    if meter and None not in (meter["input"], meter["cached"], meter["writes"]):
        meter["uncached"] = meter["input"] - meter["cached"] - meter["writes"]
    require(record["accounting"] == meter, "incorrect usage")
    if verdict["valid"]:
        require(
            record["invalid"] is None and record["status"] in ("submitted", "timeout"),
            "invalid adjudication",
        )
    complete = []
    for s, j in zip(record["submissions"], verdict["judgments"], strict=True):
        require(
            s["source"]
            and db.snapshot(s["source"])
            and identity(db.read(s["answer"])) == s["answer"],
            "missing candidate",
        )
        require(
            j["candidate"] == fingerprint(s)
            and type(j["accepted"]) is bool
            and j["receipts"],
            "unbound judgment",
        )
        gates = j["evidence"]
        require(
            set(gates)
            == {"functional", "scope", "sensitivity", "compatibility", "assurance"}
            and j["accepted"] == all(v is True for v in gates.values()),
            "incomplete gates",
        )
        for ref in j["receipts"]:
            db.read(ref)
        if j["accepted"]:
            complete.append(s["ns"])
    require(
        verdict["first_correct_ns"] == min(complete, default=None)
        and verdict["corrections"] == max(0, len(record["submissions"]) - 1)
        and verdict["lost"]
        == bool(complete and not verdict["accepted"] and verdict["valid"]),
        "incorrect checkpoint totals",
    )
    return True


def evidence_summary(records):
    """Declare unknowns instead of inferring internal latency or human savings."""
    counts = Counter()
    first = []
    phases = Counter()
    for r in records:
        phases.update(r["components_ns"])
        counts.update(r["timing"]["classes"])
        first.extend(t["visible_ns"] for t in r["timing"]["turns"])
    return dict(
        phases_ns=dict(phases),
        parser=dict(counts),
        first_visible_ns=first,
        unavailable=sum(t is None for t in first),
    )
