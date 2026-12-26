"""Prospective study transitions. Never remap a receipt."""

from campaigns.archive import fingerprint
from campaigns.recovery import _absent, exists, interrupted
from trials.release import mirrored, pinned
from trials.workspace import require


def resume(db, study, order, offset, link):
    """Reconcile the immutable predecessor and the independent bridge decision."""
    from campaigns.study import _before_pair, scope, wave

    parent, cut = link["parent"], link["offset"]
    require(offset >= cut and scope(db, parent) == order, "continuation schedule")
    history = _before_pair(db, parent, cut)
    previous = history.pair(cut)
    for row in order[:cut]:
        _absent(db, "plan", fingerprint([study, row["id"]]))
    for row in order[cut:]:
        slot = fingerprint([parent, row["id"]])
        if exists(db, "plan", slot):
            key = pinned(db, "plan", slot)
            _absent(db, "start", key)
            _absent(db, "receipt", key)
            _absent(db, "receipt", fingerprint([key, "raw"]))
            _absent(db, "receipt", fingerprint([key, "step", 1]))
    if "failure" in link:
        return successor(history, study, order, cut, link, previous)
    require(interrupted(history, cut, *previous) == link["hold"], "wrong interruption")
    bridge = pinned(db, "seal", fingerprint([parent, "continuation"]))
    decision = db.load(bridge, "study-continuation/1")
    before = wave(db, parent, "A")
    after = wave(db, study, "A")
    for field in ("protocol", "subjects", "tasks"):
        require(before[field] == after[field], "changed pilot materials")
    reg = previous[3]
    prior = reg["conditions"]
    current = decision["conditions"]
    require(
        current
        == dict(
            prior,
            capacity_confirmation="direct-recheck/2",
            instruments=current["instruments"],
        )
        and prior["capacity_confirmation"] == "direct-recheck/1",
        "unexpected condition change",
    )
    require(
        decision["study"] == study
        and decision["parent"] == parent
        and decision["hold"] == link["hold"]
        and decision["reviewer"] == reg["reviewer"] != reg["operator"]
        and decision["wave"] == fingerprint(after)
        and decision["previous_wave"] == fingerprint(before)
        and decision["qualified"] is True
        and decision["dispatch_authorized"] is False,
        "unreviewed continuation",
    )
    for field in ("evidence", "qualification", "method"):
        mirrored(db, decision[field])
    judge_binding(db, before, after, prior, current)
    history.study = study
    history.profile = fingerprint([reg["client"], current, reg["tariff"]])
    pair = db.load(previous[0], "neutral-pair/1")
    history.exercise = fingerprint(
        [
            pair["source"],
            pair["rubric"],
            pair["configs"],
            db.load(decision["method"], "neutral-method/1")["files"],
        ]
    )
    qualification(history, decision, reg)
    history.boundary = bridge
    history.holds.append(link["hold"])
    return history


def successor(history, study, order, cut, link, previous):
    """Open a separately authorized suffix after terminal control failure.

    Keep the complete preceding timeline for isolation and attribution. No
    historical observation contributes to a successor cell or denominator.
    """
    from campaigns.recovery import failed_edit
    from campaigns.study import wave

    db, parent = history.db, link["parent"]
    require(history.study == parent and not history.incident, "wrong parent")
    failure = failed_edit(history, cut, *previous)
    require(link["failure"] == failure, "wrong terminal failure")
    bridge = pinned(db, "seal", fingerprint([parent, "successor"]))
    decision = db.load(bridge, "study-successor/1")
    reg = previous[3]
    before = reg["conditions"]
    after = decision["conditions"]
    require(
        before["capacity_confirmation"] == "direct-recheck/2"
        and after == dict(before, instruments=after["instruments"])
        and before["instruments"].keys() == after["instruments"].keys(),
        "policy drift",
    )
    changed = {
        p for p, v in before["instruments"].items() if after["instruments"][p] != v
    }
    require(
        changed
        <= {
            "campaigns/population.py",
            "campaigns/continuation.py",
            "campaigns/recovery.py",
            "measurements/enrollment.py",
        },
        "unapproved instrument",
    )
    for path in changed:
        mirrored(db, before["instruments"][path])
        mirrored(db, after["instruments"][path])
    for stage in ("A", "B"):
        old, new = wave(db, parent, stage), wave(db, study, stage)
        require(
            all(new[k] == old[k] for k in ("protocol", "tasks", "subjects", "judge")),
            "changed materials",
        )
        if stage == "A":
            predecessor = fingerprint(new)
        else:
            require(new["prior"] == predecessor, "wrong ancestry")
    require(
        decision["parent"] == parent
        and decision["study"] == study
        and decision["failure"] == failure
        and decision["reviewer"] == reg["reviewer"] != reg["operator"]
        and decision["wave"] == fingerprint(new)
        and decision["previous_wave"] == fingerprint(old)
        and decision["order"] == fingerprint(order[cut:])
        and decision["dispatch_authorized"] is False
        and decision["retry_authorized"] is False
        and decision["qualified"] is True,
        "unreviewed successor",
    )
    for k in ("evidence", "authorization", "preregistration"):
        mirrored(db, decision[k])
    history.study = study
    history.profile = fingerprint([reg["client"], after, reg["tariff"]])
    history.boundary = bridge
    history.prior = failure
    history.opening = cut
    history.sources.clear()
    history.controls.clear()
    history.incidents.clear()
    history.holds.clear()
    return history


