"""One isolated Codex app-server per slot. No API-key authentication or paid fallback."""

import json
import os
import queue
import shutil
import subprocess
import tempfile
import threading
import time
from pathlib import Path

from campaigns.archive import canonical, identity
from execution.provider import ProviderError, normalize


def binary():
    return Path(shutil.which("codex")).resolve(strict=True)


def client_id():
    return identity(binary().read_bytes())


def guard(account, limits):
    _check_capacity(account, limits)
    if limits.get("spendControlReached") is not False:
        raise ProviderError("cannot confirm included-only capacity")


def check_partial_update(account, limits):
    """Validate known fields only. This never grants permission."""
    _check_capacity(account, limits)
    if "spendControlReached" not in limits or limits["spendControlReached"] is not None:
        raise ProviderError("cannot confirm included-only capacity")


def check_limit_fields(limits):
    """The second confirmation protocol accepts only known nested fields."""
    if (
        not isinstance(limits, dict)
        or not isinstance(limits.get("credits"), dict)
        or set(limits["credits"]) != {"balance", "hasCredits", "unlimited"}
        or (
            limits.get("limitName") is not None
            and not isinstance(limits["limitName"], str)
        )
    ):
        raise ProviderError("cannot confirm included-only capacity")
    for name in ("primary", "secondary"):
        window = limits.get(name)
        if name == "secondary" and window is None:
            continue
        if not isinstance(window, dict) or set(window) != {
            "usedPercent",
            "resetsAt",
            "windowDurationMins",
        }:
            raise ProviderError("invalid subscription telemetry")


def contains_field(value, fields):
    if isinstance(value, dict):
        return bool(fields.intersection(value)) or any(
            contains_field(v, fields) for v in value.values()
        )
    return isinstance(value, list) and any(contains_field(v, fields) for v in value)


def check_offers(response):
    """A reset offer cannot supply or contradict an entitlement."""
    offer = response.get("rateLimitResetCredits")
    if response.get("rateLimitUpsell") is not None:
        raise ProviderError("cannot confirm included-only capacity")
    if offer is None:
        return
    if (
        not isinstance(offer, dict)
        or set(offer) != {"availableCount", "credits"}
        or type(offer["availableCount"]) is not int
        or offer["availableCount"] < 0
        or not isinstance(offer["credits"], list)
        or contains_field(
            offer["credits"],
            {
                "accountId",
                "ordinaryUsageAllowed",
                "spendControlReached",
                "rateLimitReachedType",
                "rateLimits",
                "rateLimitsByLimitId",
                "credits",
                "hasCredits",
                "unlimited",
                "balance",
                "individualLimit",
                "normalModelSlug",
            },
        )
    ):
        raise ProviderError("cannot confirm included-only capacity")


def nonempty_string(value):
    return isinstance(value, str) and bool(value.strip())


def same_partial_update(first, second):
    """Compare two partial samples without granting permission or changing either."""
    if any(
        not isinstance(sample, dict)
        or sample.get("spendControlReached", True) is not None
        for sample in (first, second)
    ):
        return False
    aligned = second.copy()
    for key in ("primary", "secondary"):
        left, right = first.get(key), second.get(key)
        if key == "secondary" and left is None and right is None:
            continue
        if (
            not isinstance(left, dict)
            or not isinstance(right, dict)
            or type(left.get("resetsAt")) is not int
            or type(right.get("resetsAt")) is not int
            or abs(left["resetsAt"] - right["resetsAt"]) > 2
        ):
            return False
        aligned[key] = dict(right, resetsAt=left["resetsAt"])
    return canonical(first) == canonical(aligned)


def check_windows(samples, confirmed_ns):
    """An ambiguous notification cannot bridge a quota reset or loss of a window."""
    for key in ("primary", "secondary"):
        windows = [sample.get(key) for sample in samples]
        if key == "secondary" and all(w is None for w in windows):
            continue
        if any(
            not isinstance(w, dict)
            or type(w.get("resetsAt")) is not int
            or type(w.get("windowDurationMins")) is not int
            or w["windowDurationMins"] <= 0
            for w in windows
        ):
            raise ProviderError("invalid subscription telemetry")
        resets = [w["resetsAt"] for w in windows]
        duration = windows[0]["windowDurationMins"]
        used = [w["usedPercent"] for w in windows]
        if (
            min(resets) * 10**9 <= confirmed_ns
            or max(resets) - min(resets) > 2
            or max(resets) * 10**9 > confirmed_ns + (duration * 60 + 2) * 10**9
            or any(w["windowDurationMins"] != duration for w in windows)
            or used != sorted(used)
        ):
            raise ProviderError("cannot confirm included-only capacity")


