"""Structural replay against an independent anchor. No client or grader calls."""

from campaigns.archive import canonical, check_id, fingerprint, identity
from execution.subscription import (
    normalized,
    guard,
    ProviderError,
    check_partial_update,
    check_windows,
)
from .grading import validate_verdict
from .release import mirrored, pinned, released, snapshot_evidence, verify_config
from .session import accounting, instructions_for, observations, stage_for
from .workspace import (
    EDITS,
    GUIDE,
    PAGE,
    PAGES,
    InputError,
    commands,
    decode,
    input_error,
    require,
)


def _processes(db, raw):
    processes = raw["processes"]
    cursor = 0
    seen = set()
    for tool in raw["tools"]:
        refs = tool["processes"]
        op = tool["action"]
        if op in EDITS or op in PAGES:
            require(refs == [], "unexpected native execution")
            continue
        files = db.snapshot(tool["before"])
        try:
            expected = commands(files, op)
        except InputError as exc:
            require(
                tool.get("error") is True
                and not tool.get("interrupted")
                and refs == []
                and tool["before"] == tool["after"]
                and raw["transcript"][tool["response_index"]]["content"]
                == input_error(exc),
                "native input error mismatch",
            )
            continue
        require(
            not tool.get("error")
            and len(refs) <= len(expected)
            and refs == list(range(cursor, cursor + len(refs))),
            "process references",
        )
        output = []
        for index, argv in zip(refs, expected):
            p = processes[index]
            require(
                p["command"] == argv
                and p["source"] == tool["before"]
                and p["container"]
                and p["container"] not in seen
                and p["image"]
                and type(p["exit"]) is int
                and type(p["wall_ms"]) is int
                and p["wall_ms"] >= 0
                and p["reason"] in (None, "timeout", "output_limit")
                and all(
                    type(p[k]) is int and p[k] >= 0
                    if p["reason"] is None
                    else p[k] is None
                    for k in ("cpu_ns", "peak_bytes")
                ),
                "process mismatch",
            )
            seen.add(p["container"])
            output.append(
                f"{argv} exit={p['exit']} limit={p['reason']}\n"
                + p["stdout"]
                + p["stderr"]
            )
        cursor += len(refs)
        if tool.get("interrupted"):
            require(
                len(refs) < len(expected)
                and tool["prefix"] == fingerprint([processes[index] for index in refs]),
                "interrupted process prefix",
            )
            continue
        if len(refs) < len(expected):
            output.append("incomplete: timed out")
        require(
            raw["transcript"][tool["response_index"]]["content"]
            == "\n".join(output)[:PAGE],
            "native reply",
        )
    require(cursor == len(processes), "orphan process")


