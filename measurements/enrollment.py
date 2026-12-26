"""Reconcile the sealed design and stage closure against live receipt pins."""

from campaigns.archive import fingerprint
from campaigns.replica import Replicated, validated
from trials import verify
from trials.grading import roster
from trials.release import card_review, mirrored, pinned
from . import require


def session_events(raw, result):
    timing = raw["timing"]
    turns = {}
    for row in raw["usage"]:
        counters = {k: row[k] for k in ("input", "cached", "writes", "output")}
        a, b, c = row["input"], row["cached"], row["writes"]
        turns[row["request"]] = dict(
            **counters, uncached=None if None in (a, b, c) else a - b - c
        )
    return dict(
        thread=raw["metadata"]["thread"],
        elapsed_seconds=min(timing["elapsed_ns"], timing["ceiling_ns"]) / 1e9,
        submissions=[
            dict(receipt=v["candidate"], accepted=v["accepted"], seconds=s["ns"] / 1e9)
            for s, v in zip(raw["submissions"], result["judgments"], strict=True)
        ],
        turns=turns,
        incomplete=raw["incomplete"],
        actions={
            str(i): {"ok": "closed", "outstanding": "outstanding"}.get(
                t["status"], "malformed"
            )
            for i, t in enumerate(timing["turns"])
        },
    )


def _lookup(db, namespace, key):
    paths = [store.root / "refs" / namespace / key for store in (db, db.replica)]
    if any(p.exists() or p.is_symlink() for p in paths):
        return pinned(db, namespace, key)
    return None


@validated
def reconcile(db, plan, spec):
    """Missing positions block estimation. Unavailable children stay in chain totals."""
    require(type(db) is Replicated, "replicated scored evidence required")
    require(
        fingerprint(spec) == plan and pinned(db, "seal", plan) == plan,
        "unsealed measurement plan",
    )
    study, stage, scope = spec["study"], spec["stage"], spec["scope"]
    mirrored(db, study)
    slots = roster(db, study)
    require(
        stage in ("A", "B", "D", "C")
        and (scope == "stage" or stage == "A" and scope == "onboarding"),
        "invalid checkpoint",
    )
    first_block = next(iter(slots.values()))["block"]
    continuation = db.load(study, "balanced-design/1").get("continuation")
    historical = set()
    if continuation:
        require(scope == "stage", "original onboarding only")
        historical = set(list(slots)[: continuation["offset"]])
        if "failure" in continuation:
            # The precursor remains replayable only under its own study identity.
            require(stage != "A", "pilot belongs to predecessor")
            slots = {k: s for k, s in slots.items() if k not in historical}
            historical.clear()
    positions = {
        k: s
        for k, s in slots.items()
        if s["stage"] == stage and (scope == "stage" or s["block"] == first_block)
    }
    cell = {
        k
        for k, s in positions.items()
        if s["arm"] == spec["arm"] and s["scale"] == spec["scale"]
    }
    require(cell and cell == set(spec["units"]), "incomplete or foreign cell")
    closure = pinned(db, "seal", fingerprint([study, stage, scope]))
    from campaigns.study import reconcile as replay_wave

    require(
        fingerprint(replay_wave(db, study, stage, monitor=scope == "onboarding"))
        == closure,
        "missing control evidence",
    )
    close = db.load(closure, "measurement-close/1")
    require(
        close["study"] == study
        and close["stage"] == stage
        and close["scope"] == scope
        and set(close["sources"]) == positions.keys(),
        "incomplete closure",
    )
    threads, turns = set(), set()
    ledger = {}
    observed = {}

    def position(unit):
        if unit in ledger:
            return ledger[unit]
        slot = slots[unit]
        origin = continuation["parent"] if unit in historical else study
        from campaigns.resumption import slot_authority

        authority = slot_authority(db, origin, unit, optional=True)
        digest = _lookup(db, "receipt", authority) if authority else None
        status = "missing"
        dependency = slot["after"] or slot["briefing"]
        if dependency:
            parent = position(dependency)
            if parent["status"] != "accepted":
                if parent["status"] != "missing":
                    status = "blocked-parent"
            elif slot["briefing"]:
                review = card_review(
                    db, parent["authority"], db.load(parent["source"], "trial-result/1")
                )
                if not review["usable"]:
                    status = "blocked-card"
        row = dict(authority=authority, source=digest)
        if digest:
            require(status == "missing", "executed blocked child")
            result = verify(db, digest)
            raw = db.load(result["receipt"], "trial-session/1")
            release = db.load(authority, "trial-release/1")
            require(
                raw["authority"] == authority
                and not raw["synthetic"]
                and release["study"] == origin
                and release["slot"] == unit
                and release["truth"],
                "unassigned receipt",
            )
            row.update(
                elapsed_ns=raw["timing"]["elapsed_ns"],
                overrun_ns=raw["timing"]["overrun_ns"],
                full_ns=raw["events"][-1]["ns"],
                review_ns=result["review_ns"],
            )
            if result["valid"]:
                require(result["graded"], "ungraded receipt")
                status = "accepted" if result["accepted"] else "failed"
                events = session_events(raw, result)
                require(
                    events["thread"]
                    and events["thread"] not in threads
                    and turns.isdisjoint(events["turns"]),
                    "repeated provider identity",
                )
                threads.add(events["thread"])
                turns.update(events["turns"])
                if unit in cell:
                    observed[unit] = events
            else:
                status = "invalid"
                row["invalid_overhead_ns"] = row["full_ns"] + row["review_ns"]
        row["status"] = status
        ledger[unit] = row
        return row

    for unit in positions:
        require(
            position(unit)["source"] == close["sources"][unit],
            "closure diverged from receipts",
        )
    blocked = any(row["status"] == "missing" for row in ledger.values())
    chains = {}
    for unit in sorted(cell):
        if slots[unit]["after"] or slots[unit]["briefing"]:
            kind = slots[unit]["kind"]
            totals = chains.setdefault(kind, dict(assigned=0, available=0, delivered=0))
            totals["assigned"] += 1
            totals["available"] += int(
                ledger[unit]["status"] in {"accepted", "failed", "invalid"}
            )
            totals["delivered"] += int(ledger[unit]["status"] == "accepted")
    for totals in chains.values():
        totals["unconditional"] = (
            None if blocked else totals["delivered"] / totals["assigned"]
        )
    return (
        dict(
            closure=closure, scope=scope, ledger=ledger, chains=chains, blocked=blocked
        ),
        observed,
        slots,
    )
