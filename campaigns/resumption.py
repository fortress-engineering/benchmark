"""Prospective execution studies over a fixed scientific schedule.

An administrative change is never a new opportunity for a scored attempt.
Replayed records, licenses for new authorities and active control decisions
are separate. Custodians must authenticate the signatures externally.
"""

from campaigns.archive import canonical, check_id, fingerprint
from campaigns.interruptions import VERSION, inspect, unclaimed
from campaigns.recovery import _absent, exists
from campaigns.replica import validated
from trials import verify
from trials.release import client_id, conditions, mirrored, neutral_inputs, pinned
from trials.workspace import require

ADMINISTRATIVE = {
    "campaigns/continuation.py",
    "campaigns/study.py",
    "trials/release.py",
    "trials/verify.py",
    "measurements/enrollment.py",
}
ADDITIONS = {
    "campaigns/resumption.py",
    "campaigns/interruptions.py",
    "campaigns/availability.py",
}


def compare(db, prior, current):
    """Only replay, enrollment and authorization can change at this boundary."""
    old = prior["instruments"]
    new = current["instruments"]
    require(
        prior.get("recovery") in (None, VERSION)
        and prior["capacity_confirmation"] == "direct-recheck/2"
        and prior["validation"] == "guarded-replay/1"
        and canonical(current)
        == canonical(dict(prior, instruments=new, recovery=VERSION))
        and set(new) == set(old) | ADDITIONS,
        "changed participant conditions",
    )
    for path in sorted(new):
        if new[path] != old.get(path):
            require(path in ADMINISTRATIVE | ADDITIONS, "unapproved instrument change")
            mirrored(db, new[path])
            if path in old:
                mirrored(db, old[path])


def _identity(reg):
    return fingerprint([reg["client"], reg["conditions"], reg["tariff"]])


def _pointer(pair):
    return fingerprint([pair, "recovery"])


def _qualified(execution):
    return fingerprint([execution, "qualification"])


def _retired(db, old, new, key):
    unclaimed(db, old)
    source = db.load(old, "trial-release/1")
    require(
        all(
            new[k] == source[k]
            for k in ("study", "configuration", "slot", "truth", "procedure")
        )
        and source["slot"]
        and new["registration"] != source["registration"],
        "changed position",
    )
    require(
        pinned(db, "plan", fingerprint([source["registration"], source["index"]]))
        == old,
        "original identity",
    )
    record = db.load(key, "execution-study/1")
    require(
        record["study"] == source["study"]
        and record["retired"].get(source["slot"]) == old,
        "unreviewed retirement",
    )
    mirrored(db, key)


def slot_key(db, reg, release):
    """Prepare a parallel immutable binding; never overwrite an original pin."""
    study, slot = release["study"], release["slot"]
    key = fingerprint([study, slot])
    if "execution" in reg:
        execution = reg["execution"]
        item = db.load(execution, "execution-study/1")
        if old := item["retired"].get(slot):
            require(pinned(db, "plan", key) == old, "wrong retired authority")
            _retired(db, old, release, execution)
            return fingerprint([old, "renewal"])
    return key


def slot_authority(db, study, slot, *, optional=False):
    """There can be at most one renewal of an unused release in this version."""
    key = fingerprint([study, slot])
    if optional and not exists(db, "plan", key):
        return None
    old = pinned(db, "plan", key)
    renewal = fingerprint([old, "renewal"])
    if not exists(db, "plan", renewal):
        return old
    active = pinned(db, "plan", renewal)
    release = db.load(active, "trial-release/1")
    reg = db.load(release["registration"], "trial-registration/1")
    require(
        release["study"] == study
        and release["slot"] == slot
        and reg.get("execution")
        and old != active,
        "foreign renewal",
    )
    _retired(db, old, release, reg["execution"])
    _absent(db, "plan", fingerprint([active, "renewal"]))
    return active


def _suffix(db, study, offset, prior_profile):
    from campaigns.study import scope, wave

    order = scope(db, study)
    require(
        0 < offset < len(order) and order[offset]["stage"] == "B",
        "transition outside a primary suffix",
    )
    remaining = order[offset:]
    retired = {}
    for row in remaining:
        slot = row["id"]
        key = fingerprint([study, slot])
        if row["stage"] != "B":
            # Subsequent stages can be opened later, after a new stage decision.
            continue
        old = pinned(db, "plan", key)
        unclaimed(db, old)
        release = db.load(old, "trial-release/1")
        previous = db.load(release["registration"], "trial-registration/1")
        index = release["index"]
        require(
            release["slot"] == slot
            and release["study"] == previous["study"] == study
            and release["configuration"] == previous["configs"][index]
            and release["truth"] == previous["truths"][index]
            and previous["slots"][index] == slot
            and previous["neutral"] is False
            and pinned(db, "plan", fingerprint([release["registration"], index])) == old
            and _identity(previous) == prior_profile,
            "unverified original slot",
        )
        retired[slot] = old
    require(retired and len(set(retired.values())) == len(retired), "duplicate release")
    return dict(
        retired=retired,
        order=fingerprint(remaining),
        wave=fingerprint(wave(db, study, "B")),
    )