def _turns(raw, reg, limit):
    """Consume the event stream once, retaining boundaries of persisted steps."""
    events = raw["events"]
    require(
        events[0] == dict(event="start", ns=0)
        and events[-2]["event"] == "stop"
        and events[-1]["event"] == "closed"
        and all(type(e["ns"]) is int for e in events),
        "open receipt",
    )
    invalid = raw["invalid"]
    live = reg is not None
    messages = raw["transcript"]
    usage = raw["usage"]
    original = raw["raw_usage"]
    require(len(usage) == len(original), "request count")
    i = 1

    def at(name):
        return events[i]["event"] == name

    def take(name, **fields):
        nonlocal i
        e = events[i]
        require(
            at(name) and all(e[k] == v for k, v in fields.items()), "event mismatch"
        )
        i += 1
        return e

    deadline = take("opened")["ns"] + limit if at("opened") else None
    prior = {}
    seen_turns = set()
    seen_items = set()
    steps = []
    actions = 0
    done = False
    count = 0
    native_interruption = False
    while at("preflight"):
        require(deadline is not None and not done, "unexpected request")
        if take("preflight")["ns"] >= deadline:
            break
        if not at("request_sent"):
            break
        take("request_sent")
        if not at("request_accepted"):
            break
        ack = take("request_accepted")
        if live:
            thread = raw["metadata"]["thread"]
            turn = ack["turn"]
            require(
                thread
                and thread == ack["thread"]
                and isinstance(turn, str)
                and turn
                and turn not in seen_turns,
                "request identity",
            )
            seen_turns.add(turn)
        visible = take("first_visible") if at("first_visible") else None
        if visible and live:
            require(
                visible["turn"] == turn
                and visible["item"]
                and visible["item"] not in seen_items,
                "visible identity",
            )
        if not at("action"):
            break
        message = messages[2 + 2 * actions]
        text = message["content"]
        require(
            message["role"] == "assistant" and isinstance(text, str), "step mismatch"
        )
        digest = identity(text.encode())
        require(take("action")["digest"] == digest, "step mismatch")
        if live:
            source = original[actions]
            item = source["item"]
            require(
                isinstance(item, str)
                and item
                and item not in seen_items
                and (not visible or visible["item"] == item),
                "message identity",
            )
            seen_items.add(item)
            rebuilt, row = normalized(
                source["total"], prior, turn, reg["conditions"]["model"], reg["tariff"]
            )
            rebuilt.update(thread=thread, item=item, action=digest)
            require(
                source["total"]
                and source["total"] != prior
                and canonical([rebuilt, row]) == canonical([source, usage[actions]]),
                "usage mismatch",
            )
            prior = source["total"]
        actions += 1
        kind, item = decode(text)
        if at("interrupted") or take("controller", parse=kind)["ns"] >= deadline:
            break
        if item is None:
            take("recovery")
        elif item["action"] in ("submit", "finish"):
            if at("interrupted") or take("submission")["ns"] >= deadline:
                break
            count += 1
            done = count == 3 or item["action"] == "finish"
        else:
            op = item["action"]
            if take(stage_for(op), op=op)["ns"] >= deadline:
                break
            if at("interrupted"):
                native_interruption = op not in EDITS and op not in PAGES
                break
            take("saved")
        steps.append(i)
    timeout = at("timeout")
    if timeout:
        require(not done and deadline is not None, "unexpected timeout")
        stamp = take("timeout")["ns"]
        require(not live or stamp >= deadline, "premature timeout")
    interrupted = at("interrupted")
    if interrupted:
        require(invalid and take("interrupted")["reason"] == invalid, "interruption")
    require(
        i == len(events) - 2 and len(usage) == (actions if live else 0), "event count"
    )
    late = deadline is not None and events[-2]["ns"] >= deadline
    require(
        len(messages) == 2 + 2 * len(steps) + (actions - len(steps))
        and (actions == len(steps) or interrupted or late),
        "unmatched action",
    )
    require(
        raw["status"] == ("invalid" if invalid else "submitted" if done else "timeout")
        and raw["incomplete"] is bool(invalid or timeout)
        and (
            invalid or deadline is not None and (done or late or (timeout and not live))
        )
        and (not raw["partial_response"] or raw["incomplete"]),
        "inconsistent closure",
    )
    return steps, native_interruption


def verify(db, digest):
    try:
        return _verify(db, digest)
    except (KeyError, IndexError, TypeError, AttributeError) as exc:
        raise ValueError("malformed trial evidence") from exc


