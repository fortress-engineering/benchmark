"""Serial participant turns with monotonic deadlines and post-closure grading."""

from collections import Counter
import secrets
import time

from campaigns.archive import fingerprint, identity
from .grading import validate_verdict
from execution.provider import ProviderError
from execution.subscription import (
    Codex,
    check_partial_update,
    check_windows,
    message_key,
    same_partial_update,
)

from .release import MODEL, approved, verify_config
from .workspace import GUIDE, EDITS, PAGES, Workspace, decode, require


class _Subscription(Codex):
    """Retain visible responses and usage. Never archive private reasoning events."""

    phased = True

    @staticmethod
    def agree(first, last):
        left = decode(first)[1]
        return left is not None and left == decode(last)[1]

    @staticmethod
    def validate_usage(total, row):
        keys = (
            "inputTokens",
            "outputTokens",
            "cachedInputTokens",
            "cacheWriteInputTokens",
            "reasoningOutputTokens",
        )
        if any(
            type(total[k]) is not int or total[k] < 0 for k in keys if k in total
        ) or any(row[k] is None for k in ("input", "output")):
            raise ProviderError("invalid turn usage")
        if (
            row["output"] <= 0
            or total.get("cachedInputTokens", 0) + total.get("cacheWriteInputTokens", 0)
            > total["inputTokens"]
            or total.get("reasoningOutputTokens", 0) > total["outputTokens"]
        ):
            raise ProviderError("invalid turn usage")
        try:
            accounting([row], False, False)
        except ValueError as exc:
            raise ProviderError("invalid turn usage") from exc

    active_turn = None
    pending = None
    capacity_confirmation = "direct-recheck/1"

    def drain_updates(self, deadline):
        # The controller has no outstanding RPC at these boundaries.
        while not self.events.empty():
            packet = self.receive(deadline)
            if "id" in packet or packet.get("method") in {
                "turn/completed",
                "thread/tokenUsage/updated",
                "item/agentMessage/delta",
                "item/started",
                "item/completed",
            }:
                raise ProviderError("provider interruption")

    def close(self):
        try:
            self.active_turn = None
            self.drain_updates(time.monotonic() + 1)
            if self.pending is not None:
                raise ProviderError("cannot confirm included-only capacity")
        finally:
            super().close()

    def check(self, deadline, *, recheck=None):
        index = super().check(deadline, recheck=recheck)
        if self.strict_capacity:
            self.drain_updates(deadline)
            if time.monotonic() >= deadline:
                raise TimeoutError()
        return index

    def before_delivery(self, turn, deadline):
        self.active_turn = None
        if self.pending is None:
            self.drain_updates(deadline)
            return
        check = self.pending
        start = time.monotonic_ns()
        try:
            if turn != check["turn"] or time.monotonic() >= deadline:
                raise ProviderError("cannot confirm included-only capacity")
            index = self.check(deadline, recheck=check)
            last = check.get("second_notification", check["notification"])
            if index != last + 1 or time.monotonic() >= deadline:
                raise ProviderError("cannot confirm included-only capacity")
            if self.strict_capacity:
                # Bind replay to the action clock. Independently verify expiry
                # against the system UTC clock, even if it has advanced.
                check_windows(self.meta["limits"], time.time_ns())
                confirmed = time.monotonic_ns()
                check["confirmed_utc_ns"] = self.utc_origin_ns + confirmed
                check["duration_ns"] = confirmed - start
                check_windows(self.meta["limits"], check["confirmed_utc_ns"])
            else:
                check["confirmed_utc_ns"] = time.time_ns()
                check_windows(
                    self.meta["limits"][check["capacity"] :], check["confirmed_utc_ns"]
                )
            self.drain_updates(deadline)
            if time.monotonic() >= deadline:
                raise ProviderError("cannot confirm included-only capacity")
            check["confirmed"] = True
            self.pending = None
        except TimeoutError as exc:
            raise ProviderError("cannot confirm included-only capacity") from exc
        finally:
            check.setdefault("duration_ns", time.monotonic_ns() - start)

    def before_ack(self, event):
        """Account for early item lifecycle notices without retaining their payloads."""
        params = event.get("params") or {}
        packet = params.get("item") or {}
        kind = packet.get("type") if isinstance(packet, dict) else None
        if kind not in ("userMessage", "reasoning", "agentMessage"):
            kind = None
        row = dict(
            method=event["method"],
            kind=kind,
            thread=message_key(params.get("threadId")),
            turn=message_key(params.get("turnId")),
            has_id="id" in event,
            ns=time.monotonic_ns() - self.sent_origin,
        )
        frames = self.start_record["frames"]
        frames.append(row)
        return (
            len(frames) <= 8
            and not row["has_id"]
            and row["method"] in ("item/started", "item/completed")
            and kind in ("userMessage", "reasoning")
            and row["thread"]
            and row["thread"] == message_key(self.meta["thread"])
            and row["turn"]
            and row["turn"] == frames[0]["turn"]
            and not any(message_key(q["request"]) == row["turn"] for q in self.requests)
        )

    def rpc(self, method, params, deadline):
        if self.strict_capacity and method != "turn/start":
            # Never let a reply waiting before its request grant permission.
            self.drain_updates(deadline)
            if time.monotonic() >= deadline:
                raise TimeoutError()
        if method == "turn/start":
            if self.pending is not None:
                raise ProviderError("cannot confirm included-only capacity")
            self.drain_updates(deadline)
            check_windows(self.meta["limits"], time.time_ns())
            if time.monotonic() >= deadline:
                raise TimeoutError()
            self.mark("request_sent", capacity=self.capacity)
            self.sent_origin = time.monotonic_ns()
            self.start_record = dict(frames=[], reply=None)
            self.meta.setdefault("start_order", []).append(self.start_record)
        result = super().rpc(method, params, deadline)
        if (
            self.strict_capacity
            and method in {"account/read", "account/rateLimits/read"}
            and not isinstance(result, dict)
        ):
            raise ProviderError("cannot confirm included-only capacity")
        if method == "turn/start":
            turn = result["turn"]["id"]
            self.start_record["reply"] = message_key(turn)
            if (
                not isinstance(turn, str)
                or not turn
                or any(row["request"] == turn for row in self.requests)
            ):
                raise ProviderError("invalid turn id")
            if any(
                frame["turn"] != self.start_record["reply"]
                for frame in self.start_record["frames"]
            ):
                raise ProviderError("early turn mismatch")
            self.mark("request_accepted", thread=self.meta["thread"], turn=turn)
            self.accepted_origin = time.monotonic_ns()
            self.active_turn = turn
        return result

    def partial_update(self, event):
        params = event["params"]
        fields = (set(event), set(params))
        limits = self.meta["limits"]
        index = len(limits)
        update = params["rateLimits"]
        self.record_limits(update)
        check_partial_update(self.account, update)
        check_windows(limits, time.time_ns())
        stamp = time.monotonic_ns() - self.accepted_origin
        if self.pending is None:
            self.pending = dict(
                notification=index, capacity=self.capacity, turn=self.active_turn
            )
            self.meta.setdefault("rechecks", []).append(self.pending)
            self.notice_fields = fields
            self.notice_ns = stamp
            return
        check = self.pending
        if (
            not self.strict_capacity
            or "second_notification" in check
            or index != check["notification"] + 1
            or check["turn"] != self.active_turn
            or check["capacity"] != self.capacity
            or fields != self.notice_fields
            or not same_partial_update(limits[index - 1], update)
        ):
            raise ProviderError("cannot confirm included-only capacity")
        check.update(
            second_notification=index,
            notification_ns=self.notice_ns,
            second_notification_ns=stamp,
        )

    def receive(self, deadline):
        if time.monotonic() >= deadline:
            raise TimeoutError()
        event = super().receive(deadline)
        method = event.get("method")
        if self.strict_capacity:
            if "id" in event:
                if (
                    set(event) - {"id", "result", "jsonrpc"}
                    or "result" not in event
                    or event.get("jsonrpc", "2.0") != "2.0"
                ):
                    raise ProviderError("provider interruption")
            elif (
                not isinstance(method, str)
                or not method
                or set(event) - {"method", "params", "jsonrpc", "emittedAtMs"}
                or type(event.get("emittedAtMs", 0)) is not int
                or event.get("emittedAtMs", 0) < 0
                or event.get("jsonrpc", "2.0") != "2.0"
                or (
                    method.startswith("account/")
                    and method not in {"account/updated", "account/rateLimits/updated"}
                )
            ):
                raise ProviderError("provider interruption")
        params = event.get("params") or {}
        thread = self.meta.get("thread")
        if thread and params.get("threadId", thread) != thread:
            raise ProviderError("cross-thread event")
        if method == "account/updated" and (
            set(params) - {"authMode", "planType", "reason"}
            or params.get("authMode") != "chatgpt"
            or params.get("planType") != "promax"
            or (
                self.strict_capacity
                and (
                    self.pending is not None
                    or isinstance(params.get("reason"), (dict, list))
                )
            )
        ):
            raise ProviderError("cannot confirm included-only capacity")
        if method == "account/rateLimits/updated":
            update = params.get("rateLimits")
            if (
                not isinstance(update, dict)
                or not hasattr(self, "account")
                or set(params) - {"threadId", "turnId", "rateLimits"}
                or params.get("turnId", self.active_turn) != self.active_turn
                or (self.pending is not None and not self.active_turn)
            ):
                self.record_limits(update)
                raise ProviderError("cannot confirm included-only capacity")
            if self.active_turn and update.get("spendControlReached", True) is None:
                self.partial_update(event)
            elif self.pending is not None:
                self.record_limits(update)
                raise ProviderError("cannot confirm included-only capacity")
            else:
                self.check_limits(update)
        if method in {"item/started", "item/completed"}:
            if params["item"]["type"] not in {
                "agentMessage",
                "userMessage",
                "reasoning",
            }:
                raise ProviderError("unregistered activity")
        return event

    def visible(self, turn, item):
        self.mark("first_visible", turn=turn, item=item)