def _proposal(
    history, offset, previous, operator, reviewers, evidence, client, current
):
    db = history.db
    require(
        history.boundary
        and not history.execution
        and history.incident
        and previous[3]["conditions"].get("recovery") is None,
        "not a legacy incident boundary",
    )
    require(
        set(reviewers) == {"scientific", "technical"}
        and all(
            isinstance(s, str) and s.strip() for s in [operator, *reviewers.values()]
        )
        and len({s.strip().casefold() for s in [operator, *reviewers.values()]}) == 3,
        "independent transition review required",
    )
    require(
        set(evidence)
        == {
            "mandate",
            "authorization",
            "preregistration",
            "control_decision",
            "release_decision",
            "qualification_plan",
        },
        "incomplete transition record",
    )
    for digest in evidence.values():
        mirrored(db, digest)
    compare(db, previous[3]["conditions"], current)
    interrupted = inspect(history, offset, *previous)
    return dict(
        schema="execution-study/1",
        version=VERSION,
        study=history.study,
        offset=offset,
        operator=operator,
        reviewers=reviewers,
        evidence=evidence,
        context=history.context(offset),
        interrupted=interrupted,
        **_suffix(db, history.study, offset, history.profile),
        profile_before=history.profile,
        client=check_id(client),
        conditions=current,
        dispatch_authorized=False,
        retry_authorized=False,
    )


@validated
def proposal(db, study, offset, operator, reviewers, evidence):
    """Return a proposal for independent review. Do not alter the archive."""
    from campaigns.study import _before_pair

    h = _before_pair(db, study, offset)
    original = h.pair(offset)
    _absent(db, "seal", _pointer(original[0]))
    from campaigns.study import scope

    for row in scope(db, study)[offset:]:
        plan = fingerprint([study, row["id"]])
        if row["stage"] == "B":
            old = pinned(db, "plan", plan)
            _absent(db, "plan", fingerprint([old, "renewal"]))
        else:
            _absent(db, "plan", plan)
    return _proposal(
        h, offset, original, operator, reviewers, evidence, client_id(), conditions()
    )


def _decision(db, pair, execution):
    key = pinned(db, "seal", _pointer(pair))
    review = db.load(key, "recovery-approval/1")
    action = db.load(execution, "execution-study/1")
    mirrored(db, execution)
    require(
        review
        == dict(
            schema="recovery-approval/1",
            execution=execution,
            reviewers=action["reviewers"],
            decisions=review["decisions"],
            qualified=True,
            dispatch_authorized=False,
            retry_authorized=False,
        )
        and review["qualified"] is True
        and review["dispatch_authorized"] is False
        and review["retry_authorized"] is False
        and action["interrupted"]["pair"] == pair
        and set(review["decisions"]) == set(action["reviewers"])
        and len(set(review["decisions"].values())) == 2,
        "unapproved transition",
    )
    for role, digest in review["decisions"].items():
        mirrored(db, digest)
        item = db.load(digest, "execution-review/1")
        require(
            item["execution"] == execution
            and item["role"] == role
            and item["reviewer"] == action["reviewers"][role]
            and item["operator"] == action["operator"]
            and item["approved"] is True
            and item["dispatch_authorized"] is False
            and item["blockers"] == [],
            "negative or foreign transition review",
        )
        mirrored(db, item["evidence"])
    return key


def registration_scope(db, execution, study, operator, reviewer, neutral, slots):
    record = db.load(check_id(execution), "execution-study/1")
    mirrored(db, execution)
    require(
        record["operator"] == operator
        and reviewer == record["reviewers"]["technical" if neutral else "scientific"],
        "execution signers",
    )
    if neutral:
        pair = db.load(study, "neutral-pair/1")
        require(
            (
                pair.get("qualification_for") == execution
                and "study" not in pair
                and "execution" not in pair
            )
            or (
                pair.get("study") == record["study"]
                and pair.get("execution") == execution
                and "qualification_for" not in pair
            ),
            "wrong neutral purpose",
        )
    else:
        order = db.load(record["study"], "balanced-design/1")["order"]
        selected = set(slots)
        require(
            study == record["study"]
            and [r["id"] for r in order[record["offset"] :] if r["id"] in selected]
            == slots,
            "wrong execution population",
        )