def access(raw, conditions):
    """Corroborate the observed live channel before admitting an intact result."""
    if raw["invalid"]:
        return
    meta = raw["metadata"]
    require(
        meta["thread"] and meta["ephemeral"] is True and meta["limits"],
        "unverified client",
    )
    require(
        meta["isolation"]
        == dict(
            model=conditions["model"],
            modelProvider="openai",
            isolatedDynamicTools=True,
            instructionSources=[],
            reasoningEffort=conditions["reasoning"],
            serviceTier=conditions["service"],
            sandbox=dict(type="readOnly", networkAccess=False),
        ),
        "isolation drift",
    )
    samples = meta["included"]
    service = check_id(conditions["service_identity"])
    require(
        meta["service"] == service and samples and samples[0]["service"] == service,
        "service mismatch",
    )
    require(
        all(sample.get("service") == service for sample in samples[:-1]),
        "observable service drift",
    )
    indexes = [s["index"] for s in samples]
    require(
        indexes
        and all(type(i) is int and 0 <= i < len(meta["limits"]) for i in indexes)
        and indexes == sorted(set(indexes))
        and all(s["allowed"] is True and s["consistent"] is True for s in samples),
        "unconfirmed included usage",
    )
    sent = [e["capacity"] for e in raw["events"] if e["event"] == "request_sent"]
    require(
        all(s.get("service") == service for s in samples[1 : 1 + len(sent)]),
        "request service drift",
    )
    require(
        len(samples) == len(sent) + 1
        or (len(samples) == len(sent) + 2 and raw.get("incomplete") is True),
        "unlinked capacity read",
    )
    require(
        all(type(i) is int for i in sent) and sent == indexes[1 : 1 + len(sent)],
        "missing capacity samples",
    )
    partial = set()
    if "rechecks" in meta:
        require(
            conditions.get("capacity_confirmation") == "direct-recheck/1"
            and meta["rechecks"],
            "unregistered recheck",
        )
    require("withheld" not in meta and "failure" not in meta, "withheld response")
    previous = -1
    for check in meta.get("rechecks", []):
        i = check["notification"]
        capacity = check["capacity"]
        require(type(capacity) is int and capacity in sent, "orphan recheck")
        pos = sent.index(capacity)
        accepted = [e for e in raw["events"] if e["event"] == "request_accepted"][pos]
        actions = [e for e in raw["events"] if e["event"] == "action"]
        require(
            pos < len(actions)
            and pos < len(raw["usage"])
            and raw["usage"][pos]["request"] == accepted["turn"],
            "undelivered turn",
        )
        end = actions[pos]["ns"]
        opened = next((e["ns"] for e in raw["events"] if e["event"] == "opened"), None)
        require(
            opened is not None and end < opened + raw["timing"]["ceiling_ns"],
            "late recheck",
        )
        bound = indexes[pos + 2] if pos + 2 < len(indexes) else len(meta["limits"])
        require(
            type(i) is int
            and previous < capacity < i
            and i + 1 < bound
            and check["turn"] == accepted["turn"]
            and check["confirmed"] is True
            and type(check["confirmed_utc_ns"]) is int
            and raw["started_utc_ns"] + accepted["ns"] - 10**9
            <= check["confirmed_utc_ns"]
            <= raw["started_utc_ns"] + end + 10**9
            and type(check["duration_ns"]) is int
            and 0 <= check["duration_ns"] <= end - accepted["ns"]
            and canonical(check["direct"])
            == canonical(dict(index=i + 1, allowed=True, consistent=True)),
            "unconfirmed update",
        )
        previous = i + 1
        partial.add(i)
    for i, limits in enumerate(meta["limits"]):
        try:
            (check_partial_update if i in partial else guard)(meta["account"], limits)
            if conditions.get("capacity_confirmation") == "direct-recheck/1":
                at = raw["started_utc_ns"]
                if i in sent:
                    at += [e for e in raw["events"] if e["event"] == "request_sent"][
                        sent.index(i)
                    ]["ns"]
                check_windows(meta["limits"][: i + 1], at)
        except ProviderError as exc:
            raise ValueError("subscription guard failed") from exc
    for check in meta.get("rechecks", []):
        try:
            check_windows(
                meta["limits"][check["capacity"] : check["notification"] + 2],
                check["confirmed_utc_ns"],
            )
        except ProviderError as exc:
            raise ValueError("inconsistent quota window") from exc
    if conditions["image"].startswith("sha256:"):
        require(
            all(p["image"] == conditions["image"] for p in raw["processes"]),
            "worker drift",
        )