class _Script:
    def __init__(self, actions):
        self.actions = iter(actions)
        self.meta = {"synthetic": True}
        self.requests = []
        self.log = []

    def open(self, instructions):
        pass

    def next(self, messages, budget, timeout):
        self.mark("request_sent")
        self.mark("request_accepted")
        text = next(self.actions, None)
        if text is None:
            raise TimeoutError()
        self.mark("first_visible")
        require(isinstance(text, str), "script requires strings")
        return text

    def close(self):
        pass


def accounting(rows, incomplete, outside_tariff):
    """Cache components are included in gross input. No actual subscription price is inferred."""
    if not rows or incomplete:
        return None
    totals = {}
    for name in ("input", "cached", "writes", "output", "reasoning"):
        values = [r[name] for r in rows]
        require(
            all(v is None or (type(v) is int and v >= 0) for v in values),
            "invalid usage",
        )
        totals[name] = None if None in values else sum(values)
    for r in rows:
        if r["input"] is not None:
            require(
                (r["cached"] or 0) + (r["writes"] or 0) <= r["input"],
                "cache exceeds input",
            )
        if r["output"] is not None:
            require((r["reasoning"] or 0) <= r["output"], "reasoning exceeds output")
    totals["uncached"] = None
    if all(totals[k] is not None for k in ("input", "cached", "writes")):
        totals["uncached"] = totals["input"] - totals["cached"] - totals["writes"]
    tariff = rows[0]["tariff"]
    price = None
    if tariff and not outside_tariff and all(totals[k] is not None for k in tariff):
        price = sum(v * totals[k] for k, v in tariff.items())
    return dict(
        **totals,
        invocations=len(rows),
        delegated=0,
        inference_nusd=price,
        cost_basis="estimated_api_equivalent",
        actual_subscription_nusd=None,
    )