def _transition(history, offset, pair, context):
    db = history.db
    key = pinned(db, "seal", _pointer(pair))
    execution = db.load(key, "recovery-approval/1")["execution"]
    _decision(db, pair, execution)
    item = db.load(execution, "execution-study/1")
    previous = history.check_pair(pair, context)
    fields = ("operator", "reviewers", "evidence", "client", "conditions")
    expected = _proposal(history, offset, previous, *(item[f] for f in fields))
    require(fingerprint(expected) == execution, "execution drift")
    history.execution = execution
    history.profile = fingerprint([item["client"], item["conditions"], None])
    return key


def _calibration(history):
    db = history.db
    pair = pinned(db, "seal", _qualified(history.execution))
    record = db.load(pair, "neutral-pair/1")
    require(
        "study" not in record and record["qualification_for"] == history.execution,
        "qualification must be distinct",
    )
    registration = pinned(db, "registration", pair)
    reg = db.load(registration, "trial-registration/1")
    require(reg["study"] == pair and reg["neutral"] is True, "wrong qualification")
    history.conditions(reg)
    method = neutral_inputs(db, registration, reg)
    files = db.load(method, "neutral-method/1")["files"]
    require(
        history.exercise
        == fingerprint([record["source"], record["rubric"], record["configs"], files]),
        "qualification materials changed",
    )
    return pair, registration, method, reg


@validated
def qualification_eligible(db, reg):
    """Check the entire predecessor before either standalone qualification claim."""
    from campaigns.study import _before_pair

    item = db.load(reg["execution"], "execution-study/1")
    offset = item["offset"]
    history = _before_pair(db, item["study"], offset)
    pair = pinned(db, "seal", fingerprint([history.study, "control", offset]))
    _transition(history, offset, pair, history.context(offset))
    require(_calibration(history)[1] == fingerprint(reg), "unapproved qualification")


def _passed(history):
    db = history.db
    pair, registration, method, reg = _calibration(history)
    for suffix in ("failure", "hold", "recovery"):
        _absent(db, "seal", fingerprint([pair, suffix]))
    results = []
    for i in (0, 1):
        auth = pinned(db, "plan", fingerprint([registration, i]))
        release = db.load(auth, "trial-release/1")
        result = verify(db, pinned(db, "receipt", auth))
        raw = db.load(result["receipt"], "trial-session/1")
        require(
            release["registration"] == registration
            and release["index"] == i
            and release["procedure"] == method
            and raw["status"] == "submitted"
            and raw["submissions"]
            and result["graded"] is False
            and not history.observe(auth, reg, result, raw),
            "client qualification failed",
        )
        results.append(fingerprint(result))
    key = pinned(db, "seal", fingerprint([pair, "review"]))
    record = db.load(key, "client-qualification/1")
    require(
        record["pair"] == pair
        and record["registration"] == registration
        and record["method"] == method
        and record["results"] == results
        and record["reviewer"] == reg["reviewer"]
        and record["execution"] == history.execution
        and canonical(record["correct"]) == canonical([True, True])
        and record["continuous"] is True
        and len(record["evidence"]) == 2
        and record["dispatch_authorized"] is False,
        "unqualified client",
    )
    for digest in [*record["evidence"], record["comparison"]]:
        mirrored(db, digest)
    return key


def recover(history, offset, pair, context):
    """Replay the binding before allocating a whole fresh control at the same offset."""
    db = history.db
    if not history.execution:
        key = _transition(history, offset, pair, context)
        history.holds.append(_passed(history))
        return key
    # A later interruption on the same client is not a new technical transition.
    # At most one fresh allocation per boundary. A second failure goes to review.
    require("replaces" not in context, "replacement interrupted")
    original = history.check_pair(pair, context)
    record = inspect(history, offset, *original)
    key = pinned(db, "seal", _pointer(pair))
    hold = db.load(key, "neutral-interruption/1")
    require(
        fingerprint(
            dict(
                schema="neutral-interruption/1",
                version=VERSION,
                execution=history.execution,
                context=context,
                interrupted=record,
                reviewer=original[3]["reviewer"],
                evidence=hold["evidence"],
                allow_new_registration=True,
                dispatch_authorized=False,
                retry_authorized=False,
            )
        )
        == key,
        "unapproved interruption",
    )
    mirrored(db, hold["evidence"])
    return key