def _verify(db, digest):
    result = db.load(digest, "trial-result/1")
    raw = db.load(result["receipt"], "trial-session/1")
    authority = raw["authority"]
    require(raw["synthetic"] is (authority is None), "wrong provenance")
    reg = None
    if authority is not None:
        cfg, reg, release = released(db, authority, historical=True)
        if reg["neutral"] and release["index"] == 1:
            from .release import earlier_exercise

            earlier_exercise(db, release)
        access(raw, reg["conditions"])
        start = db.load(pinned(db, "start", authority), "trial-start/1")
        require(
            pinned(db, "receipt", authority) == digest
            and pinned(db, "receipt", fingerprint([authority, "raw"]))
            == result["receipt"]
            and start["authority"] == authority
            and check_id(start["nonce"])
            and release["configuration"] == raw["configuration"]
            and result["graded"]
            is (not reg["neutral"] and result["evaluation_error"] is None)
            and (not reg["neutral"] or not result["judgments"]),
            "wrong release",
        )
    else:
        cfg = verify_config(db, db.load(raw["configuration"], "trial-config/1"))
    messages = raw["transcript"]
    guide = reg["conditions"]["guide"] if reg else GUIDE
    require(
        messages[:2]
        == [
            dict(role="developer", content=instructions_for(cfg, guide)),
            dict(role="user", content=cfg["prompt"]),
        ],
        "prompt mismatch",
    )
    events = raw["events"]
    subs = raw["submissions"]
    limit = cfg["minutes"] * 60 * 10**9
    boundaries, native_interruption = _turns(raw, reg, limit)
    if native_interruption:
        boundaries.append(len(events) - 2)
    _processes(db, raw)
    derived = observations(events, raw["tools"], messages, subs, limit)
    require(
        all(canonical(raw[k]) == canonical(v) for k, v in derived.items()),
        "derived measures",
    )
    require(
        accounting(
            raw["usage"],
            raw["incomplete"],
            raw["metadata"].get("outside_tariff", False),
        )
        == raw["accounting"],
        "accounting",
    )
    opened = next((e["ns"] for e in events if e["event"] == "opened"), None)
    stamps = [
        (e["ns"] - opened, e["source"])
        for e in events
        if e["event"] == "submission" and e["ns"] - opened < limit
    ]
    require(
        len(subs) <= 3 and stamps == [(s["ns"], s["source"]) for s in subs],
        "submission timing",
    )
    key = raw["journal"]
    snapshots = {cfg["source"], raw["source"]}
    current = raw["source"]
    remaining = list(subs)
    tools = list(raw["tools"])
    for i in range(len(boundaries), 0, -1):
        if authority:
            require(
                pinned(db, "receipt", fingerprint([authority, "step", i])) == key,
                "unpinned step",
            )
        step = db.load(key, "trial-step/1")
        end = boundaries[i - 1]
        unfinished = native_interruption and i == len(boundaries)
        require(
            step["events"] == events[max(0, end - 8) : end]
            and step["usage"] == raw["usage"][i - 1 : i],
            "step journal mismatch",
        )
        require(
            messages[2 * i] == dict(role="assistant", content=step["action"])
            and (
                step["reply"] is None
                if unfinished
                else messages[2 * i + 1] == dict(role="user", content=step["reply"])
            )
            and step["submissions"] == remaining
            and step["source"] == current,
            "step mismatch",
        )
        kind, item = decode(step["action"])
        if item and item["action"] in ("submit", "finish"):
            candidate = remaining.pop()
            require(
                step["reply"] == "Saved without grading feedback."
                and step["tool"] is None
                and candidate["answer"] == identity(item["answer"].encode())
                and candidate["source"] == step["source"],
                "wrong submission",
            )
            if authority:
                mirrored(db, candidate["answer"], allow_empty=True)
            else:
                db.read(candidate["answer"])
        elif item:
            require(
                tools
                and tools[-1] == step["tool"]
                and events[end - 2]["source"] == tools[-1]["before"]
                and tools[-1]["after"] == step["source"]
                and tools[-1]["action"] == item["action"],
                "wrong tool response",
            )
            entry = tools.pop()
            if unfinished:
                require(
                    entry["interrupted"] == events[end - 1]["reason"] == raw["invalid"]
                    and entry["response_index"] is None
                    and entry["bytes"] == 0,
                    "unbound native interruption",
                )
            else:
                require(
                    not entry.get("interrupted")
                    and events[end - 1]["source"] == entry["after"]
                    and entry["response_index"] == 2 * i + 1
                    and (
                        entry["bytes"] == len(step["reply"].encode())
                        or (not entry["bytes"] and step["reply"] == "[empty]")
                    ),
                    "tool reply mismatch",
                )
            require(
                entry["before"] == entry["after"]
                or (
                    item["action"] in EDITS
                    and not cfg["readonly"]
                    and not entry.get("error")
                ),
                "unauthorized change",
            )
            current = entry["before"]
        else:
            require(
                step["tool"] is None
                and step["reply"]
                == f"Invalid action ({kind}). Return one JSON object.",
                "recovery mismatch",
            )
        snapshots.add(step["source"])
        key = step["previous"]
    require(
        not key and not remaining and not tools and current == cfg["source"],
        "broken journal",
    )
    for source in snapshots:
        if authority:
            snapshot_evidence(db, source)
        else:
            db.snapshot(source)
    judgments = result["judgments"]
    require(
        type(result["graded"]) is bool
        and type(result["review_ns"]) is int
        and result["review_ns"] >= 0
        and len(judgments) <= len(subs)
        and (not judgments or result["graded"] or result["evaluation_error"])
        and (not result["graded"] or result["evaluation_error"] is None)
        and (not result["graded"] or len(judgments) == len(subs)),
        "grade count",
    )
    correct = []
    for candidate, verdict in zip(subs, judgments):
        validate_verdict(db, authority, candidate, verdict)
        if verdict["accepted"]:
            correct.append(candidate["ns"])
    valid = raw["invalid"] is None and result["evaluation_error"] is None
    accepted = bool(valid and judgments and judgments[-1]["accepted"])
    require(
        result["valid"] is valid
        and result["accepted"] is accepted
        and result["first_correct_ns"]
        == (min(correct, default=None) if valid else None)
        and result["lost"] is bool(valid and correct and not accepted)
        and result["corrections"] == max(0, len(subs) - 1),
        "grade mismatch",
    )
    return result
