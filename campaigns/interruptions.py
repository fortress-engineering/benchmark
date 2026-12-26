"""Versioned, non-authorizing incident triage and neutral interruption evidence."""

from campaigns.archive import canonical, fingerprint
from campaigns.recovery import _absent, exists
from execution.provider import ProviderError
from execution.subscription import (
    check_limit_fields,
    check_partial_update,
    check_windows,
    same_partial_update,
)
from trials import verify
from trials.release import pinned, released
from trials.verify import confirmed_access
from trials.workspace import require

VERSION = "reviewed-interruption/1"
PROVIDER = "provider interruption"
CONFIRMATION = "cannot confirm included-only capacity"


def disposition(raw, result, *, neutral, passed=None):
    """Advise after receipt replay. No return value grants a replacement or a start."""
    if result["valid"] is True:
        if raw["status"] == "timeout":
            return "terminal-control" if neutral else "preserve-timeout"
        if neutral:
            if passed is None:
                return "await-independent-review"
            return "control-pass" if passed is True else "terminal-control"
        return "preserve-success" if result["accepted"] is True else "preserve-failure"
    if result["evaluation_error"] is not None or raw["invalid"] != "ProviderError":
        return "quarantine-and-investigate"
    reason = raw["metadata"].get("failure")
    if reason == "subscription reserve reached":
        return "wait-for-capacity"
    if reason in (PROVIDER, CONFIRMATION) and not raw["submissions"]:
        return "review-interruption"
    return "hold-uncertain"


def availability(fault, failures=0):
    """Operational actions before a claim. Retry only read-only availability probes."""
    require(type(failures) is int and failures >= 0, "failure count")
    if fault == "external-service":
        return (
            ("probe-after-seconds", (30, 120, 600)[failures])
            if failures < 3
            else ("monitor-availability", 1800)
        )
    return {
        "capacity": ("wait-for-direct-check-after-reset", None),
        "billing": ("require-affirmative-included-only", None),
        "environment": ("quarantine-restore-requalify", None),
        "controller": ("correct-test-requalify", None),
        "telemetry": ("hold-for-evidence", None),
    }.get(fault, ("hold-for-review", None))


def unfinished(raw, conditions):
    """Revalidate a censored request and every *earlier* delivered action.

    The original session remains invalid. Missing confirmation on its last request
    is deliberately never inferred. A later preflight is a separate observation.
    """
    meta = raw["metadata"]
    events = raw["events"]
    sent, ack, failure = events[-5:-2]
    require(
        raw["invalid"] == "ProviderError"
        and raw["synthetic"] is False
        and raw["status"] == "invalid"
        and raw["incomplete"] is True
        and raw["submissions"] == []
        and raw["accounting"] is None
        and raw["partial_response"] == ""
        and not any(x["event"] in ("timeout", "submission") for x in events)
        and meta["failure"] in (PROVIDER, CONFIRMATION)
        and not {"withheld", "message_incident", "phase_error"}.intersection(meta)
        and conditions["capacity_confirmation"] == "direct-recheck/2"
        and [v["event"] for v in events[-5:]]
        == ["request_sent", "request_accepted", "interrupted", "stop", "closed"]
        and failure["reason"] == "ProviderError"
        and ack["thread"] == meta["thread"]
        and type(ack["turn"]) is str
        and ack["turn"]
        and raw["started_utc_ns"] > 0
        and raw["timing"]["elapsed_ns"] < raw["timing"]["ceiling_ns"]
        and raw["timing"]["first_submission_ns"] is None,
        "not an unfinished provider request",
    )
    turns = [e["turn"] for e in events if e["event"] == "request_accepted"]
    require(
        len(set(turns)) == len(turns)
        and turns[-1] == ack["turn"]
        and [row["request"] for row in raw["usage"]] == turns[:-1]
        and len(meta["included"]) == len(turns) + 1
        and meta["effort"] == conditions["reasoning"]
        and all(type(x["ns"]) is int for x in events)
        and [x["ns"] for x in events] == sorted(x["ns"] for x in events),
        "unbound outstanding request",
    )
    capacity = sent["capacity"]
    limits = meta["limits"]
    require(type(capacity) is int and 0 < capacity < len(limits), "missing preflight")
    tail = limits[capacity + 1 :]
    checks = meta.get("rechecks", [])
    require(0 <= len(tail) <= 2, "unexpected quota observations")
    if tail:
        require(checks, "unlinked notification")
        last = checks[-1]
        expected = dict(capacity=capacity, turn=ack["turn"], notification=capacity + 1)
        if len(tail) == 2:
            a, b = last.get("notification_ns"), last.get("second_notification_ns")
            require(
                type(a) is type(b) is int
                and 0 <= a <= b <= failure["ns"] - ack["ns"]
                and same_partial_update(*tail),
                "inconsistent notification pair",
            )
            expected.update(
                second_notification=capacity + 2,
                notification_ns=a,
                second_notification_ns=b,
            )
        require(canonical(expected) == canonical(last), "unbound pending recheck")
        checks = checks[:-1]
    elif meta["failure"] == CONFIRMATION:
        raise ValueError("no pending capacity confirmation")

    # Use only the confirmed prefix and direct preflight on the censored turn.
    # The original raw receipt, failure and notification indices are never edited.
    prefix = {k: v for k, v in meta.items() if k not in ("failure", "rechecks")}
    prefix["limits"] = limits[: capacity + 1]
    if checks:
        prefix["rechecks"] = checks
    confirmed_access(raw, conditions, prefix)
    try:
        for update in tail:
            check_limit_fields(update)
            check_partial_update(meta["account"], update)
        check_windows(limits, raw["started_utc_ns"] + failure["ns"])
    except ProviderError as exc:
        raise ValueError("ambiguous subscription state") from exc
    return dict(
        failure=meta["failure"],
        pending=len(tail),
        turn=ack["turn"],
        usage_complete=False,
        dispatch_authorized=False,
    )


