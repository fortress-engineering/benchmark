"""Second-series controller. No public dispatch command. Registered subscription or scripts only."""

import subprocess
import time
from pathlib import PurePosixPath

from campaigns.archive import fingerprint
from execution.workspace import Workspace, EDIT
from execution.sandbox import execute, InfrastructureError
from execution.subscription import Codex, client_id
from execution.provider import ProviderError
from evaluation.accounting import charges
from suite.judge import strict
from edition2.checkpoints import require, CAP
from edition2.inventory import ROLES, ORIGINS
from edition2.timing import observations, navigation

FIELDS = dict(
    list=[],
    read=["path"],
    search=["text"],
    diff=[],
    move=["path", "destination"],
    delete=["path"],
    write=["path", "text"],
    replace=["path", "old", "text"],
    submit=["answer"],
    finish=["answer"],
)
PAGES = {"list", "search", "diff", "read"}


def decode(text, commands):
    if not isinstance(text, str) or not text.strip():
        return "empty", None
    try:
        item = strict(text)
        text.encode()
    except (ValueError, RecursionError, UnicodeError) as ex:
        return (
            "trailing"
            if "Extra data" in str(ex)
            else "duplicate"
            if "duplicate" in str(ex)
            else "invalid_json"
        ), None
    if not isinstance(item, dict):
        return "shape", None
    op = item.get("action")
    if not isinstance(op, str) or op not in FIELDS.keys() | commands.keys():
        return "unsupported", None
    fields = set(FIELDS.get(op, [])) | {"action"}
    if op in PAGES and "offset" in item:
        if type(item["offset"]) is not int or item["offset"] < 0:
            return "offset", None
        fields.add("offset")
    if set(item) != fields or any(
        not isinstance(v, str) for k, v in item.items() if k != "offset"
    ):
        return "fields", None
    try:
        for k, v in item.items():
            if k != "offset":
                v.encode()
    except UnicodeError:
        return "encoding", None
    return "ok", item


def preflight(db, baseline, manifest, capacity, reserve, hidden):
    files = db.snapshot(baseline)
    require(
        set(files) == set(manifest) and not set(files.values()).intersection(hidden),
        "exposure",
    )
    for name, key in files.items():
        role, origin, digest = manifest[name]
        require(role in ROLES and origin in ORIGINS and digest == key, "inventory")
    limits = size(db, files)
    require(
        all(type(reserve[k]) is int and reserve[k] >= 0 for k in limits)
        and all(
            type(capacity[k]) is int and capacity[k] > 0 for k in (*limits, "output")
        ),
        "invalid resource envelope",
    )
    require(
        all(limits[k] + reserve[k] <= capacity[k] for k in limits),
        "instrument capacity",
    )
    return fingerprint(
        dict(source=baseline, inventory=manifest, limits=capacity, reserve=reserve)
    )


def size(db, files):
    sizes = [db.path(k).stat().st_size for k in files.values()]
    return dict(
        files=len(files),
        path=max(map(len, files), default=0),
        blob=max(sizes, default=0),
        total=sum(sizes),
    )


