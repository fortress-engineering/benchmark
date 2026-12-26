"""Metadata-only subscription checks outside trial clocks. No turn or release RPCs."""

import time
from contextlib import contextmanager
from pathlib import Path

from campaigns.archive import fingerprint
from campaigns.interruptions import availability
from execution.provider import ProviderError
from execution.subscription import guard, check_limit_fields, check_windows
from trials.release import MODEL, client_id
from trials.session import _Subscription
from trials.workspace import require


class Probe(_Subscription):
    """Run the actual guard in an empty ephemeral context. Deny any model turn."""

    capacity_confirmation = "direct-recheck/2"

    def send(self, **packet):
        require(
            packet.get("method")
            in {
                "initialize",
                "initialized",
                "account/read",
                "account/rateLimits/read",
                "model/list",
                "thread/start",
            },
            "metadata requests only",
        )
        return super().send(**packet)

    def rpc(self, method, params, deadline):
        reply = super().rpc(method, params, deadline)
        if method == "model/list":
            self.pages.append(
                dict(request=params, rows=reply["data"], cursor=reply.get("nextCursor"))
            )
        return reply


def observe(expected_client, service):
    """The returned evidence never authorizes inference, even on success."""
    require(client_id() == expected_client, "client drift")
    p = Probe(MODEL, "low", None)
    require(p.strict_capacity and p.service_pin == service, "unregistered service")
    p.pages = []
    record = dict(
        schema="availability/1",
        capacity_confirmation=p.capacity_confirmation,
        client=expected_client,
        service=service,
        started_ns=time.time_ns(),
        dispatch_authorized=False,
    )
    try:
        try:
            p.open("No assignment. Metadata check only.")
        finally:
            p.close()
    except (TimeoutError, BrokenPipeError, ProviderError) as exc:
        reason = str(exc)
        record["state"] = "billing"
        if isinstance(exc, (TimeoutError, BrokenPipeError)) or reason in (
            "app-server stopped",
            "provider interruption",
        ):
            record["state"] = "external-service"
        if reason == "subscription reserve reached":
            record["state"] = "capacity"
        if reason in (
            "observable service drift",
            "configuration unavailable",
            "unverified isolation or configuration",
        ):
            record["state"] = "environment"
    else:
        record["state"] = "available"
    require(not p.requests and not p.log, "unexpected inference")
    record.update(meta=p.meta, pages=p.pages, closed_ns=time.time_ns(), usage_rows=0)
    if record["state"] == "available":
        check(record, expected_client, service)
    return record


def check(record, expected_client, service):
    """Re-evaluate the denials and paginated catalog. A stale record is never sufficient."""
    m = record["meta"]
    pages = record["pages"]
    require(
        record["schema"] == "availability/1"
        and record["capacity_confirmation"] == "direct-recheck/2"
        and record["state"] == "available"
        and record["dispatch_authorized"] is False
        and record["client"] == expected_client
        and type(record["usage_rows"]) is int
        and record["usage_rows"] == 0
        and record["service"] == service == m["service"]
        and m["ephemeral"] is True
        and m["thread"]
        and m["effort"] == "low"
        and m["isolation"]
        == dict(
            model=MODEL,
            modelProvider="openai",
            isolatedDynamicTools=True,
            instructionSources=[],
            reasoningEffort="low",
            serviceTier="default",
            sandbox=dict(type="readOnly", networkAccess=False),
        ),
        "unverified metadata",
    )
    require(0 < len(pages) <= 40 and not pages[-1]["cursor"], "incomplete catalog")
    cursor = None
    seen = set()
    rows = []
    for page in pages:
        require(
            page["request"] == dict(includeHidden=False, cursor=cursor, limit=20)
            and cursor not in seen,
            "catalog pagination",
        )
        seen.add(cursor)
        rows.extend(x for x in page["rows"] if x["model"] == MODEL)
        cursor = page["cursor"]
    require(
        len(rows) == 1
        and fingerprint(rows[0]) == service
        and any(
            x["reasoningEffort"] == "low" for x in rows[0]["supportedReasoningEfforts"]
        ),
        "catalog drift",
    )
    require(len(m["included"]) == 1 and m["limits"], "missing confirmation")
    sample = m["included"][0]
    i = sample["index"]
    require(
        sample.get("allowed") is True
        and sample.get("consistent") is True
        and sample.get("service") == service
        and type(i) is int
        and 0 <= i < len(m["limits"]),
        "unconfirmed access",
    )
    for limits in m["limits"]:
        check_limit_fields(limits)
        guard(m["account"], limits)
    check_windows(m["limits"], record["closed_ns"])


def delay(record, failures, now):
    """Delay applies to probes only. Recheck even after an advertised reset."""
    state = record["state"]
    if state == "external-service":
        return availability(state, failures)[1]
    if state == "capacity":
        limits = (record["meta"]["limits"] or [None])[-1] or {}
        resets = []
        for name in ("primary", "secondary"):
            w = limits.get(name)
            if (
                isinstance(w, dict)
                and type(w.get("usedPercent")) in (float, int)
                and w["usedPercent"] >= 95
                and type(w.get("resetsAt")) is int
            ):
                resets.append(w["resetsAt"])
        if resets:
            return min(3600, max(60, max(resets) - now + 2))
        return 900
    return None


def wait_available(client, service, retain, *, deadline, sleep=time.sleep):
    """Only the metadata probe can repeat. Preserve each attempt before waiting."""
    failures = 0
    while time.time() < deadline:
        observation = observe(client, service)
        retain(observation)
        now = time.time()
        if observation["state"] == "available":
            require(now < deadline, "expired preflight")
            return observation
        seconds = delay(observation, failures, now)
        require(seconds is not None, "unverified eligibility: " + observation["state"])
        require(now + seconds < deadline, "preflight wait exceeds operating window")
        sleep(seconds)
        failures += 1
    raise TimeoutError("preflight deadline")


@contextmanager
def exclusive(path):
    """Hold an OS lock across verification, dispatch, grading and close. No stale PID recovery."""
    import os

    path = Path(path)
    require(
        path.parent.resolve(strict=True) == path.parent and not path.is_symlink(),
        "redirected lease",
    )
    with path.open("a+b") as handle:
        if os.name == "nt":
            import msvcrt

            handle.seek(0)
            msvcrt.locking(handle.fileno(), msvcrt.LK_NBLCK, 1)
        else:
            import fcntl

            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        yield
