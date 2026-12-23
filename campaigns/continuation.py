"""Prospective admission after an interrupted pilot boundary. Never remap a receipt."""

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
    require(interrupted(history, cut, *previous) == link["hold"], "wrong interruption")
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
            if not exists(db, "seal", fingerprint([key, "hold"])):
                break
            pair = history.check_pair(key, context)
            hold = interrupted(history, offset, *pair)
            require(hold not in history.holds, "control cycle")
            history.holds.append(hold)
            pointer = [history.study, "control", offset, hold]
            context = dict(context, replaces=hold)
    return fingerprint(pointer), context
