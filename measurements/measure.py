"""Replay one registered objective and cell from private, content-addressed records."""

from campaigns.archive import canonical, fingerprint
from trials.release import mirrored
from .enrollment import reconcile
from . import require
from .registry import calculate, registry, validate
from .readiness import rule, product
from .observations import study, decisions, ids

SCALES = ("small", "moderate", "large", "enterprise")
ARMS = ("conventional_go", "hexagonal", "clean", "domain_driven")

CHANNELS = {
    "E01": "session",
    "E02": "session",
    "E03": "session",
    "E04": "session",
    "E05": "double coding",
    "E06": "census",
    "E07": "census",
    "E08": "session",
    "E09": "mutation",
    "E10": "change review",
    "A01": "transfer",
    "A02": "comprehension",
    "A03": "separate blind correction study",
    "A04": "maintenance",
    "A05": "session",
    "A06": "replacement",
    "A07": "separate assistance study",
    "A08": "separate adoption study",
    "A09": "native commands",
    "A10": "separate intervention study",
    "X01": "handoff",
    "X02": "documentation audit",
    "X03": "prediction",
    "X04": "change review",
}


def coverage():
    defs = registry()["items"]
    return {
        k: dict(
            definition=fingerprint(d),
            scales=list(SCALES),
            channel=CHANNELS.get(
                k,
                "excluded Standard contrast"
                if "-" in k
                else "external product or field research",
            ),
            unit=d["formulas"],
        )
        for k, d in defs.items()
    }


def metric(db, item, values, source):
    spec = registry()["items"][item]
    require(db.read(source), "measurement source")
    keys = {
        k: db.save({"source": source, k: v}) if v is not None else None
        for k, v in values.items()
    }
    totals = {m["denominator"]: values[m["denominator"]] for m in spec["measures"]}
    return calculate(item, values, keys, totals, db.read)


def instrument(key, truth, events, item=None):
    """One normalized opportunity. Pure arithmetic on trusted, independently coded inputs."""
    item = item or registry()["items"][key]
    require(
        key == item["id"] and isinstance(truth, dict) and isinstance(events, dict),
        "objective",
    )
    try:
        if "-" in key:
            values, detail = rule(item, truth, events), {}
        elif key.startswith(("F", "R")):
            values, detail = product(key, truth, events)
        elif key == "E05":
            values, detail = decisions(truth, events)
        else:
            values, detail = study(key, truth, events), {}
        validate(key, item, values)
    except (KeyError, TypeError, IndexError, OverflowError) as exc:
        raise ValueError("malformed evidence for " + key) from exc
    return values, detail


def design(db, plan):
    spec = db.load(plan, "measurement-plan/1")
    key = spec["objective"]
    item = registry()["items"][key]
    require(
        spec["definition"] == fingerprint(item)
        and spec["units"]
        and all(spec["units"])
        and spec["cell"]
        and db.read(spec["protocol"]),
        "unbound design",
    )
    mode = spec["mode"]
    require(
        mode == "control"
        or (mode == "field" and key.startswith("R"))
        or (
            mode == "competitor"
            and key in CHANNELS
            and spec["arm"] in ARMS
            and spec["scale"] in SCALES
        ),
        "inapplicable population",
    )
    authors = ids(spec["authors"])
    reviewers = ids(spec["reviewers"])
    require(
        authors and len(reviewers) >= 2 and authors.isdisjoint(reviewers),
        "review independence",
    )
    return spec, item


def scored_session(spec):
    return spec["mode"] == "competitor" and CHANNELS[spec["objective"]] == "session"


