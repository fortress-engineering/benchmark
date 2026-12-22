"""Offline protocol for Edition 3.1. Has no execution or release entry point."""

from functools import lru_cache

from campaigns.archive import fingerprint
from edition2.checkpoints import require
from edition3.campaign import CONDITIONS, PRIMARY, TASKS, key, population, schedule
from edition3.exports import ARMS, SCALES


def limits(rows):
    # Preserve parent balance. Withhold the entire transfer contrast if practice
    # would expose a held tier. Never re-pair with a more convenient predecessor.
    def count(items):
        return dict(
            slots=len(items),
            seconds=sum(r["ceiling_ms"] for r in items) // 1000,
            primary=sum(r["task"] in PRIMARY for r in items),
        )

    full = population(rows)
    subset = [
        r
        for r in rows
        if r["scale"] != "enterprise"
        and r["project"] != "enterprise"
        and not (r["scale"] == "large" and r["task"] in ("transfer", "unassisted"))
    ]
    return dict(
        full=full,
        design=count(rows),
        bounded=count(subset),
        held=count([r for r in rows if r not in subset]),
    )


def registration(db, stage, qa):
    require(stage["edition"] == "3.1", "edition")
    seed = stage["schedule_seed"]
    slots = schedule(seed)
    require(len(stage["keys"]) == len(SCALES) * len(ARMS) * len(TASKS), "population")
    exposure = {}

    @lru_cache(None)
    def objects(ref):
        return set(db.snapshot(ref).values())

    prompts = {}
    for s in SCALES:
        for task in TASKS:
            variants = set()
            for a in ARMS:
                name = key(s, a, task)
                spec = db.load(stage["keys"][name], "assignment/3")
                require(
                    [spec[k] for k in ("edition", "scale", "arm", "task")]
                    == ["3.1", s, a, task],
                    "identity",
                )
                for k in ("source", "truth", "reference", "adverse"):
                    db.read(spec[k])
                require(
                    not objects(spec["source"]).intersection(
                        spec.get(k)
                        for k in ("truth", "behavior", "alternate", "substitute")
                    ),
                    "leak",
                )
                variants.add((spec["prompt"], spec["behavior"], spec["alternate"]))
                exposure[name] = spec["source"]
                require(
                    prompts.setdefault(task, spec["prompt"]) == spec["prompt"],
                    "unmatched scale",
                )
            require(len(variants) == 1, "unmatched profile")
    return dict(
        schema="registration/3.1",
        conditions={**CONDITIONS, "edition": "3.1"},
        seed=seed,
        slots=slots,
        counts=limits(slots),
        keys=stage["keys"],
        qualification=qa,
        holdout=stage["holdout"],
        baseline=fingerprint(exposure),
        authorized=False,
        withheld=["enterprise"],
        scope="bounded serial workflows only",
        four_scale_eligible=False,
    )