class Editor(Workspace):
    def __init__(self, store, baseline, commands, capacity, readonly=False):
        require(not commands.keys() & FIELDS.keys(), "reserved tool")
        super().__init__(store, baseline, readonly, commands)
        self.capacity = capacity

    def edit(self, action, path, request):
        require(not self.readonly, "read only")
        files = dict(self.files)
        if action == "move":
            dest = request["destination"]
            require(dest not in files, "exists")
            files[dest] = files.pop(path)
        elif action == "delete":
            del files[path]
        else:
            content = request["text"]
            if action == "replace":
                old = request["old"]
                prior = self.text(path)
                require(old and prior.count(old) == 1, "ambiguous match")
                content = prior.replace(old, content)
            require(chr(0) not in content, "binary edit")
            files[path] = self.store.put(content.encode())
        require(
            files
            and not any(
                str(q) in files for name in files for q in PurePosixPath(name).parents
            ),
            "invalid hierarchy",
        )
        require(
            all(v <= self.capacity[k] for k, v in size(self.store, files).items()),
            "capacity",
        )
        key = self.store.save(dict(schema="snapshot/1", files=files))
        self.store.snapshot(key)
        self.source, self.files = key, files
        return "saved"

    def perform(self, request, paths, seconds):
        op = request["action"]
        if op in self.commands:
            if self.commands[op] == "native-go":
                from edition2.native import mapping

                require(op in ("test", "build", "vet"), "unrecognized native operation")
                outputs = []
                deadline = time.monotonic() + seconds
                for module, packages in mapping(self.files).items():
                    remaining = deadline - time.monotonic()
                    if remaining <= 0:
                        outputs.append("incomplete: timed out")
                        break
                    command = (
                        ["go", "-C", module, op]
                        + (
                            {
                                "test": ["-count=1"],
                                "build": ["-o", "/tmp/"],
                                "vet": [],
                            }[op]
                        )
                        + list(packages)
                    )
                    result = execute(
                        self.store,
                        self.source,
                        command,
                        remaining,
                        capacity=self.capacity["output"],
                    )
                    self.processes.append(result)
                    outputs.append(
                        f"{module} exit={result['exit']} limit={result['reason']}\n"
                        + result["stdout"]
                        + result["stderr"]
                    )
                return "\n".join(outputs)
            result = execute(
                self.store,
                self.source,
                self.commands[op],
                seconds,
                capacity=self.capacity["output"],
            )
            self.processes.append(result)
            return (
                f"exit={result['exit']} limit={result['reason']}\n"
                + result["stdout"]
                + result["stderr"]
            )
        if op == "search":
            matches = []
            for name in sorted(self.files):
                try:
                    lines = self.text(name).splitlines()
                except UnicodeDecodeError:
                    continue
                matches.extend(
                    f"{name}:{i}:{line}"
                    for i, line in enumerate(lines, 1)
                    if request["text"] in line
                )
            return "\n".join(matches)
        return super().perform(request, paths, seconds)


class TimedSubscription(Codex):
    """Use the existing fail-closed subscription guard. Never retain reasoning events."""

    def rpc(self, method, params, deadline):
        if method == "turn/start":
            self.mark("request_sent")
        reply = super().rpc(method, params, deadline)
        if method == "turn/start":
            self.mark("request_accepted", turn=reply["turn"]["id"])
        return reply

    def receive(self, deadline):
        event = super().receive(deadline)
        if event.get("method") == "item/agentMessage/delta" and not getattr(
            self, "visible", False
        ):
            self.mark("first_visible")
            self.visible = True
        return event

    def next(self, messages, budget, timeout):
        self.visible = False
        return super().next(messages, budget, timeout)


def timeline(events):
    require(
        events and events[0]["event"] == "start" and events[-1]["event"] == "closed",
        "timeline",
    )
    totals = {}
    for a, b in zip(events, events[1:]):
        length = b["ns"] - a["ns"]
        require(length >= 0, "clock regression")
        stage = {
            "request_sent": "request_ack",
            "request_accepted": "response_wait",
            "first_visible": "response_delivery",
            "action": "parse",
            "saved": "controller",
            "opened": "controller",
            "start": "setup",
            "stop": "cleanup",
        }.get(a["event"], a["event"])
        totals[stage] = totals.get(stage, 0) + length
    return totals