def measure(db, plan, observations):
    """One plan, one cell. Recompute all denominators from the closed opportunity ledger."""
    spec, item = design(db, plan)
    key = spec["objective"]
    require(set(spec["units"]) == set(observations), "planned units")
    enrollment = None
    if scored_session(spec):
        enrollment, derived, slots = reconcile(db, plan, spec)
        mirrored(db, spec["protocol"])

    def record(digest, schema):
        row = db.load(digest, schema)
        if enrollment:
            mirrored(db, digest)
            mirrored(db, row["source"])
        return row

    names = {m[k] for m in item["measures"] for k in ("numerator", "denominator")}
    known = dict.fromkeys(sorted(names), 0)
    counts = dict.fromkeys(known, 0)
    detail = {}
    missing = []
    excluded = {}
    sources = set()
    turns = set()
    threads = set()
    for unit in sorted(observations):
        trial = record(spec["units"][unit], "measurement-truth/1")
        require(
            trial["unit"] == unit
            and trial["objective"] == key
            and db.read(trial["source"]),
            "foreign truth",
        )
        ref = observations[unit]
        if enrollment:
            disposition = enrollment["ledger"][unit]
            require(
                not trial.get("inapplicable")
                and trial["truth"]["limit_seconds"] == 60 * slots[unit]["minutes"],
                "wrong trial eligibility or clock",
            )
            if disposition["status"] in ("blocked-parent", "blocked-card"):
                require(ref is None, "scored blocked position")
                excluded[unit] = disposition["status"]
                continue
        if trial.get("inapplicable"):
            require(
                ref is None and isinstance(trial["inapplicable"], str),
                "scored exclusion",
            )
            excluded[unit] = trial["inapplicable"]
            continue
        if ref is None:
            missing.append(unit)
            continue
        row = record(ref, "measurement-record/1")
        require(
            row["plan"] == plan
            and row["unit"] == unit
            and row["source"] not in sources
            and db.read(row["source"]),
            "foreign or repeated observation",
        )
        sources.add(row["source"])
        if enrollment:
            require(
                row["source"] == disposition["source"]
                and (row["status"] == "invalid")
                == (disposition["status"] == "invalid"),
                "receipt or status substitution",
            )
        # Reviewers endorse identical coded events and source. Authentication and
        # allocation concealment remain external release requirements.
        payload = fingerprint({k: v for k, v in row.items() if k != "reviews"})
        require(
            len(row["reviews"]) == 2 and set(row["reviews"]) <= set(spec["reviewers"]),
            "unapproved review",
        )
        sheets = set()
        for reviewer, digest in row["reviews"].items():
            review = record(digest, "measurement-review/1")
            require(
                review["reviewer"] == reviewer
                and review["payload"] == payload
                and review["source"] not in sheets
                and db.read(review["source"]),
                "unbound review",
            )
            sheets.add(review["source"])
        if row["status"] == "invalid":
            require(row["reason"] and db.read(row["incident"]), "unexplained exclusion")
            if enrollment:
                mirrored(db, row["incident"])
            excluded[unit] = row["reason"]
            continue
        require(row["status"] == "valid", "unrecognized status")
        events = row["events"]
        if enrollment:
            require(
                canonical(events) == canonical(derived[unit]), "trial event mismatch"
            )
            events = derived[unit]
        if CHANNELS.get(key) == "session":
            thread = events["thread"]
            require(thread and thread not in threads, "reused thread")
            threads.add(thread)
            if key == "E04":
                require(turns.isdisjoint(events["turns"]), "reused provider turn")
                turns.update(events["turns"])
        values, info = instrument(key, trial["truth"], events, item)
        detail[unit] = dict(values=values, diagnostics=info)
        for name, v in values.items():
            if v is not None:
                known[name] += v
                counts[name] += 1
    n = len(detail) + len(missing)
    totals = {k: v if n and counts[k] == n else None for k, v in known.items()}
    root = db.save(
        dict(schema="measurement-input/1", plan=plan, observations=observations)
    )
    if enrollment:
        mirrored(db, root)
    result = metric(db, key, totals, root)
    return dict(
        schema="measurement-cell/1",
        source=root,
        mode=spec["mode"],
        cell=spec["cell"],
        objective=key,
        details=detail,
        eligible=n,
        excluded=excluded,
        missing=missing,
        observed=counts,
        known=known,
        metric=result,
        enrollment=enrollment,
        blocked=bool(
            not n
            or (
                enrollment and (enrollment["blocked"] or enrollment["scope"] != "stage")
            )
            or missing
            or any(v is None for v in result["values"].values())
            or any(v["diagnostics"].get("blocked") for v in detail.values())
        ),
    )


def replay(db, source):
    data = db.load(source, "measurement-input/1")
    if scored_session(db.load(data["plan"], "measurement-plan/1")):
        # Check the original before reconstruction can recreate a missing copy.
        mirrored(db, source)
    result = measure(db, data["plan"], data["observations"])
    require(result["source"] == source, "noncanonical measurement input")
    return result