def observations(events, tools, messages, submissions, ceiling):
    components = Counter()
    turns = []
    current = None
    opened = None
    for e, n in zip(events, events[1:]):
        name = e["event"]
        stamp = e["ns"]
        require(n["ns"] >= stamp, "clock regression")
        phase = {
            "request_sent": "request_ack",
            "request_accepted": "response_wait",
            "first_visible": "response_delivery",
            "action": "parse",
            "start": "setup",
            "stop": "cleanup",
            "saved": "controller",
            "opened": "controller",
            "submission": "controller",
        }.get(name, name)
        components[phase] += n["ns"] - stamp
        if name == "opened":
            opened = stamp
        if name == "preflight":
            current = {"preflight": stamp}
        if name == "request_sent":
            turns.append(current)
            current["status"] = "outstanding"
        if name in ("request_sent", "request_accepted", "first_visible", "action"):
            current[name] = stamp
        if "parse" in e:
            current["status"] = e["parse"]
    stop = events[-2]["ns"]
    elapsed = stop - opened if opened is not None else None
    for turn in turns:
        for metric, left, right in (
            ("setup_ns", "preflight", "request_sent"),
            ("ack_ns", "request_sent", "request_accepted"),
            ("visible_ns", "request_accepted", "first_visible"),
            ("delivery_ns", "first_visible", "action"),
            ("response_ns", "request_accepted", "action"),
        ):
            turn[metric] = (
                turn[right] - turn[left] if left in turn and right in turn else None
            )
        turn["outstanding_ns"] = (
            stop - turn["request_sent"] if turn["status"] == "outstanding" else None
        )
    classes = Counter(t["status"] for t in turns if t["status"] != "outstanding")
    stamps = [s["ns"] for s in submissions]
    timing = dict(
        turns=turns,
        elapsed_ns=elapsed,
        ceiling_ns=ceiling,
        overrun_ns=max(0, elapsed - ceiling) if elapsed is not None else None,
        classes=dict(classes),
        closed=classes.total(),
        malformed=classes.total() - classes["ok"],
        first_submission_ns=stamps[0] if stamps else None,
        correction_ns=elapsed - stamps[0] if stamps else None,
    )
    navigation = dict(
        actions=dict(Counter(t["action"] for t in tools)),
        fixed_bytes=sum(len(m["content"].encode()) for m in messages[:2]),
        retrieved_bytes=sum(t["bytes"] for t in tools),
        unique=sum(t["unique"] for t in tools),
        repeated=sum(t["repeated"] for t in tools),
    )
    return dict(components_ns=dict(components), timing=timing, navigation=navigation)


