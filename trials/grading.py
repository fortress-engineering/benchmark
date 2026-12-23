"""Validate sealed task-specific grading inputs and closed-session evidence."""

from campaigns.archive import canonical, fingerprint
from campaigns.population import plan
from .workspace import require


def roster(db, study):
    design = db.load(study, "balanced-design/1")
    require(
        fingerprint(
            plan(
                design["seed"],
                validation="validation" in design,
                continuation=design.get("continuation"),
            )
        )
        == study,
        "invalid study design",
    )
    return {slot["id"]: slot for slot in design["order"]}


def truth_record(db, key, study, slot, config):
    from .release import mirrored, pinned

    require(pinned(db, "seal", key) == key, "unsealed truth")
    truth = db.load(key, "trial-truth/1")
    require(
        truth["study"] == study
        and truth["slot"] == slot["id"]
        and truth["configuration"] == fingerprint(config)
        and config["minutes"] == slot["minutes"]
        and bool(config["predecessor"]) == bool(slot["after"] or slot["briefing"]),
        "wrong assignment",
    )
    for field in ("task", "judge", "oracle", "protocol"):
        mirrored(db, truth[field])
    require(
        {truth["judge"], truth["oracle"]} <= set(config["hidden"]),
        "exposed grading inputs",
    )
    for ref in config["hidden"]:
        mirrored(db, ref)
    checks = truth["checks"]
    require(
        isinstance(checks, dict)
        and set(checks) == {"primary", "hidden", "native", "adverse", "compatibility"},
        "grading groups",
    )
    for group, names in checks.items():
        require(
            isinstance(names, list)
            and (names or (group == "native" and config["readonly"]))
            and all(isinstance(name, str) and name.strip() for name in names)
            and len(names) == len(set(names)),
            "incomplete check plan",
        )
    return truth


def validate_verdict(db, authority, candidate, verdict):
    from .release import mirrored

    candidate_key = fingerprint(candidate)
    require(
        verdict["candidate"] == candidate_key and type(verdict["accepted"]) is bool,
        "unbound grade",
    )
    if authority is None:
        require(db.read(verdict["evidence"]), "empty rehearsal grade")
        return
    release = db.load(authority, "trial-release/1")
    truth_key = release["truth"]
    truth = db.load(truth_key, "trial-truth/1")
    mirrored(db, verdict["evidence"])
    grade = db.load(verdict["evidence"], "trial-grade/1")
    binding = dict(authority=authority, candidate=candidate_key, truth=truth_key)
    require(
        canonical(grade)
        == canonical(dict(schema="trial-grade/1", checks=grade["checks"], **binding))
        and set(grade["checks"]) == set(truth["checks"]),
        "foreign grade",
    )
    passed = True
    for group, names in truth["checks"].items():
        refs = grade["checks"][group]
        require(isinstance(refs, dict) and set(refs) == set(names), "missing check")
        for name, ref in refs.items():
            mirrored(db, ref)
            row = db.load(ref, "trial-check/1")
            require(
                type(row["passed"]) is bool
                and canonical(row)
                == canonical(
                    dict(
                        schema="trial-check/1",
                        group=group,
                        name=name,
                        passed=row["passed"],
                        artifact=row["artifact"],
                        **binding,
                    )
                ),
                "unbound check",
            )
            mirrored(db, row["artifact"])
            passed &= row["passed"]
    require(verdict["accepted"] is passed, "inconsistent verdict")