def unique_fields(pairs):
    obj = dict(pairs)
    if len(obj) != len(pairs):
        raise ProviderError("provider interruption")
    return obj


def _check_capacity(account, limits):
    if account.get("type") != "chatgpt" or account.get("planType") != "promax":
        raise ProviderError("require the registered ChatGPT subscription")
    credits = limits.get("credits") or {}
    if (
        credits.get("hasCredits") is not False
        or credits.get("unlimited") is not False
        or credits.get("balance") not in ("0", "0.0", "0.00")
        or limits.get("limitId") != "codex"
        or limits.get("planType") != account["planType"]
        or limits.get("rateLimitReachedType") is not None
        or limits.get("individualLimit") is not None
        or limits.get("normalModelSlug") is not None
        or set(limits)
        - {
            "credits",
            "individualLimit",
            "limitId",
            "limitName",
            "normalModelSlug",
            "planType",
            "primary",
            "rateLimitReachedType",
            "secondary",
            "spendControlReached",
        }
        or not limits.get("primary")
    ):
        raise ProviderError("cannot confirm included-only capacity")
    for key in ("primary", "secondary"):
        window = limits.get(key)
        if window is None and key == "secondary":
            continue
        used = window.get("usedPercent") if isinstance(window, dict) else None
        if type(used) not in (int, float):
            raise ProviderError("invalid subscription telemetry")
        if not 0 <= used < 95:
            raise ProviderError("subscription reserve reached")


def normalized(total, prior, turn, model, tariff):
    def delta(key):
        if key not in total or (prior and key not in prior):
            return None
        value = total[key] - prior.get(key, 0)
        if value < 0:
            raise ProviderError("nonmonotone usage")
        return value

    usage = dict(
        input_tokens=delta("inputTokens"),
        output_tokens=delta("outputTokens"),
        input_tokens_details=dict(
            cached_tokens=delta("cachedInputTokens"),
            cache_write_tokens=delta("cacheWriteInputTokens"),
        ),
        output_tokens_details=dict(reasoning_tokens=delta("reasoningOutputTokens")),
    )
    original = dict(id=turn, model=model, usage=usage, total=total)
    return original, normalize(original, tariff)


def message_key(value):
    """Use opaque linkages, never arbitrary strings from an offending packet."""
    if isinstance(value, str) and value:
        return identity(value.encode("utf8", "surrogatepass"))
    return None