def instructions_for(config, guide=GUIDE):
    return (
        guide
        + f"Time limit {config['minutes']} minutes. "
        + ("Read only." if config["readonly"] else "Editing allowed.")
    )


def stage_for(op):
    if op in EDITS:
        return "edit"
    if op in PAGES:
        return "explore"
    return "build" if op == "build" else "verify"


def _session(db, *, config=None, actions=None, authority=None, evaluate=None):
    live = authority is not None
    if live:
        require(config is None and actions is None, "live inputs must be frozen")
        config, reg = approved(db, authority, evaluate)
        # Immutable random claim prevents two concurrent operators starting the same slot.
        claim = db.save(
            dict(
                schema="trial-start/1",
                authority=authority,
                nonce=secrets.token_hex(32),
                started_utc_ns=time.time_ns(),
            )
        )
        db.pin("start", authority, claim)
        agent = _Subscription(MODEL, "low", reg["tariff"])
        agent.service_pin = reg["conditions"]["service_identity"]
        agent.capacity_confirmation = reg["conditions"]["capacity_confirmation"]
    else:
        config = verify_config(db, config)
        db.save(config)
        agent = _Script(actions)
    editor = Workspace(db, config)
    instructions = instructions_for(
        config, reg["conditions"]["guide"] if live else GUIDE
    )
    messages = [
        dict(role="developer", content=instructions),
        dict(role="user", content=config["prompt"]),
    ]
    events = []
    ceiling = config["minutes"] * 60 * 10**9
    submissions = []
    journal = None
    invalid = None
    incomplete = False
    status = "timeout"
    started = time.time_ns()
    t0 = time.monotonic_ns()
    agent.utc_origin_ns = started - t0

    def mark(event, **kwargs):
        stamp = time.monotonic_ns() - t0
        events.append(dict(event=event, ns=stamp, **kwargs))
        return stamp

    def save_step(text, response, tool):
        key = db.save(
            dict(
                schema="trial-step/1",
                previous=journal,
                source=editor.source,
                action=text,
                reply=response,
                tool=tool,
                events=events[-8:],
                usage=agent.requests[-1:],
                submissions=submissions,
            )
        )
        if live:
            # The last interrupted action has no corresponding user reply.
            index = (len(messages) - 1) // 2
            db.pin("receipt", fingerprint([authority, "step", index]), key)
        return key

    events.append(dict(event="start", ns=0))
    agent.mark = mark
    try:
        agent.open(instructions)
        deadline = mark("opened") + ceiling
        begin = deadline - ceiling
        while True:
            remaining = deadline - mark("preflight")
            if remaining <= 0:
                break
            try:
                text = agent.next(messages, None, remaining / 1e9)
            except TimeoutError:
                if live and getattr(agent, "pending", None) is not None:
                    raise ProviderError(
                        "cannot confirm included-only capacity"
                    ) from None
                if live and time.monotonic_ns() - t0 < deadline:
                    raise ProviderError("premature request timeout")
                mark("timeout")
                incomplete = True
                break
            if live and len(agent.requests) != sum(
                e["event"] == "request_sent" for e in events
            ):
                raise ProviderError("missing usage")
            mark("action", digest=identity(text.encode()))
            messages.append(dict(role="assistant", content=text))
            kind, item = decode(text)
            if mark("controller", parse=kind) >= deadline:
                break
            done = False
            tool = None
            if item is None:
                mark("recovery")
                response = f"Invalid action ({kind}). Return one JSON object."
            elif item["action"] in ("submit", "finish"):
                answer = db.put(item["answer"].encode())
                stamp = mark("submission", source=editor.source)
                if stamp >= deadline:
                    break
                submissions.append(
                    dict(source=editor.source, answer=answer, ns=stamp - begin)
                )
                done = item["action"] == "finish" or len(submissions) == 3
                response = "Saved without grading feedback."
            else:
                op = item["action"]
                stage = stage_for(op)
                left = deadline - mark(stage, op=op, source=editor.source)
                if left <= 0:
                    break
                response = editor.call(item, left / 1e9, len(messages))
                tool = editor.tools[-1]
                mark("saved", source=editor.source)
            messages.append(dict(role="user", content=response))
            journal = save_step(text, response, tool)
            if done:
                status = "submitted"
                break
    except (Exception, KeyboardInterrupt) as exc:
        invalid = type(exc).__name__
        mark("interrupted", reason=invalid)
        if editor.tools and editor.tools[-1].get("interrupted"):
            journal = save_step(messages[-1]["content"], None, editor.tools[-1])
        if isinstance(exc, ProviderError):
            # Only known controller messages are safe to retain. Provider errors can contain arbitrary data.
            codes = {
                "require the registered ChatGPT subscription",
                "cannot confirm included-only capacity",
                "subscription reserve reached",
                "configuration unavailable",
                "unverified isolation or configuration",
                "unregistered activity",
                "model or context changed",
                "observable service drift",
                "provider throttle",
                "provider interruption",
                "cross-thread event",
                "cross-turn event",
                "ambiguous message",
                "message phase conflict",
                "unexpected text event",
                "unexpected turn event",
                "early turn mismatch",
                "incomplete turn",
                "premature request timeout",
                "invalid turn usage",
                "missing turn usage",
                "app-server stopped",
                "unregistered tool or permission request",
                "invalid turn id",
                "invalid subscription telemetry",
                "missing usage",
                "nonmonotone usage",
            }
            agent.meta["failure"] = (
                str(exc) if str(exc) in codes else "provider incident"
            )
        incomplete = True
    finally:
        mark("stop")
        try:
            agent.close()
        except Exception as exc:
            invalid = invalid or type(exc).__name__
            incomplete = True
        mark("closed")
    try:
        metering = accounting(
            agent.requests, incomplete, agent.meta.get("outside_tariff", False)
        )
    except ValueError:
        invalid = "InvalidUsage"
        incomplete = True
        metering = None
    receipt = dict(
        schema="trial-session/1",
        authority=authority,
        synthetic=not live,
        started_utc_ns=started,
        configuration=fingerprint(config),
        source=editor.source,
        status="invalid" if invalid else status,
        invalid=invalid,
        incomplete=incomplete,
        events=events,
        transcript=messages,
        partial_response="".join(getattr(agent, "partial", [])),
        journal=journal,
        usage=agent.requests,
        raw_usage=agent.log,
        accounting=metering,
        metadata=agent.meta,
        submissions=submissions,
        tools=editor.tools,
        processes=editor.processes,
        **observations(events, editor.tools, messages, submissions, ceiling),
    )
    return receipt


