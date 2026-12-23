"""Descriptive monitoring for verified trial receipts. No account access."""

from collections import Counter

from campaigns.archive import fingerprint
from . import require
from .inference import describe


_FAILURES = {
    "provider throttle": "throttle",
    "provider interruption": "provider_interruption",
    "app-server stopped": "provider_interruption",
    "observable service drift": "service_drift",
    "model or context changed": "service_drift",
    "subscription reserve reached": "reserve",
    "cannot confirm included-only capacity": "capacity_unconfirmed",
    "invalid subscription telemetry": "capacity_unconfirmed",
}


def _capacity(meta, requests, signals):
    # Direct reads have indexed eligibility records. Other samples can arrive
    # asynchronously. Neither sequence establishes usage by a particular party.
    limits = meta.get("limits")
    checks = meta.get("included")
    if not isinstance(limits, list):
        limits = []
    if not isinstance(checks, list):
        checks = []
    if len(checks) < max(1, requests):
        signals.add("capacity_unconfirmed")
    direct = {}
    previous = -1
    for check in checks:
        index = check.get("index") if isinstance(check, dict) else None
        if type(index) is not int or not previous < index < len(limits):
            signals.add("capacity_unconfirmed")
            continue
        previous = index
        allowed = check.get("allowed") is True
        consistent = check.get("consistent") is True
        if not allowed or not consistent:
            signals.add("capacity_unconfirmed")
        direct[index] = dict(allowed=allowed, consistent=consistent)

    resolved = {}
    for record in meta.get("rechecks", []):
        if not isinstance(record, dict) or not isinstance(
            record.get("direct", {}), dict
        ):
            signals.add("capacity_unconfirmed")
            continue
        i = record.get("notification")
        answer = record.get("direct", {})
        if type(i) is not int or not 0 <= i < len(limits) - 1:
            signals.add("capacity_unconfirmed")
            continue
        last = i
        if "second_notification" in record:
            from execution.subscription import same_partial_update

            last = record["second_notification"]
            if (
                type(last) is not int
                or last != i + 1
                or last + 1 >= len(limits)
                or not same_partial_update(limits[i], limits[last])
            ):
                signals.add("capacity_unconfirmed")
                continue
        confirmation = last + 1
        if (
            all(
                x not in direct and x not in resolved
                for x in range(i, confirmation + 1)
            )
            and isinstance(limits[i], dict)
            and isinstance(limits[confirmation], dict)
            and type(record.get("duration_ns")) is int
            and record["duration_ns"] >= 0
            and limits[i].get("spendControlReached", True) is None
            and limits[confirmation].get("spendControlReached") is False
            and type(answer.get("index")) is int
            and answer["index"] == confirmation
            and answer.get("allowed") is True
            and answer.get("consistent") is True
            and record.get("confirmed") is True
            and not meta.get("failure")
        ):
            for x in range(i, confirmation):
                resolved[x] = confirmation
            direct[confirmation] = dict(
                allowed=True, consistent=True, recheck_ns=record["duration_ns"]
            )
        else:
            signals.add("capacity_unconfirmed")
    samples = []
    peak = {}
    for index, sample in enumerate(limits):
        if not isinstance(sample, dict):
            sample = {}
        limited = bool(sample.get("rateLimitReachedType"))
        if limited:
            signals.add("rate_limit")
        if sample.get("spendControlReached") is not False and index not in resolved:
            signals.add("capacity_unconfirmed")
        row = dict(index=index, check=direct.get(index), limited=limited)
        if index in resolved:
            row["confirmed_by"] = resolved[index]
        for name in ("primary", "secondary"):
            window = sample.get(name)
            row[name] = None
            if name == "secondary" and window is None:
                continue
            used = window.get("usedPercent") if isinstance(window, dict) else None
            if type(used) not in (int, float) or not 0 <= used <= 100:
                signals.add("capacity_unconfirmed")
                continue
            if used >= 95:
                signals.add("reserve")
            peak[name] = max(peak.get(name, 0), used)
            reset = window.get("resetsAt")
            row[name] = dict(
                used_percent=used, resets_at=reset if type(reset) is int else None
            )
        samples.append(row)
    return dict(samples=samples, checks=len(direct), peak_used_percent=peak)


