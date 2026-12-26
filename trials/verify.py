"""Structural replay against an independent anchor. No client or grader calls."""

from campaigns.archive import canonical, check_id, fingerprint, identity
from execution.subscription import (
    message_key,
    normalized,
    guard,
    ProviderError,
    check_limit_fields,
    check_partial_update,
    check_windows,
    same_partial_update,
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


def _public_item(frames, item, phase, text, limit):
    require(
        isinstance(text, str)
        and text
        and isinstance(item, str)
        and item
        and isinstance(frames, list)
        and len(frames) == 3,
        "phased item",
    )
    last = 0
    for f, kind in zip(frames, ("start", "delta", "complete")):
        require(
            f["kind"] == kind
            and f["key"] == message_key(item)
            and type(f["ns"]) is type(f["end_ns"]) is type(f["count"]) is int
            and last <= f["ns"] <= f["end_ns"] <= limit
            and 1 <= f["count"] <= len(text)
            and (f["count"] > 1 or f["ns"] == f["end_ns"]),
            "phased frame",
        )
        keys = {"kind", "key", "ns", "end_ns", "count"}
        if kind != "delta":
            keys.add("phase")
            require(f["phase"] == phase and f["count"] == 1, "phase label")
        if kind == "complete":
            keys.add("completion")
            require(f["completion"] == message_key(text), "completion drift")
        require(set(f) == keys, "unexpected frame fields")
        last = f["end_ns"]


def _prefixes(raw, reg):
    meta = raw["metadata"]
    records = meta.get("commentary", {})
    errors = meta.get("phase_error")
    enabled = reg and reg["conditions"].get("terminal_action") in (
        "matched-echo/1",
        "matched-echo/2",
    )
    if not enabled:
        require(
            "commentary" not in meta and "phase_error" not in meta,
            "unregistered phases",
        )
        return {}
    require(
        isinstance(records, dict) and ("commentary" not in meta or records),
        "empty phase record",
    )
    require(
        ("phase_error" in meta) == (meta.get("failure") == "message phase conflict"),
        "phase failure",
    )
    if "phase_error" in meta:
        end = raw["events"][-3]
        require(
            raw["invalid"] == "ProviderError"
            and raw["incomplete"]
            and end["event"] == "interrupted"
            and errors["reason"]
            in (
                "unbound_commentary",
                "phase_changed",
                "unsupported_phase",
                "missing_terminal",
                "unbound_terminal",
                "different_actions",
            )
            and set(errors) == {"turn", "reason", "frames", "completion"}
            and isinstance(errors["frames"], list)
            and 1 <= len(errors["frames"]) <= 3
            and (errors["completion"] is None or isinstance(errors["completion"], str))
            and errors["turn"]
            == [e["turn"] for e in raw["events"] if e["event"] == "request_accepted"][
                -1
            ]
            and errors["turn"] not in {r["request"] for r in raw["raw_usage"]},
            "phase hold",
        )
    if reg["conditions"].get("terminal_action") != "matched-echo/2":
        require(
            all(
                "additional" not in v and v["answer"][0]["phase"] == "final_answer"
                for v in records.values()
            ),
            "historical handoff",
        )
    else:
        require(
            all(_prefix_bytes(v) <= 2**24 for v in records.values()), "commentary bytes"
        )
    return records


def _prefix_bytes(record):
    if not record:
        return 0
    return sum(
        len(n["text"].encode("utf8", "surrogatepass"))
        for n in [record, *record.get("additional", [])]
    )


def _prefix(record, ack, visible, end, seen):
    require(
        set(record) - {"additional"} == {"item", "text", "frames", "terminal", "answer"}
        and isinstance(record["answer"], list)
        and record["answer"]
        and visible
        and record["item"] == visible["item"]
        and isinstance(record["terminal"], str)
        and record["terminal"]
        and record["terminal"] != record["item"]
        and record["terminal"] not in seen,
        "phase identity",
    )
    _public_item(
        record["frames"], record["item"], "commentary", record["text"], end - ack["ns"]
    )
    delta = record["frames"][1]
    following = delta["end_ns"] if delta["count"] > 1 else record["frames"][2]["ns"]
    origin = max(ack["ns"], visible["ns"] - following)
    require(
        origin + delta["ns"] <= visible["ns"]
        and origin + record["frames"][-1]["ns"] <= end,
        "phase visibility",
    )
    seen.add(record["item"])
    extra = record.get("additional", [])
    require(
        isinstance(extra, list)
        and ("additional" not in record or 1 <= len(extra) <= 6),
        "commentary count",
    )
    last = record["frames"][-1]["ns"]
    for note in extra:
        require(
            set(note) == {"item", "text", "frames"} and note["item"] not in seen,
            "repeated commentary",
        )
        _public_item(
            note["frames"], note["item"], "commentary", note["text"], end - origin
        )
        require(
            note["frames"][0]["ns"] >= last
            and decode(record["text"])[1] is not None
            and decode(note["text"])[1] == decode(record["text"])[1],
            "commentary drift",
        )
        seen.add(note["item"])
        last = note["frames"][-1]["ns"]
    first = record["answer"][0]
    require(
        first["ns"] >= last
        and first["phase"] in ("commentary", "final_answer")
        and (first["phase"] != "commentary" or len(extra) < 6)
        and record["terminal"] not in seen,
        "handoff order",
    )
    return origin


def _echo(record, text, elapsed):
    if record["answer"][0]["phase"] == "commentary":
        _public_item(record["answer"], record["terminal"], "commentary", text, elapsed)
        left = decode(record["text"])[1]
        return left is not None and left == decode(text)[1]
    return _terminal(record, text, elapsed)


def _terminal(record, text, elapsed):
    _public_item(record["answer"], record["terminal"], "final_answer", text, elapsed)
    require(
        record["answer"][0]["ns"] >= record["frames"][-1]["ns"], "overlapping phases"
    )
    left = decode(record["text"])[1]
    return left is not None and left == decode(text)[1]


def _start_order(raw, reg):
    meta = raw["metadata"]
    if not reg or reg["conditions"].get("start_order") != "bound-lifecycle/1":
        require("start_order" not in meta, "unregistered startup evidence")
        return
    events = raw["events"]
    rows = meta.get("start_order", [])
    starts = [i for i, e in enumerate(events) if e["event"] == "request_sent"]
    require(isinstance(rows, list) and len(rows) == len(starts), "request ledger")
    seen = set()
    for row, i in zip(rows, starts):
        frames = row["frames"]
        end = events[i + 1]
        reply = row["reply"]
        require(
            set(row) == {"frames", "reply"}
            and isinstance(frames, list)
            and len(frames) <= 9
            and (reply is None or check_id(reply)),
            "startup record",
        )
        last = 0
        denied = False
        for j, frame in enumerate(frames):
            require(
                set(frame) == {"method", "kind", "turn", "thread", "has_id", "ns"}
                and frame["method"]
                in (
                    "item/started",
                    "item/completed",
                    "item/agentMessage/delta",
                    "thread/tokenUsage/updated",
                    "turn/completed",
                )
                and frame["kind"] in (None, "userMessage", "reasoning", "agentMessage")
                and all(
                    frame[k] is None or check_id(frame[k]) for k in ("thread", "turn")
                )
                and type(frame["has_id"]) is bool
                and type(frame["ns"]) is int
                and last <= frame["ns"] <= end["ns"] - events[i]["ns"]
                and not denied,
                "startup frame",
            )
            last = frame["ns"]
            denied = (
                j >= 8
                or frame["has_id"]
                or frame["method"] not in ("item/started", "item/completed")
                or frame["kind"] not in ("userMessage", "reasoning")
                or not frame["thread"]
                or frame["thread"] != message_key(meta["thread"])
                or not frame["turn"]
                or frame["turn"] in seen
                or frame["turn"] != frames[0]["turn"]
            )
        if end["event"] == "request_accepted":
            require(
                not denied
                and reply == message_key(end["turn"])
                and all(f["turn"] == reply for f in frames),
                "ack binding",
            )
            seen.add(reply)
        else:
            require(
                raw["incomplete"] and end["event"] in ("interrupted", "timeout"),
                "unbound start",
            )
            failure = meta.get("failure")
            if end["event"] == "timeout":
                require(
                    not denied and reply is None and failure is None,
                    "unexpected timed reply",
                )
            elif denied:
                require(
                    failure == "unexpected turn event" and reply is None,
                    "unbound event",
                )
            elif reply in seen:
                require(failure == "invalid turn id", "reused reply")
            elif reply is not None:
                require(
                    frames
                    and reply != frames[0]["turn"]
                    and failure == "early turn mismatch",
                    "unbound reply",
                )
            else:
                require(
                    failure not in ("unexpected turn event", "early turn mismatch"),
                    "false startup rejection",
                )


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
    prefixes = _prefixes(raw, reg)
    _start_order(raw, reg)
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
        prefix = prefixes.get(turn) if live else None
        if prefix is not None:
            origin = _prefix(prefix, ack, visible, events[i]["ns"], seen_items)
        if not at("action"):
            if prefix is not None:
                require(raw["incomplete"], "phase without action")
                failure = raw["metadata"].get("phase_error", {})
                frames = prefix["answer"]
                require(frames[0]["ns"] >= prefix["frames"][-1]["ns"], "phase overlap")
                incident = raw["metadata"].get("message_incident") or failure
                if incident:
                    require(
                        canonical(frames) == canonical(incident["frames"]),
                        "terminal evidence mismatch",
                    )
                elif frames[-1]["kind"] == "complete":
                    require(
                        _echo(
                            prefix, raw["partial_response"], events[i]["ns"] - origin
                        ),
                        "terminal discrepancy",
                    )
                else:
                    partial = raw["partial_response"]
                    require(len(frames) == 1 + bool(partial), "partial terminal")
                    for frame, kind in zip(frames, ("start", "delta")):
                        require(
                            frame["kind"] == kind
                            and frame["key"] == message_key(prefix["terminal"])
                            and type(frame["ns"])
                            is type(frame["end_ns"])
                            is type(frame["count"])
                            is int
                            and 0
                            <= frame["ns"]
                            <= frame["end_ns"]
                            <= events[i]["ns"] - origin
                            and (frame["count"] > 1 or frame["ns"] == frame["end_ns"]),
                            "partial timing",
                        )
                    require(
                        frames[0]["phase"] in ("commentary", "final_answer")
                        and frames[0]["count"] == 1
                        and set(frames[0])
                        == {"kind", "key", "phase", "ns", "end_ns", "count"}
                        and (
                            not partial
                            or (
                                frames[1]["ns"] >= frames[0]["ns"]
                                and 1 <= frames[1]["count"] <= len(partial)
                                and set(frames[1])
                                == {"kind", "key", "ns", "end_ns", "count"}
                            )
                        ),
                        "partial frames",
                    )
            break
        message = messages[2 + 2 * actions]
        text = message["content"]
        require(
            message["role"] == "assistant" and isinstance(text, str), "step mismatch"
        )
        digest = identity(text.encode())
        action = take("action")
        require(action["digest"] == digest, "step mismatch")
        if live:
            source = original[actions]
            item = source["item"]
            require(
                isinstance(item, str)
                and item
                and item not in seen_items
                and (
                    item == prefix["terminal"]
                    if prefix is not None
                    else not visible or visible["item"] == item
                ),
                "message identity",
            )
            seen_items.add(item)
            rebuilt, row = normalized(
                source["total"], prior, turn, reg["conditions"]["model"], reg["tariff"]
            )
            rebuilt.update(thread=thread, item=item, action=digest)
            if prefix is not None:
                require(
                    _terminal(prefix, text, action["ns"] - origin), "different actions"
                )
                rebuilt["echo"] = fingerprint(prefix)
            require(
                source["total"]
                and source["total"] != prior
                and canonical([rebuilt, row]) == canonical([source, usage[actions]]),
                "usage mismatch",
            )
            if reg["conditions"].get("terminal_action") in (
                "matched-echo/1",
                "matched-echo/2",
            ):
                require(
                    type(row["input"]) is type(row["output"]) is int
                    and row["output"] > 0
                    and source["total"].get("cachedInputTokens", 0)
                    + source["total"].get("cacheWriteInputTokens", 0)
                    <= source["total"]["inputTokens"]
                    and source["total"].get("reasoningOutputTokens", 0)
                    <= source["total"]["outputTokens"]
                    and all(
                        type(source["total"][k]) is int and source["total"][k] >= 0
                        for k in (
                            "inputTokens",
                            "outputTokens",
                            "cachedInputTokens",
                            "cacheWriteInputTokens",
                            "reasoningOutputTokens",
                        )
                        if k in source["total"]
                    ),
                    "invalid gross totals",
                )
                accounting([row], False, False)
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
    require(
        set(prefixes) <= seen_turns
        and all(isinstance(v, dict) for v in prefixes.values()),
        "unknown commentary",
    )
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


def _message_incident(raw, conditions):
    """Reconstruct the first failed framing rule from the minimal public trace."""
    meta = raw["metadata"]
    version = conditions.get("message_diagnostics")
    phased = conditions.get("terminal_action") in ("matched-echo/1", "matched-echo/2")
    conflict = phased and meta.get("failure") == "message phase conflict"
    if version is None or (meta.get("failure") != "ambiguous message" and not conflict):
        require("message_incident" not in meta, "unexpected message incident")
        return
    if conflict:
        require("message_incident" not in meta, "conflicting incident")
        failure = meta["phase_error"]
        trace = dict(
            schema=version,
            turn=failure["turn"],
            reason=failure["reason"],
            frames=failure["frames"],
            partial=message_key(raw["partial_response"]),
        )
    else:
        trace = meta["message_incident"]
    require(
        version == trace["schema"] == "message-incident/1"
        and set(trace) == {"schema", "turn", "reason", "frames", "partial"}
        and raw["invalid"] == "ProviderError"
        and raw["incomplete"] is True
        and raw["status"] == "invalid"
        and "withheld" not in meta,
        "invalid message incident",
    )
    events = raw["events"]
    interrupted = events[-3]
    visible = events[-4] if events[-4]["event"] == "first_visible" else None
    ack = events[-5] if visible else events[-4]
    partial = raw["partial_response"]
    frames = trace["frames"]
    require(
        interrupted["event"] == "interrupted"
        and ack["event"] == "request_accepted"
        and trace["turn"] == ack["turn"]
        and isinstance(partial, str)
        and trace["partial"] == message_key(partial)
        and isinstance(frames, list)
        and 1 <= len(frames) <= 4,
        "message incident binding",
    )
    previous = {message_key(row["item"]) for row in raw["raw_usage"]}
    prefix = meta.get("commentary", {}).get(trace["turn"])
    previous.update(message_key(v["item"]) for v in meta.get("commentary", {}).values())
    previous.update(
        message_key(n["item"])
        for v in meta.get("commentary", {}).values()
        for n in v.get("additional", [])
    )
    chain = conditions.get("terminal_action") == "matched-echo/2"
    if prefix is not None:
        require(
            frames[0]["ns"] >= prefix["frames"][-1]["ns"]
            and frames[0]["kind"] == "start"
            and frames[0]["phase"] in ("commentary", "final_answer")
            and frames[0]["key"] == message_key(prefix["terminal"]),
            "terminal binding",
        )
    current = None
    started = streamed = completed = False
    earliest_origin = (
        _prefix(prefix, ack, visible, interrupted["ns"], set()) if prefix else ack["ns"]
    )
    label = None
    phase_reason = None
    last = 0
    for index, frame in enumerate(frames):
        kind, key = frame["kind"], frame["key"]
        expected = {"kind", "key", "ns", "end_ns", "count"}
        require(
            kind in ("start", "delta", "complete")
            and (key is None or check_id(key))
            and type(frame["ns"]) is type(frame["end_ns"]) is int
            and last <= frame["ns"] <= frame["end_ns"] <= interrupted["ns"] - ack["ns"]
            and type(frame["count"]) is int
            and frame["count"] >= 1,
            "message incident frame",
        )
        last = frame["end_ns"]
        if kind != "delta":
            expected.add("phase")
            require(
                frame["phase"]
                in ("commentary", "partial_answer", "final_answer", None, "other"),
                "message phase",
            )
        reason = None
        if key is None:
            reason = "invalid_id"
        elif key in previous:
            reason = "reused_id"
        elif current and key != current:
            require(
                not (
                    phased
                    and completed
                    and label == "commentary"
                    and (
                        not chain
                        or _prefix_bytes(prefix)
                        + len(partial.encode("utf8", "surrogatepass"))
                        <= 2**24
                    )
                    and kind == "start"
                    and (
                        (
                            chain
                            and (
                                frame["phase"] == "final_answer"
                                or frame["phase"] == "commentary"
                                and (
                                    not prefix or len(prefix.get("additional", [])) < 5
                                )
                            )
                        )
                        or frame["phase"] == "final_answer"
                        and not prefix
                    )
                ),
                "legal terminal handoff",
            )
            reason = "different_id"
        elif completed:
            reason = "after_completion"
        elif kind == "start":
            if started:
                reason = "duplicate_start"
            elif streamed:
                reason = "late_start"
            started = True
            label = frame["phase"]
        elif kind == "delta":
            require(
                not streamed
                and visible
                and key
                == message_key(prefix["terminal"] if prefix else visible["item"])
                and frame["count"] <= len(partial)
                and (prefix or frame["ns"] <= visible["ns"] - ack["ns"]),
                "message stream",
            )
            # Trace times start after acknowledgement. Visibility is recorded
            # between the first accepted delta and the next message frame.
            following = (
                frame["end_ns"] if frame["count"] > 1 else frames[index + 1]["ns"]
            )
            if not prefix:
                earliest_origin = max(earliest_origin, visible["ns"] - following)
            streamed = True
        else:
            if "completion" not in frame:
                reason = "invalid_text"
            else:
                expected.add("completion")
                value = frame["completion"]
                require(value is None or check_id(value), "message completion")
                if streamed and trace["partial"] != value:
                    reason = "text_mismatch"
                completed = True
        if phased and reason is None and kind != "delta":
            phase = frame["phase"]
            if phase not in (None, "commentary", "final_answer"):
                phase_reason = "unsupported_phase"
            elif kind == "complete":
                if started and phase != label:
                    phase_reason = "phase_changed"
                elif phase == "commentary" and (not started or not streamed):
                    phase_reason = "unbound_commentary"
                elif prefix:
                    if phase not in ("commentary", "final_answer") or not streamed:
                        phase_reason = "unbound_terminal"
                    elif not _echo(
                        dict(prefix, answer=frames[: index + 1]),
                        partial,
                        interrupted["ns"] - earliest_origin,
                    ):
                        phase_reason = "different_actions"
                if (
                    not phase_reason
                    and phase == "commentary"
                    and index == len(frames) - 1
                ):
                    phase_reason = "missing_terminal"
            if phase_reason:
                reason = phase_reason
        require(
            set(frame) == expected
            and (
                frame["count"] == 1
                and frame["end_ns"] == frame["ns"]
                or kind == "delta"
                and not reason
                and frame["count"] > 1
            ),
            "message frame shape",
        )
        require(
            (reason is not None) == (index == len(frames) - 1)
            and (not reason or reason == trace["reason"]),
            "message rejection",
        )
        current = key
    require(
        streamed == bool(partial) and bool(visible) == (streamed or bool(prefix)),
        "message visibility",
    )
    require(earliest_origin + last <= interrupted["ns"], "message timing")
    require(conflict == bool(phase_reason), "incident classification")
    if conflict:
        if kind == "complete":
            require(
                isinstance(failure["completion"], str)
                and frame["completion"] == message_key(failure["completion"]),
                "phase completion",
            )
        else:
            require(failure["completion"] is None, "unexpected completion")


def verify(db, digest):
    try:
        return _verify(db, digest)
    except (KeyError, IndexError, TypeError, AttributeError) as exc:
        raise ValueError("malformed trial evidence") from exc


def access(raw, conditions):
    """Corroborate the observed live channel before admitting an intact result."""
    if raw["invalid"]:
        return
    confirmed_access(raw, conditions, raw["metadata"])


def confirmed_access(raw, conditions, meta):
    """Check direct samples and deliveries. Never grant eligibility for a later turn."""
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
    protocol = conditions.get("capacity_confirmation")
    revalidation = protocol in ("direct-recheck/1", "direct-recheck/2")
    strict = protocol == "direct-recheck/2"
    if strict:
        require(
            type(raw["started_utc_ns"]) is int
            and set(meta["account"]) == {"type", "planType"}
            and all(
                not set(s) - {"index", "allowed", "consistent", "service"}
                for s in samples
            ),
            "unexpected capacity fields",
        )
    if "rechecks" in meta:
        require(
            revalidation and isinstance(meta["rechecks"], list) and meta["rechecks"],
            "unregistered recheck",
        )
    require("withheld" not in meta and "failure" not in meta, "withheld response")
    previous = -1
    for check in meta.get("rechecks", []):
        i = check["notification"]
        capacity = check["capacity"]
        require(type(capacity) is int and capacity in sent, "orphan recheck")
        pos = sent.index(capacity)
        acknowledgments = [e for e in raw["events"] if e["event"] == "request_accepted"]
        require(pos < len(acknowledgments), "unacknowledged recheck")
        accepted = acknowledgments[pos]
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
        paired = "second_notification" in check
        fields = {
            "notification",
            "capacity",
            "turn",
            "direct",
            "confirmed",
            "confirmed_utc_ns",
            "duration_ns",
        }
        if paired:
            fields.update(
                ("second_notification", "notification_ns", "second_notification_ns")
            )
        last = check.get("second_notification", i)
        tolerance = 0 if strict else 10**9
        require(
            set(check) == fields
            and type(i) is int
            and previous < capacity < i
            and type(last) is int
            and last == i + int(paired)
            and last + 1 < bound
            and check["turn"] == accepted["turn"]
            and check["confirmed"] is True
            and type(check["confirmed_utc_ns"]) is int
            and type(check["duration_ns"]) is int
            and 0 <= check["duration_ns"] <= end - accepted["ns"]
            and raw["started_utc_ns"] + accepted["ns"] - tolerance
            <= check["confirmed_utc_ns"] - (check["duration_ns"] if strict else 0)
            and check["confirmed_utc_ns"] <= raw["started_utc_ns"] + end + tolerance
            and canonical(check["direct"])
            == canonical(dict(index=last + 1, allowed=True, consistent=True)),
            "unconfirmed update",
        )
        if paired:
            require(
                protocol == "direct-recheck/2"
                and type(check["notification_ns"]) is int
                and type(check["second_notification_ns"]) is int
                and 0
                <= check["notification_ns"]
                <= check["second_notification_ns"]
                <= end - accepted["ns"] - check["duration_ns"]
                and raw["started_utc_ns"]
                + accepted["ns"]
                + check["second_notification_ns"]
                <= check["confirmed_utc_ns"] - check["duration_ns"]
                and same_partial_update(meta["limits"][i], meta["limits"][last]),
                "inconsistent repeated notification",
            )
        previous = last + 1
        partial.update(range(i, last + 1))
    for i, limits in enumerate(meta["limits"]):
        try:
            if strict:
                check_limit_fields(limits)
            (check_partial_update if i in partial else guard)(meta["account"], limits)
            if revalidation:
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
            start = 0 if strict else check["capacity"]
            check_windows(
                meta["limits"][start : check["direct"]["index"] + 1],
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
    if reg:
        _message_incident(raw, reg["conditions"])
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
