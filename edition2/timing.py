"""Derive observables from closed records, never from hidden reasoning."""

from collections import Counter
from edition2.checkpoints import require, CAP
from edition2.agreement import ratio
from campaigns.archive import fingerprint


def observations(record, task):
    events = record["events"]
    first = next((e["ns"] for e in events if e["event"] == "opened"), None)
    (stop,) = [e["ns"] for e in events if e["event"] == "stop"]
    rows = []
    waiting = None
    parsing = Counter()
    for e in events:
        event = e["event"]
        if event == "preflight":
            waiting = {"preflight": e["ns"]}
        if waiting is None:
            continue
        if event in ("request_sent", "request_accepted", "first_visible", "action"):
            require(event not in waiting, "duplicate response timing")
            waiting[event] = e["ns"]
        if "parse" in e:
            require("action" in waiting, "parse without action")
            waiting["status"] = e["parse"]
            parsing[e["parse"]] += 1
            rows.append(waiting)
            waiting = None
    if waiting is not None and "request_sent" in waiting:
        rows.append(dict(waiting, status="outstanding"))
    elapsed = stop - first if first is not None else None
    for r in rows:
        for key, a, b in [
            ("setup_ns", "preflight", "request_sent"),
            ("ack_ns", "request_sent", "request_accepted"),
            ("visible_ns", "request_accepted", "first_visible"),
            ("delivery_ns", "first_visible", "action"),
            ("response_ns", "request_accepted", "action"),
        ]:
            r[key] = r[b] - r[a] if a in r and b in r else None
        r["outstanding_ns"] = (
            stop - r["request_sent"] if r["status"] == "outstanding" else None
        )
    stamps = [s["ns"] for s in record["submissions"]]
    require(
        stamps == sorted(stamps)
        and all(0 <= s < CAP[task] * 1000000 and s <= elapsed for s in stamps),
        "late or disordered submission",
    )
    if first is not None:
        timed = [
            (e["ns"] - first, e["source"])
            for e in events
            if e["event"] == "submission" and e["ns"] - first < CAP[task] * 1000000
        ]
        require(
            timed == [(s["ns"], s["source"]) for s in record["submissions"]],
            "timestamp discrepancy",
        )
    failures = parsing.total() - parsing["ok"]
    return dict(
        turns=rows,
        closed=parsing.total(),
        malformed=failures,
        malformed_rate=ratio(failures, parsing.total()),
        classes=dict(parsing),
        elapsed_ns=elapsed,
        overrun_ns=max(0, elapsed - CAP[task] * 1000000)
        if elapsed is not None
        else None,
        first_submission_ns=stamps[0] if stamps else None,
        correction_ns=elapsed - stamps[0] if stamps else None,
    )


def navigation(messages, tools):
    """Unique delivered lines under a stable path, line and content key.

    Use the exact response index recorded by the controller. Search snippets and read
    responses share one exposure set. Never reconstruct an unseen truncated line.
    """
    exposed = Counter()
    actions = Counter()
    pages = 0
    payload = 0
    per_tool = []
    for tool in tools:
        op = tool["action"]
        actions[op] += 1
        i = tool["response_index"]
        require(
            0 < i < len(messages)
            and messages[i]["role"] == "user"
            and messages[i - 1]["role"] == "assistant",
            "wrong response index",
        )
        reply = messages[i]["content"]
        require(
            tool["bytes"] == len(reply.encode())
            or (reply == "[empty]" and tool["bytes"] == 0),
            "response mismatch",
        )
        payload += tool["bytes"]
        new = repeat = 0
        if (
            op in ("read", "search")
            and tool["bytes"]
            and not reply.startswith("input error:")
        ):
            if tool["offset"] or "[continued at offset " in reply:
                pages += 1
            else:
                for number, line in enumerate(reply.splitlines(), 1):
                    if op == "search":
                        path, num, line = line.split(":", 2)
                        number = int(num)
                    else:
                        path = tool["paths_read"][0]
                    key = (path, number, fingerprint(line))
                    if exposed[key]:
                        repeat += 1
                    else:
                        new += 1
                    exposed[key] += 1
        per_tool.append(
            dict(index=i, action=op, unique=new, repeated=repeat, bytes=tool["bytes"])
        )
    return dict(
        actions=dict(actions),
        tools=per_tool,
        retrieved_bytes=payload,
        unique=len(exposed),
        repeated=exposed.total() - len(exposed),
        excluded_pages=pages,
        fixed_bytes=sum(
            len(m["content"].encode()) for m in messages[:2] if m["role"] != "assistant"
        ),
    )


def cause(record, review=None):
    """Only allow evidence-backed, independently assigned causes."""
    if record["invalid"]:
        return (
            "infrastructure"
            if record["invalid"] in ("OSError", "InfrastructureError")
            else "service_or_controller"
        )
    if review is None:
        return "unresolved"
    require(
        review["receipt"] == fingerprint(record)
        and review["reviewer"]
        and review["evidence"]
        and review["counterexample"]
        and review["cause"]
        in (
            "architecture",
            "complexity",
            "model",
            "infrastructure",
            "mixed",
            "unresolved",
        ),
        "cause requires independently discriminating evidence",
    )
    return review["cause"]