def judge_binding(db, before, after, prior, current):
    from campaigns.judge import JUDGE_FILES

    for wave, policy in ((before, prior), (after, current)):
        mirrored(db, wave["judge"])
        sources = {p: policy["instruments"][p] for p in JUDGE_FILES}
        require(
            fingerprint(dict(schema="behavior-judge/1", sources=sources))
            == wave["judge"],
            "judge binding",
        )
        for path, key in sources.items():
            mirrored(db, key)
            require(
                path == "trials/grading.py" or prior["instruments"][path] == key,
                "changed evaluator",
            )


def qualification(history, decision, previous):
    """Qualification is unscored and must follow the hold on the same timeline."""
    from trials import verify
    from trials.release import neutral_inputs

    db = history.db
    report = db.load(decision["qualification"], "private-neutral-qualification/1")
    registration = report["registration"]
    reg = db.load(registration, "trial-registration/1")
    pair = db.load(reg["study"], "neutral-pair/1")
    method = neutral_inputs(db, registration, reg)
    require(
        reg["neutral"] is True
        and reg["operator"] == previous["operator"]
        and decision["reviewer"].strip().casefold()
        != reg["operator"].strip().casefold()
        and "study" not in pair
        and report["method"] == method == decision["method"]
        and report["scored"] is False
        and report["comparison_authorized"] is False
        and len(report["entries"]) == 2
        and reg["configs"] == previous["configs"]
        and reg["conditions"] == decision["conditions"],
        "qualification drift",
    )
    for index, entry in enumerate(report["entries"]):
        auth = pinned(db, "plan", fingerprint([registration, index]))
        key = pinned(db, "receipt", auth)
        outcome = verify(db, key)
        raw = db.load(outcome["receipt"], "trial-session/1")
        release = db.load(auth, "trial-release/1")
        label = ("reading", "editing")[index]
        mirrored(db, entry["verdict"])
        verdict = db.load(entry["verdict"], "neutral-" + label + "/1")
        require(
            entry["passed"] is True
            and entry["result"] == key == verdict["result"]
            and entry["authority"] == auth == raw["authority"]
            and entry["receipt"] == outcome["receipt"]
            and release["procedure"] == method
            and release["registration"] == registration
            and release["index"] == index
            and verdict["reviewer"] == reg["reviewer"]
            and verdict["passed"] is True
            and raw["status"] == "submitted"
            and raw["submissions"]
            and not outcome["graded"]
            and not history.observe(auth, reg, outcome, raw),
            "unqualified exercise",
        )
        mirrored(db, verdict["evidence"])
        if not index:
            require(
                pinned(db, "seal", fingerprint([auth, "reading"])) == entry["verdict"],
                "unbound reading",
            )


def allocation(history, offset):
    """Find the sole active allocation, verifying each consumed invalid predecessor."""
    db = history.db
    pointer = [history.study, "control", offset]
    context = history.context(offset)
    if history.boundary:
        while exists(db, "seal", fingerprint(pointer)):
            key = pinned(db, "seal", fingerprint(pointer))
            if hasattr(history, "opening"):
                _absent(db, "seal", fingerprint([key, "failure"]))
            if exists(db, "seal", fingerprint([key, "recovery"])):
                from campaigns.resumption import recover

                hold = recover(history, offset, key, context)
                require(hold not in history.holds, "control cycle")
                history.holds.append(hold)
                pointer = [history.study, "control", offset, hold]
                context = dict(history.context(offset), replaces=hold)
                continue
            if not exists(db, "seal", fingerprint([key, "hold"])):
                break
            require(not history.execution, "use the registered recovery protocol")
            require(offset != getattr(history, "opening", None), "terminal opening")
            pair = history.check_pair(key, context)
            hold = interrupted(history, offset, *pair)
            require(hold not in history.holds, "control cycle")
            history.holds.append(hold)
            pointer = [history.study, "control", offset, hold]
            context = dict(context, replaces=hold)
    return fingerprint(pointer), context