def session(
    editor,
    task,
    messages,
    agent,
    evaluate,
    clock=time.monotonic_ns,
    plan=None,
    authority=None,
):
    """Persist, then evaluate after closure. Agent must be a scripted fixture or the exact adapter."""
    db = editor.store
    live = type(agent) is TimedSubscription
    if live:
        require(
            plan
            and authority == fingerprint(plan)
            and getattr(db, "replica", None)
            and plan["client"] == client_id()
            and agent.model == "gpt-6.3-astra"
            and agent.effort == "low"
            and plan["configuration"]
            == fingerprint(
                [
                    editor.source,
                    editor.commands,
                    editor.capacity,
                    task,
                    messages,
                    agent.tariff,
                    editor.readonly,
                ]
            )
            and plan["qualified"]
            and plan["independent_release"]
            and plan["mode"] in ("architecture", "assistance", "product"),
            "authorization or continuity",
        )
        require(not (db.root / "refs/start" / authority).exists(), "already dispatched")
        db.pin("start", authority, db.save(dict(plan=plan, nonce=time.time_ns())))
    else:
        require(type(agent) is Script and plan is None, "synthetic only")
    t0 = clock()
    events = []

    def mark(event, **kw):
        events.append(dict(event=event, ns=clock() - t0, **kw))
        return events[-1]["ns"]

    mark("start")
    agent.mark = mark
    submissions = []
    journal = None
    status = "timeout"
    invalid = None
    partial = False
    try:
        agent.open(messages[0]["content"])
        begin = mark("opened")
        cap = CAP[task] * 1000000
        while True:
            elapsed = mark("preflight") - begin
            if elapsed >= cap:
                break
            try:
                text = agent.next(messages, None, (cap - elapsed) / 1e9)
            except TimeoutError:
                partial = True
                break
            mark("action")
            messages.append(dict(role="assistant", content=text))
            kind, item = decode(text, editor.commands)
            now = mark("controller", parse=kind) - begin
            if now >= cap:
                break
            if item is None:
                mark("recovery")
                response = (
                    "Invalid action (" + kind + "). Return exactly one JSON object."
                )
            elif item["action"] in ("submit", "finish"):
                stamp = mark("submission", source=editor.source) - begin
                if stamp >= cap:
                    break
                entry = dict(
                    ns=stamp,
                    source=editor.source,
                    answer=db.put(item["answer"].encode()),
                )
                submissions.append(entry)
                response = "Saved without hidden feedback."
                if item["action"] == "finish" or len(submissions) == 3:
                    break
            else:
                op = item["action"]
                stage = (
                    "edit"
                    if op in EDIT
                    else "explore"
                    if op in PAGES
                    else "build"
                    if op == "build"
                    else "verify"
                )
                started = mark(stage, op=op, source=editor.source)
                if started - begin >= cap:
                    break
                response = editor.call(item, min(180, (cap - started + begin) / 1e9))
                editor.tools[-1].update(
                    response_index=len(messages), offset=item.get("offset", 0)
                )
                mark(
                    "saved", source=editor.source, response_bytes=len(response.encode())
                )
            messages.append(dict(role="user", content=response or "[empty]"))
            journal = db.save(
                dict(
                    previous=journal,
                    source=editor.source,
                    events=events[-6:],
                    action=messages[-2],
                    reply=messages[-1],
                    submissions=submissions,
                    usage=agent.requests[-1:],
                )
            )
        if submissions:
            status = "submitted"
    except (
        ProviderError,
        InfrastructureError,
        OSError,
        TimeoutError,
        subprocess.SubprocessError,
    ) as exc:
        invalid = type(exc).__name__
        status = "invalid"
        partial = True
    finally:
        mark("stop")
        try:
            agent.close()
        except (OSError, TimeoutError, subprocess.SubprocessError) as exc:
            invalid = type(exc).__name__
            status = "invalid"
        mark("closed")
    calls = agent.requests
    metering = charges(calls) if calls else None
    if metering and None not in (
        metering["input"],
        metering["cached"],
        metering["writes"],
    ):
        metering["uncached"] = (
            metering["input"] - metering["cached"] - metering["writes"]
        )
    receipt = dict(
        schema="session/2",
        authority=authority,
        status=status,
        invalid=invalid,
        events=events,
        components_ns=timeline(events),
        submissions=submissions,
        incomplete=partial,
        journal=journal,
        usage=agent.requests,
        accounting=metering,
        metadata=agent.meta,
        transcript=messages,
        tools=editor.tools,
        processes=editor.processes,
    )
    receipt["timing"] = observations(receipt, task)
    receipt["navigation"] = navigation(messages, editor.tools)
    closed = db.save(receipt)
    judgments = []
    start = clock()
    for candidate in submissions:
        verdict = evaluate(db, candidate)
        require(
            type(verdict["accepted"]) is bool
            and verdict["candidate"] == fingerprint(candidate)
            and verdict["evidence"],
            "unbound verdict",
        )
        judgments.append(verdict)
    correct = [s["ns"] for s, j in zip(submissions, judgments) if j["accepted"]]
    final = bool(judgments and judgments[-1]["accepted"] and not invalid)
    result = dict(
        schema="evaluation/2",
        receipt=closed,
        judgments=judgments,
        review_ns=clock() - start,
        valid=not invalid,
        first_correct_ns=min(correct, default=None),
        accepted=final,
        lost=bool(correct and not final and not invalid),
        corrections=max(0, len(submissions) - 1),
    )
    if live:
        db.pin("receipt", authority, db.save(result))
    return result


class Script:
    def __init__(self, actions):
        self.actions = iter(actions)
        self.meta = {"synthetic": True}
        self.requests = []

    def open(self, instructions):
        pass

    def next(self, messages, budget, timeout):
        self.mark("request_sent")
        self.mark("request_accepted")
        value = next(self.actions, None)
        if value is None:
            raise TimeoutError()
        self.mark("first_visible")
        return value

    def close(self):
        pass