def _grade(db, receipt, evaluate):
    key = db.save(receipt)
    authority = receipt["authority"]
    if authority:
        db.pin("receipt", fingerprint([authority, "raw"]), key)
    judgments = []
    start = time.monotonic_ns()
    failure = None
    try:
        if evaluate is not None:
            for candidate in receipt["submissions"]:
                args = (db, candidate.copy())
                verdict = evaluate(*args, authority) if authority else evaluate(*args)
                validate_verdict(db, authority, candidate, verdict)
                judgments.append(verdict)
    except Exception as exc:
        failure = type(exc).__name__
    valid = not receipt["invalid"] and not failure
    correct = [
        s["ns"] for s, v in zip(receipt["submissions"], judgments) if v["accepted"]
    ]
    accepted = bool(valid and judgments and judgments[-1]["accepted"])
    result = dict(
        schema="trial-result/1",
        receipt=key,
        valid=valid,
        accepted=accepted,
        judgments=judgments,
        review_ns=time.monotonic_ns() - start,
        graded=evaluate is not None and not failure,
        evaluation_error=failure,
        first_correct_ns=min(correct, default=None) if valid else None,
        lost=bool(valid and correct and not accepted),
        corrections=max(0, len(receipt["submissions"]) - 1),
    )
    digest = db.save(result)
    if authority:
        db.pin("receipt", authority, digest)
    return result


def rehearse(db, config, actions, evaluate=None):
    return _grade(db, _session(db, config=config, actions=actions), evaluate)


def dispatch(db, authority, evaluate=None):
    """Pass only an explicitly approved, independently retained release digest."""
    require(authority, "approved release digest required")
    require(db.window() is None, "cannot dispatch within validation")
    record = db.load(authority, "trial-release/1")
    if record["slot"] is not None:
        from campaigns.study import eligible

        eligible(db, authority)
    return _grade(db, _session(db, authority=authority, evaluate=evaluate), evaluate)