def _timing(raw, result):
    clock = raw["timing"]
    components = raw["components_ns"].copy()
    events = raw["events"]
    full = events[-1]["ns"]
    require(sum(components.values()) == full, "session clock mismatch")
    end = next(
        e["ns"] for e in events if e["event"] in ("timeout", "interrupted", "stop")
    )
    turns = []
    for turn in clock["turns"]:
        # An interruption between action and parse still has a completed reply.
        complete = "action" in turn
        duration = (turn["action"] if complete else end) - turn["request_sent"]
        require(duration >= 0, "negative request duration")
        turns.append(
            dict(
                ack_ns=turn["ack_ns"],
                visible_ns=turn["visible_ns"],
                delivery_ns=turn["delivery_ns"],
                response_ns=turn["response_ns"],
                completed_ns=duration if complete else None,
                censored_ns=None if complete else duration,
            )
        )
    observed = sum(
        components.get(k, 0)
        for k in ("request_ack", "response_wait", "response_delivery")
    )
    require(
        observed
        == sum(
            t["completed_ns"] if t["completed_ns"] is not None else t["censored_ns"]
            for t in turns
        ),
        "request clock mismatch",
    )
    elapsed = clock["elapsed_ns"]
    return dict(
        full_ns=full,
        review_ns=result["review_ns"],
        elapsed_ns=elapsed,
        ceiling_ns=clock["ceiling_ns"],
        bounded_ns=min(elapsed, clock["ceiling_ns"]) if elapsed is not None else None,
        overrun_ns=clock["overrun_ns"],
        components_ns=components,
        request_ns=observed,
        turns=turns,
    )


def assess(raw, result):
    """Call only after trials.verify. A pause concerns future dispatch alone."""
    require(
        raw["schema"] == "trial-session/1"
        and result["schema"] == "trial-result/1"
        and result["receipt"] == fingerprint(raw),
        "unmatched trial receipt",
    )
    signals = set()
    if raw["synthetic"]:
        signals.add("synthetic")
    if raw["invalid"]:
        signals.add("invalid_session")
    if any(e["event"] == "interrupted" for e in raw["events"]):
        signals.add("interrupted")
    if any(t.get("interrupted") for t in raw["tools"]):
        signals.add("worker_interruption")
    if result["evaluation_error"]:
        signals.add("evaluation_error")
    meta = raw["metadata"]
    if "failure" in meta:
        failure = meta["failure"]
        signals.add(
            _FAILURES.get(failure, "provider_incident")
            if isinstance(failure, str)
            else "provider_incident"
        )
    timing = _timing(raw, result)
    capacity = _capacity(meta, len(timing["turns"]), signals)
    return dict(
        schema="interference/1",
        result=fingerprint(result),
        receipt=result["receipt"],
        synthetic=raw["synthetic"],
        status=raw["status"],
        valid=result["valid"],
        graded=result["graded"],
        accepted=result["accepted"],
        incomplete=raw["incomplete"],
        capacity=capacity,
        timing=timing,
        signals=sorted(signals),
        recommendation="pause" if signals or not result["valid"] else "continue",
    )


def summarize(rows):
    """Pass one assessment per attempted slot in order, None for a missing receipt."""
    rows = list(rows)
    attempts = [r for r in rows if r is not None]
    require(
        all(r["schema"] == "interference/1" for r in attempts)
        and len({r["receipt"] for r in attempts}) == len(attempts),
        "wrong or duplicate assessment",
    )
    missing = len(rows) - len(attempts)
    valid = [r for r in attempts if r["valid"] and not r["synthetic"]]
    scored = [r for r in valid if r["graded"]]
    turns = [t for r in valid for t in r["timing"]["turns"]]
    return dict(
        attempted=len(rows),
        missing=missing,
        synthetic=sum(r["synthetic"] for r in attempts),
        valid=len(valid),
        invalid=sum(not r["valid"] and not r["synthetic"] for r in attempts),
        scored=len(scored),
        accepted=sum(r["accepted"] for r in scored),
        timeouts=sum(r["status"] == "timeout" for r in valid),
        signals=dict(Counter(s for r in attempts for s in r["signals"])),
        invalid_overhead_ns=sum(
            r["timing"]["full_ns"] + r["timing"]["review_ns"]
            for r in attempts
            if not r["valid"] and not r["synthetic"]
        ),
        elapsed_ns=describe(r["timing"]["elapsed_ns"] for r in valid),
        request_ns=describe(r["timing"]["request_ns"] for r in valid),
        completed_ns=describe(t["completed_ns"] for t in turns),
        censored_ns=[t["censored_ns"] for t in turns if t["censored_ns"] is not None],
        recommendation="pause"
        if not rows
        or missing
        or any(r["recommendation"] != "continue" for r in attempts)
        else "continue",
    )
