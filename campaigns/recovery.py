"""Replay a consumed neutral control. A hold cannot satisfy a control boundary."""

from campaigns.archive import fingerprint
from trials import verify
from trials.release import mirrored, pinned, released
from trials.workspace import require


def exists(db, namespace, key):
    """Any pin on either mirror precludes treating this slot as unused."""
    for store in (db, db.replica):
        path = store.confined(store.root / "refs" / namespace / key)
        try:
            path.lstat()
        except FileNotFoundError:
            continue
        return True
    return False


def _absent(db, space, key):
    require(not exists(db, space, key), "conflicting control " + space)


def _capacity_failure(history, raw):
    meta = raw["metadata"]
    events = raw["events"]
    # verify() has replayed the event grammar and journal. Only setup or an
    # unfinished request can end here, never an action or its processing.
    require(
        raw["invalid"] == "ProviderError"
        and raw["status"] == "invalid"
        and raw["incomplete"] is True
        and not raw["submissions"]
        and meta.get("failure") == "cannot confirm included-only capacity"
        and events[-3]["event"] == "interrupted"
        and events[-4]["event"]
        in ("start", "preflight", "request_sent", "request_accepted", "first_visible"),
        "unqualified control interruption",
    )
    if events[-4]["event"] in ("request_accepted", "first_visible"):
        index = -5 if events[-4]["event"] == "first_visible" else -4
        turn = events[index]["turn"]
        require(turn in history.turns, "unobserved turn")
        if "withheld" in meta:
            require(meta["withheld"]["turn"] == turn, "foreign withheld response")
        for check in meta.get("rechecks", []):
            if check.get("confirmed") is not True:
                require(
                    check["turn"] == turn
                    and check["capacity"] == events[index - 1]["capacity"],
                    "foreign pending recheck",
                )


def interrupted(history, offset, pair, registration, method, reg):
    """Consume an already allocated history.pair(offset) in its validation scope.

    The custodian authenticates the independent reviewer and evidence externally.
    No decision, incident clearance, scoring permission or dispatch is issued.
    """
    db = history.db
    require(
        reg["neutral"] is True
        and reg["study"] == pair
        and fingerprint(reg) == registration
        and type(offset) is int
        and db.load(pair, "neutral-pair/1")["offset"] == offset,
        "wrong control registration",
    )
    _absent(db, "seal", fingerprint([pair, "review"]))
    results = []
    failed = False
    for index in (0, 1):
        auth = pinned(db, "plan", fingerprint([registration, index]))
        _, _, release = released(db, auth, historical=True)
        require(
            release["registration"] == registration
            and release["index"] == index
            and release["procedure"] == method,
            "wrong control release",
        )
        if failed:
            _absent(db, "start", auth)
            _absent(db, "receipt", auth)
            _absent(db, "receipt", fingerprint([auth, "raw"]))
            _absent(db, "receipt", fingerprint([auth, "step", 1]))
            continue

        digest = pinned(db, "receipt", auth)
        # For edits verify() also replays earlier_exercise, including the
        # exact answer, accounting, interference and sealed reading review.
        result = verify(db, digest)
        raw = db.load(result["receipt"], "trial-session/1")
        start = db.load(pinned(db, "start", auth), "trial-start/1")
        require(
            result["graded"] is False
            and result["evaluation_error"] is None
            and type(start["started_utc_ns"]) is type(raw["started_utc_ns"]) is int
            and start["started_utc_ns"] > 0,
            "invalid control session",
        )
        incident = history.observe(auth, reg, result, raw)
        results.append(digest)
        failed = not result["valid"]
        if failed:
            _capacity_failure(history, raw)
            _absent(db, "seal", fingerprint([auth, "reading"]))
        else:
            require(index == 0 and not incident, "no eligible control interruption")

    key = pinned(db, "seal", fingerprint([pair, "hold"]))
    hold = db.load(key, "trial-control-hold/1")
    expected = dict(
        schema="trial-control-hold/1",
        pair=pair,
        registration=registration,
        method=method,
        reviewer=reg["reviewer"],
        results=results,
        evidence=hold["evidence"],
        allow_new_registration=True,
        dispatch_authorized=False,
    )
    require(failed and fingerprint(expected) == key, "unbound control hold")
    mirrored(db, hold["evidence"])
    return key


def failed_edit(history, offset, pair, registration, method, reg):
    """Consume an already allocated history.pair(offset) in its validation scope.

    The custodian authenticates the independent reviewer and evidence externally.
    No decision, incident clearance, scoring permission or dispatch is issued.
    """
    db = history.db
    require(
        reg["neutral"] is True
        and reg["study"] == pair
        and fingerprint(reg) == registration
        and type(offset) is int
        and db.load(pair, "neutral-pair/1")["offset"] == offset,
        "wrong control registration",
    )
    _absent(db, "seal", fingerprint([pair, "review"]))
    _absent(db, "seal", fingerprint([pair, "hold"]))
    results = []
    for index in (0, 1):
        auth = pinned(db, "plan", fingerprint([registration, index]))
        _, _, release = released(db, auth, historical=True)
        require(
            release["registration"] == registration
            and release["index"] == index
            and release["procedure"] == method,
            "wrong control release",
        )
        digest = pinned(db, "receipt", auth)
        # For edits verify() also replays earlier_exercise, including the
        # exact answer, accounting, interference and sealed reading review.
        result = verify(db, digest)
        raw = db.load(result["receipt"], "trial-session/1")
        start = db.load(pinned(db, "start", auth), "trial-start/1")
        require(
            result["graded"] is False
            and result["evaluation_error"] is None
            and type(start["started_utc_ns"]) is type(raw["started_utc_ns"]) is int
            and start["started_utc_ns"] > 0,
            "invalid control session",
        )
        require(
            result["valid"] is True
            and raw["status"] == "submitted"
            and raw["submissions"]
            and raw["incomplete"] is False
            and not history.observe(auth, reg, result, raw),
            "control was not a complete submission",
        )
        results.append(digest)
    key = pinned(db, "seal", fingerprint([pair, "failure"]))
    failure = db.load(key, "neutral-failure/1")
    expected = dict(
        schema="neutral-failure/1",
        pair=pair,
        registration=registration,
        method=method,
        reviewer=reg["reviewer"],
        results=results,
        editing=failure["editing"],
        dispatch_authorized=False,
        retry_authorized=False,
        evidence=failure["evidence"],
    )
    require(fingerprint(expected) == key, "unbound control failure")
    mirrored(db, failure["evidence"])
    mirrored(db, failure["editing"])
    verdict = db.load(failure["editing"], "neutral-editing/1")
    require(
        verdict["result"] == results[1]
        and verdict["reviewer"] == reg["reviewer"]
        and verdict["passed"] is False,
        "missing adverse verdict",
    )
    mirrored(db, verdict["evidence"])
    return key