def unclaimed(db, authority, *, before_claim=False):
    """Absence on *both* volumes, including partially installed preclaim evidence."""
    permission = fingerprint([authority, "permission"])
    if before_claim:
        if exists(db, "seal", permission):
            pinned(db, "seal", permission)
    else:
        _absent(db, "seal", permission)
    for space, reference in (
        ("start", authority),
        ("receipt", authority),
        ("receipt", fingerprint([authority, "raw"])),
        ("receipt", fingerprint([authority, "step", 1])),
        ("seal", fingerprint([authority, "assessment"])),
        ("seal", fingerprint([authority, "incident"])),
        ("seal", fingerprint([authority, "reading"])),
        ("seal", fingerprint([authority, "card"])),
    ):
        require(
            not exists(db, space, reference),
            "already dispatched or conflicting " + space,
        )


def inspect(history, offset, pair, registration, method, reg):
    """Consume only the interrupted pair, after history.check_pair. No authorization."""
    db = history.db
    require(
        type(offset) is int
        and offset > 0
        and offset != getattr(history, "opening", None)
        and reg["neutral"] is True
        and reg["tariff"] is None
        and pair == reg["study"]
        and registration == fingerprint(reg)
        and db.load(pair, "neutral-pair/1")["offset"] == offset,
        "wrong control or terminal opening",
    )
    for suffix in ("review", "failure", "hold"):
        _absent(db, "seal", fingerprint([pair, suffix]))
    results, problem = [], None
    for index in (0, 1):
        auth = pinned(db, "plan", fingerprint([registration, index]))
        _, bound, release = released(db, auth, historical=True)
        require(
            fingerprint(bound) == registration == release["registration"]
            and release["index"] == index
            and release["procedure"] == method,
            "wrong control release",
        )
        if problem:
            unclaimed(db, auth)
            continue
        digest = pinned(db, "receipt", auth)
        result = verify(db, digest)
        raw = db.load(result["receipt"], "trial-session/1")
        require(
            result["graded"] is False and result["evaluation_error"] is None,
            "wrong control session",
        )
        results.append(digest)
        incident = history.observe(auth, reg, result, raw)
        if result["valid"]:
            require(
                not index
                and not incident
                and raw["status"] == "submitted"
                and raw["submissions"],
                "complete or adverse control",
            )
        else:
            _absent(db, "seal", fingerprint([auth, "reading"]))
            problem = unfinished(raw, reg["conditions"])
    require(problem is not None, "missing interruption")
    return dict(
        pair=pair,
        method=method,
        registration=registration,
        results=results,
        interruption=problem,
    )