class Codex:
    # Only a versioned controller may enable explicit public phase handling.
    phased = False
    capacity_confirmation = None

    @property
    def strict_capacity(self):
        return self.capacity_confirmation == "direct-recheck/2"

    def __init__(self, model, effort, tariff):
        self.service_pin = os.environ.get("BENCHMARK_SERVICE")
        self.model, self.effort, self.tariff = model, effort, tariff
        self.log, self.requests = [], []
        self.meta = dict(schema="subscription/1", limits=[], included=[], effort=effort)
        self.last = {}
        self.seen_items = set()
        self.partial = []
        self.seq = 0
        self.events = queue.Queue()
        self.process = None

    def close(self):
        if self.process:
            if self.process.poll() is None:
                self.process.terminate()
            self.process.wait(timeout=10)
            self.process.stdin.close()
            self.process.stdout.close()
            self.process = None
            self.temp.cleanup()

    def send(self, **data):
        self.process.stdin.write(canonical(data) + b"\n")
        self.process.stdin.flush()

    def receive(self, deadline):
        try:
            line = self.events.get(timeout=max(0, deadline - time.monotonic()))
        except queue.Empty:
            raise TimeoutError("elapsed limit")
        if not line:
            raise ProviderError("app-server stopped")
        r = json.loads(line, object_pairs_hook=unique_fields)
        if self.strict_capacity and (
            not isinstance(r, dict)
            or (r.get("params") is not None and not isinstance(r["params"], dict))
        ):
            raise ProviderError("provider interruption")
        params = r.get("params") or {}
        failed = (
            r.get("method") == "turn/completed"
            and params.get("turn", {}).get("status") != "completed"
        )
        if "error" in r or r.get("method") == "error" or failed:
            problem = (
                params["turn"].get("error")
                if failed
                else r.get("error", params.get("error"))
            ) or {}
            info = problem.get("codexErrorInfo") or (problem.get("data") or {})
            throttle = (
                info in ("usageLimitExceeded", "rateLimitExceeded")
                or problem.get("code") == 429
            )
            if isinstance(info, dict):
                throttle = (
                    throttle
                    or info.get("httpStatusCode") == 429
                    or any(
                        isinstance(v, dict) and v.get("httpStatusCode") == 429
                        for v in info.values()
                    )
                )
            raise ProviderError(
                "provider throttle" if throttle else "provider interruption"
            )
        if "id" in r and "method" in r:
            raise ProviderError("unregistered tool or permission request")
        if r.get("method") in (
            "model/rerouted",
            "thread/compacted",
            "thread/modelChanged",
        ):
            raise ProviderError("model or context changed")
        return r

    def rpc(self, method, params, deadline):
        self.seq += 1
        self.send(id=self.seq, method=method, params=params)
        while True:
            r = self.receive(deadline)
            if r.get("method") in (
                "item/started",
                "item/completed",
                "item/agentMessage/delta",
                "thread/tokenUsage/updated",
                "turn/completed",
            ):
                if method == "turn/start" and self.phased and self.before_ack(r):
                    continue
                raise ProviderError("unexpected turn event")
            if "id" in r and (type(r["id"]) is not int or r["id"] != self.seq):
                raise ProviderError("provider interruption")
            if r.get("id") == self.seq:
                return r["result"]

    def check_account(self, details, account):
        routing = details.get("workspaceRouting", {})
        if (
            set(details)
            - {
                "account",
                "requiresOpenaiAuth",
                "accountId",
                "userId",
                "workspaceRouting",
            }
            or type(details.get("requiresOpenaiAuth", True)) is not bool
            or ("userId" in details and not nonempty_string(details["userId"]))
            or not isinstance(account, dict)
            or set(account)
            - {"type", "planType", "email", "id", "accountId", "workspaceName"}
            or account.get("type") != "chatgpt"
            or account.get("planType") != "promax"
            or (
                account.get("workspaceName") is not None
                and not isinstance(account["workspaceName"], str)
            )
            or any(
                not nonempty_string(account[k]) for k in ("email", "id") if k in account
            )
            or not isinstance(routing, dict)
            or (
                "workspaceRouting" in details
                and set(routing)
                != {"chatgptAccountId", "backendOrigin", "accountRoutingOverride"}
            )
            or not all(nonempty_string(x) for x in routing.values())
            or details != getattr(self, "_account_details", details)
        ):
            raise ProviderError("cannot confirm included-only capacity")
        self.check_account_id(details, account)
        if routing:
            self.check_account_id(dict(accountId=routing["chatgptAccountId"]))
        self._account_details = details

    def check(self, deadline, *, recheck=None):
        details = self.rpc("account/read", dict(refreshToken=False), deadline)
        account = details.get("account") or {}
        if self.strict_capacity:
            self.check_account(details, account)
        identity_fields = tuple(account.get(k) for k in ("accountId", "id", "email"))
        if getattr(self, "_account_fields", identity_fields) != identity_fields:
            raise ProviderError("cannot confirm included-only capacity")
        self._account_fields = identity_fields
        self.account = {k: account.get(k) for k in ("type", "planType")}
        self.meta["account"] = self.account.copy()
        response = self.rpc(
            "account/rateLimits/read", dict(supportsLunaReserve=False), deadline
        )
        if self.strict_capacity:
            self.check_account_id(response)
            check_offers(response)
        limits = response.get("rateLimits")
        permission = response.get("ordinaryUsageAllowed")
        buckets = response.get("rateLimitsByLimitId")
        route = response.get("accountId")
        linked = getattr(self, "_route", route) == route
        self._route = route
        # A notification has no entitlement field. Never count it as a fresh read.
        sample = dict(
            index=len(self.meta["limits"]),
            allowed=permission if type(permission) is bool else None,
            consistent=isinstance(buckets, dict)
            and linked
            and not set(response)
            - {
                "accountId",
                "ordinaryUsageAllowed",
                "rateLimitResetCredits",
                "rateLimitUpsell",
                "rateLimits",
                "rateLimitsByLimitId",
            }
            and set(buckets) == {"codex"}
            and canonical(buckets.get("codex")) == canonical(limits),
        )
        if recheck is None:
            self.meta["included"].append(sample)
        else:
            recheck["direct"] = sample
        self.check_limits(limits)
        if sample["allowed"] is not True or not sample["consistent"]:
            raise ProviderError("cannot confirm included-only capacity")
        return sample["index"]

    def check_account_id(self, *records):
        """Compare reported routing IDs in memory only."""
        for record in records:
            if "accountId" not in record:
                continue
            value = record["accountId"]
            if (
                not isinstance(value, str)
                or not value.strip()
                or value != getattr(self, "_account_id", value)
            ):
                raise ProviderError("cannot confirm included-only capacity")
            self._account_id = value

    def record_limits(self, limits):
        if self.strict_capacity and contains_field(
            limits,
            {
                "accountId",
                "email",
                "id",
                "chatgptAccountId",
                "userId",
                "workspaceRouting",
                "workspaceName",
            },
        ):
            # Preserve the failed sample position without retaining identifiers.
            self.meta["limits"].append(None)
            raise ProviderError("cannot confirm included-only capacity")
        self.meta["limits"].append(limits)
        if self.strict_capacity:
            check_limit_fields(limits)

    def check_limits(self, limits):
        self.record_limits(limits)
        guard(self.account, limits)
        check_windows(self.meta["limits"], time.time_ns())

    def service_check(self, deadline):
        """Observe public catalog identity. It cannot attest internal provider revisions."""
        cursor = None
        matches = []
        for _ in range(40):
            page = self.rpc(
                "model/list",
                dict(includeHidden=False, cursor=cursor, limit=20),
                deadline,
            )
            matches.extend(m for m in page["data"] if m["model"] == self.model)
            cursor = page.get("nextCursor")
            if not cursor:
                break
        if cursor or len(matches) != 1:
            raise ProviderError("configuration unavailable")
        row = matches[0]
        digest = identity(canonical(row))
        self.meta["service"] = digest
        self.meta["included"][-1]["service"] = digest
        if digest != self.service_pin or self.effort not in {
            v["reasoningEffort"] for v in row["supportedReasoningEfforts"]
        }:
            raise ProviderError("observable service drift")

    def open(self, instructions):
        deadline = time.monotonic() + 60
        self.temp = tempfile.TemporaryDirectory()
        env = {
            k: v
            for k, v in os.environ.items()
            if not k.upper().startswith(("OPENAI_", "CODEX_", "AZURE_"))
        }
        self.process = subprocess.Popen(
            [
                str(binary()),
                "app-server",
                "--stdio",
                "-c",
                'forced_login_method="chatgpt"',
                "-c",
                'model_reasoning_effort="' + self.effort + '"',
            ],
            cwd=self.temp.name,
            env=env,
            stdin=-1,
            stdout=-1,
            stderr=subprocess.DEVNULL,
        )

        def drain(pipe):
            try:
                for line in pipe:
                    self.events.put(line)
            finally:
                self.events.put(None)

        threading.Thread(target=drain, args=(self.process.stdout,), daemon=True).start()
        self.rpc(
            "initialize",
            dict(
                clientInfo=dict(name="benchmark", title="Benchmark", version="1.0"),
                capabilities=dict(experimentalApi=True),
            ),
            deadline,
        )
        self.send(method="initialized")
        self.check(deadline)
        self.service_check(deadline)
        q = self.rpc(
            "thread/start",
            dict(
                model=self.model,
                ephemeral=True,
                isolatedDynamicTools=True,
                environments=[],
                selectedCapabilityRoots=[],
                runtimeWorkspaceRoots=[],
                dynamicTools=[],
                allowProviderModelFallback=False,
                baseInstructions="You are an independent coding agent.",
                developerInstructions=instructions,
            ),
            deadline,
        )
        self.meta["isolation"] = {
            k: q.get(k)
            for k in (
                "model",
                "modelProvider",
                "isolatedDynamicTools",
                "instructionSources",
                "reasoningEffort",
                "serviceTier",
                "sandbox",
            )
        }
        if (
            q.get("isolatedDynamicTools") is not True
            or q.get("instructionSources") != []
            or q["model"] != self.model
            or q["modelProvider"] != "openai"
            or not q["thread"]["ephemeral"]
            or q.get("serviceTier") != "default"
            or q.get("reasoningEffort") != self.effort
            or q["sandbox"] != {"type": "readOnly", "networkAccess": False}
        ):
            raise ProviderError("unverified isolation or configuration")
        self.meta["ephemeral"] = q["thread"]["ephemeral"]
        self.meta["thread"] = q["thread"]["id"]

    def visible(self, turn, item):
        pass

    def before_delivery(self, turn, deadline):
        pass

    def next(self, messages, budget, timeout):
        deadline = time.monotonic() + timeout
        self.capacity = self.check(deadline)
        self.service_check(deadline)
        if time.monotonic() >= deadline:
            raise TimeoutError("elapsed limit")
        thread = self.meta["thread"]
        turn = self.rpc(
            "turn/start",
            dict(
                threadId=thread,
                effort=self.effort,
                environments=[],
                input=[dict(type="text", text=messages[-1]["content"])],
            ),
            deadline,
        )["turn"]["id"]
        if (
            not isinstance(thread, str)
            or not thread
            or not isinstance(turn, str)
            or not turn
            or any(row["request"] == turn for row in self.requests)
        ):
            raise ProviderError("invalid turn id")
        text = message = total = None
        started = False
        self.partial = []
        origin = time.monotonic_ns()
        frames = []
        phase = prefix = None
        prefix_bytes = 0

        def phase_error(reason):
            self.meta["phase_error"] = dict(
                turn=turn,
                reason=reason,
                frames=frames,
                completion=text if isinstance(text, str) else None,
            )
            raise ProviderError("message phase conflict")

        def reject(reason):
            # Preserve only public message framing, never an entire provider event.
            self.meta["message_incident"] = dict(
                schema="message-incident/1",
                turn=turn,
                reason=reason,
                frames=frames,
                partial=message_key("".join(self.partial)),
            )
            raise ProviderError("ambiguous message")

        while True:
            r = self.receive(deadline)
            if "id" in r:
                raise ProviderError("provider interruption")
            method = r.get("method")
            params = r.get("params", {})
            if params.get("threadId", thread) != thread:
                raise ProviderError("cross-thread event")
            if method in (
                "item/started",
                "item/completed",
                "item/agentMessage/delta",
                "thread/tokenUsage/updated",
                "turn/completed",
            ):
                if params.get("threadId") != thread:
                    raise ProviderError("cross-thread event")
                event_turn = (
                    params["turn"]["id"]
                    if method == "turn/completed"
                    else params.get("turnId")
                )
                if event_turn != turn or params.get("turnId", turn) != turn:
                    raise ProviderError("cross-turn event")
            if method == "thread/tokenUsage/updated":
                total = params["tokenUsage"]["total"]
            if method in ("item/started", "item/completed", "item/agentMessage/delta"):
                delta = method == "item/agentMessage/delta"
                if not delta and params["item"]["type"] != "agentMessage":
                    if params["item"]["type"] not in ("userMessage", "reasoning"):
                        raise ProviderError("unregistered activity")
                    continue
                item = params.get("itemId") if delta else params["item"].get("id")
                kind = (
                    "delta"
                    if delta
                    else ("start" if method == "item/started" else "complete")
                )
                label = None if delta else params["item"].get("phase")
                if (
                    self.phased
                    and kind == "start"
                    and label in ("commentary", "final_answer")
                    and phase == "commentary"
                    and text is not None
                    and prefix_bytes + len(text.encode("utf8", "surrogatepass"))
                    <= 2**24
                    and (
                        label == "final_answer"
                        or prefix is None
                        or len(prefix.get("additional", [])) < 5
                    )
                    and isinstance(item, str)
                    and item
                    and item != message
                    and item not in self.seen_items
                ):
                    # Commentary never drives an action. Keep its public evidence
                    # and the original first-visible timestamp across the handoff.
                    prefix_bytes += len(text.encode("utf8", "surrogatepass"))
                    note = dict(item=message, text=text, frames=frames)
                    if prefix is None:
                        prefix = note
                    else:
                        prefix.setdefault("additional", []).append(note)
                    prefix["terminal"] = item
                    self.meta.setdefault("commentary", {})[turn] = prefix
                    self.seen_items.add(message)
                    frames = []
                    prefix["answer"] = frames
                    self.partial = []
                    started = False
                    text = message = phase = None
                if (
                    delta
                    and isinstance(item, str)
                    and item
                    and item not in self.seen_items
                    and (message is None or message == item)
                    and text is None
                    and (
                        not isinstance(params.get("delta"), str) or not params["delta"]
                    )
                ):
                    # Nontext packets never join the accepted delta timing group.
                    raise ProviderError("unexpected text event")
                if (
                    delta
                    and frames
                    and frames[-1]["kind"] == "delta"
                    and message == item
                    and item
                    and text is None
                ):
                    frames[-1]["count"] += 1
                    frames[-1]["end_ns"] = time.monotonic_ns() - origin
                else:
                    stamp = time.monotonic_ns() - origin
                    frame = dict(
                        kind=kind,
                        key=message_key(item),
                        ns=stamp,
                        end_ns=stamp,
                        count=1,
                    )
                    if not delta:
                        frame["phase"] = (
                            label
                            if label
                            in ("commentary", "partial_answer", "final_answer", None)
                            else "other"
                        )
                    frames.append(frame)
                if not isinstance(item, str) or not item:
                    reject("invalid_id")
                if item in self.seen_items:
                    reject("reused_id")
                if message and message != item:
                    reject("different_id")
                if text is not None:
                    reject("after_completion")
                message = item
                if method == "item/started":
                    if started:
                        reject("duplicate_start")
                    if self.partial:
                        reject("late_start")
                    if self.phased:
                        if label not in (None, "commentary", "final_answer"):
                            phase_error("unsupported_phase")
                        phase = label
                    started = True
                elif delta:
                    if not self.partial and not prefix:
                        self.visible(turn, item)
                    self.partial.append(params["delta"])
                else:
                    text = params["item"].get("text")
                    if not isinstance(text, str):
                        reject("invalid_text")
                    frame["completion"] = message_key(text)
                    if self.partial and "".join(self.partial) != text:
                        reject("text_mismatch")
                    if self.phased:
                        if label not in (None, "commentary", "final_answer"):
                            phase_error("unsupported_phase")
                        if started and label != phase:
                            phase_error("phase_changed")
                        if label == "commentary" and (not started or not self.partial):
                            phase_error("unbound_commentary")
                        if prefix:
                            if (
                                label not in ("commentary", "final_answer")
                                or not self.partial
                            ):
                                phase_error("unbound_terminal")
                            if not self.agree(prefix["text"], text):
                                phase_error("different_actions")
            if method == "turn/completed":
                if params["turn"]["status"] != "completed" or text is None:
                    raise ProviderError("incomplete turn")
                if self.phased and phase == "commentary":
                    phase_error("missing_terminal")
                break
        if not total or total == self.last:
            raise ProviderError("missing turn usage")
        try:
            self.before_delivery(turn, deadline)
            original, row = normalized(total, self.last, turn, self.model, self.tariff)
            if self.phased:
                self.validate_usage(total, row)
        except Exception:
            self.meta["withheld"] = dict(
                turn=turn, total=total, item=message, text=text
            )
            raise
        if total.get("inputTokens", 0) - self.last.get("inputTokens", 0) > 272000:
            self.meta["outside_tariff"] = True
        original.update(thread=thread, item=message, action=identity(text.encode()))
        if prefix:
            original["echo"] = identity(canonical(prefix))
        self.seen_items.add(message)
        self.partial = []
        self.last = total
        self.log.append(original)
        self.requests.append(row)
        return text
