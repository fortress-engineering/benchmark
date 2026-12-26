"""Content-bound preparation. Consent and signer authentication are external decisions."""

import sys
import os
from pathlib import Path

from campaigns.archive import canonical, check_id, fingerprint, identity
from campaigns.replica import Replicated, validation
from execution.subscription import client_id
from execution.sandbox import IMAGE

from .grading import roster, truth_record
from .workspace import CAPACITY, RESERVE, GUIDE, check_tree, modules, require

MODEL = "gpt-6.3-astra"
GATES = frozenset(
    "continuity capacity custody truth_release fidelity consent environment calibration isolation subscription safety".split()
)


def conditions():
    root = Path(__file__).resolve().parent.parent
    paths = [
        "trials/" + p + ".py"
        for p in ("__init__", "release", "session", "workspace", "verify", "grading")
    ]
    paths += [
        "campaigns/archive.py",
        "campaigns/guard.py",
        "campaigns/population.py",
        "campaigns/replica.py",
        "execution/provider.py",
        "execution/subscription.py",
        "execution/worker.py",
        "execution/sandbox.py",
        "execution/Dockerfile",
        "campaigns/study.py",
        "campaigns/recovery.py",
        "campaigns/resumption.py",
        "campaigns/interruptions.py",
        "campaigns/availability.py",
        "campaigns/continuation.py",
        "measurements/interference.py",
        "measurements/__init__.py",
        "measurements/inference.py",
        "measurements/enrollment.py",
        "campaigns/native.py",
        "campaigns/judge.py",
    ]
    return dict(
        validation="guarded-replay/1",
        recovery="reviewed-interruption/1",
        amendment="observable-service/1",
        capacity_confirmation="direct-recheck/2",
        message_diagnostics="message-incident/1",
        terminal_action="matched-echo/2",
        start_order="bound-lifecycle/1",
        service_identity=check_id(os.environ.get("BENCHMARK_SERVICE")),
        subscription="shared-included",
        model=MODEL,
        reasoning="low",
        service="default",
        access="included only",
        delegation=False,
        image=IMAGE,
        minutes=[15, 30, 60],
        maximum_submissions=3,
        capacity=CAPACITY.copy(),
        reserve=RESERVE.copy(),
        guide=GUIDE
        + "Send the JSON object once in the final answer only. Do not emit commentary, progress updates or partial answers.\n",
        python=sys.version,
        instruments={p: identity((root / p).read_bytes()) for p in paths},
    )


def configuration(
    db, source, prompt, minutes, *, readonly=False, hidden=(), predecessor=None
):
    require(type(minutes) is int and minutes in (15, 30, 60), "invalid task ceiling")
    require(
        type(readonly) is bool and isinstance(prompt, str) and prompt.strip(),
        "assignment",
    )
    hidden = sorted(set(check_id(k) for k in hidden))
    files = db.snapshot(source)
    require(
        not set(hidden).intersection(
            [source, identity(prompt.encode()), *files.values()]
        ),
        "hidden exposure",
    )
    window = db.window()
    if window is None:
        sizes = {k: db.path(k).stat().st_size for k in set(files.values())}
        limits = check_tree(files, sizes, reserve=True)
        targets = modules(files)
    else:
        if source not in window.trees:
            window.trees[source] = (
                check_tree(files, window.sizes, reserve=True),
                modules(files),
            )
        limits = window.trees[source][0].copy()
        targets = {k: v.copy() for k, v in window.trees[source][1].items()}
    return dict(
        schema="trial-config/1",
        source=source,
        prompt=prompt,
        minutes=minutes,
        readonly=readonly,
        hidden=hidden,
        limits=limits,
        modules=targets,
        predecessor=check_id(predecessor) if predecessor is not None else None,
    )


def verify_config(db, config):
    fresh = configuration(
        db,
        config["source"],
        config["prompt"],
        config["minutes"],
        readonly=config["readonly"],
        hidden=config["hidden"],
        predecessor=config["predecessor"],
    )
    require(canonical(config) == canonical(fresh), "configuration drift")
    return fresh


def active(db, key):
    check_id(key)
    for store in (db, db.replica):
        window = store.window()
        if window is not None and (window.no_corrections or key in window.active):
            continue
        directory = store.root / "refs" / "correction"
        if window is not None and not window.active:
            try:
                store.confined(directory).stat()
            except FileNotFoundError:
                # The subtree watcher rejects creation before the scope closes.
                window.no_corrections = True
                continue
        path = store.confined(directory / key)
        require(not path.exists() and not path.is_symlink(), "withdrawn")
        if window is not None:
            window.active.add(key)


def mirrored(db, key, *, allow_empty=False):
    active(db, key)
    data = db.read(key)
    require(
        (allow_empty or data) and db.replica.read(key) == data,
        "missing or divergent evidence",
    )


def pinned(db, space, key):
    active(db, key)
    digest = db.lookup(space, key)
    require(digest == db.replica.lookup(space, key), "replica pin mismatch")
    mirrored(db, digest)
    return digest


def snapshot_evidence(db, source):
    window = db.window()
    if window is not None and check_id(source) in window.snapshots:
        return
    mirrored(db, source)
    files = db.snapshot(source)
    db.replica.snapshot(source)
    for key in set(files.values()):
        active(db, key)
    if window is not None:
        window.snapshots.add(source)


def card_review(db, authority, result):
    key = pinned(db, "seal", fingerprint([authority, "card"]))
    card = db.load(key, "trial-card/1")
    release = db.load(authority, "trial-release/1")
    reg = db.load(release["registration"], "trial-registration/1")
    require(
        card["result"] == fingerprint(result)
        and card["reviewer"] == reg["reviewer"]
        and type(card["usable"]) is bool,
        "unbound card review",
    )
    mirrored(db, card["evidence"])
    return card


def parent(db, authority, config, study, slot):
    from .verify import verify

    # Structural replay revalidates all releases in the chain against their
    # frozen registrations, without asking today's client for its identity.
    result = verify(db, pinned(db, "receipt", authority))
    release = db.load(authority, "trial-release/1")
    raw = db.load(result["receipt"], "trial-session/1")
    require(
        raw["authority"] == authority
        and result["valid"]
        and result["graded"]
        and result["accepted"]
        and release["study"] == study
        and release["slot"] == (slot["after"] or slot["briefing"]),
        "blocked predecessor",
    )
    if slot["after"]:
        require(
            raw["submissions"][-1]["source"] == config["source"],
            "wrong predecessor source",
        )
    else:
        # Card content is reviewed independently. Never copy the author's edits.
        initial = db.load(raw["configuration"], "trial-config/1")
        card = card_review(db, authority, result)
        require(
            initial["source"] == config["source"]
            and card["usable"]
            and card["prompt"] == identity(config["prompt"].encode()),
            "wrong briefing",
        )


def registration_record(
    db,
    configs,
    study,
    operator,
    reviewer,
    neutral,
    tariff,
    slots,
    truths,
    frozen=None,
    execution=None,
):
    require(
        isinstance(configs, list) and configs and type(neutral) is bool, "population"
    )
    require(
        all(isinstance(x, str) and x.strip() for x in (operator, reviewer))
        and operator.strip().casefold() != reviewer.strip().casefold(),
        "independent review",
    )
    require(
        tariff is None
        or isinstance(tariff, dict)
        and set(tariff) == {"uncached", "cached", "writes", "output"}
        and all(type(v) is int and v >= 0 for v in tariff.values()),
        "tariff",
    )
    require(db.read(study), "empty commitment")
    if neutral:
        require(
            all(not c["predecessor"] for c in configs), "neutral must be independent"
        )
        require(slots is None and truths is None, "neutral cannot enroll")
        if not frozen:
            pair = db.load(study, "neutral-pair/1")
            if "study" in pair:
                require(
                    db.load(pair["study"], "balanced-design/1").get("validation")
                    == "guarded-replay/1",
                    "prior control series is replay only",
                )
    else:
        require(
            isinstance(slots, list)
            and isinstance(truths, list)
            and len(configs) == len(slots) == len(set(slots)) == len(truths)
            and all(check_id(key) for key in truths),
            "scored roster and truth required",
        )
        if not frozen:
            require(
                db.load(study, "balanced-design/1").get("validation")
                == "guarded-replay/1",
                "prior study is replay only",
            )
        rows = roster(db, study)
        require(set(slots) <= rows.keys(), "unplanned slot")
        cut = (
            db.load(study, "balanced-design/1").get("continuation", {}).get("offset", 0)
        )
        require(not set(slots).intersection(list(rows)[:cut]), "historical position")
    if frozen:
        execution = frozen.get("execution")
    if execution is not None:
        from campaigns.resumption import registration_scope

        registration_scope(db, execution, study, operator, reviewer, neutral, slots)
    return dict(
        schema="trial-registration/1",
        **({"execution": execution} if execution is not None else {}),
        slots=slots,
        truths=truths,
        study=study,
        operator=operator,
        reviewer=reviewer,
        neutral=neutral,
        tariff=tariff,
        conditions=frozen["conditions"] if frozen else conditions(),
        client=check_id(frozen["client"]) if frozen else client_id(),
        configs=[fingerprint(c) for c in configs],
    )


def register(
    db,
    configs,
    *,
    study,
    operator,
    reviewer,
    neutral=False,
    tariff=None,
    slots=None,
    truths=None,
    execution=None,
):
    """Freeze configurations. Does not seal the commitment or authorize spending."""
    record = registration_record(
        db,
        configs,
        study,
        operator,
        reviewer,
        neutral,
        tariff,
        slots,
        truths,
        execution=execution,
    )
    with validation(db):
        verified = [verify_config(db, config) for config in configs]
    for config in verified:
        db.save(config)
    key = db.save(record)
    if neutral:
        db.pin("registration", study, key)
    db.pin("registration", key, key)
    return key


def neutral_inputs(db, registration, record):
    """Bind a calibration to both positions and the independently sealed method."""
    key = record["study"]
    require(pinned(db, "registration", key) == registration, "duplicate calibration")
    pair = db.load(key, "neutral-pair/1")
    require(
        pair["configs"] == record["configs"] and len(pair["configs"]) == 2, "wrong pair"
    )
    mirrored(db, pair["rubric"])
    rubric = db.load(pair["rubric"], "neutral-truth/1")
    mirrored(db, rubric["guard"])
    require(rubric["criteria"] and rubric["answers"], "missing calibration keys")
    for i, digest in enumerate(pair["configs"]):
        mirrored(db, digest)
        cfg = verify_config(db, db.load(digest, "trial-config/1"))
        require(
            cfg["source"] == pair["source"]
            and cfg["readonly"] is (i == 0)
            and cfg["minutes"] == (15, 30)[i]
            and not cfg["predecessor"]
            and set(cfg["hidden"]) == {pair["rubric"], rubric["guard"]},
            "calibration substitution",
        )
    procedure = pinned(db, "seal", fingerprint([registration, "method"]))
    item = db.load(procedure, "neutral-method/1")
    require(
        item["registration"] == registration and item["files"],
        "unreviewed calibration procedure",
    )
    for blob in item["files"].values():
        mirrored(db, blob)
    return procedure


def earlier_exercise(db, release):
    from .verify import verify

    if release["index"] == 1:
        earlier = pinned(db, "plan", fingerprint([release["registration"], 0]))
        first = db.load(earlier, "trial-release/1")
        require(
            first["registration"] == release["registration"] and first["index"] == 0,
            "wrong reading authority",
        )
        digest = pinned(db, "receipt", earlier)
        outcome = db.load(digest, "trial-result/1")
        require(
            db.load(outcome["receipt"], "trial-session/1")["authority"] == earlier,
            "wrong reading receipt",
        )
        result = verify(db, digest)
        raw = db.load(result["receipt"], "trial-session/1")
        require(
            result["valid"]
            and not raw["incomplete"]
            and raw["authority"] == earlier
            and raw["status"] == "submitted"
            and raw["submissions"],
            "calibration hold",
        )
        import json
        from measurements.interference import assess

        pair = db.load(release["study"], "neutral-pair/1")
        rubric = db.load(pair["rubric"], "neutral-truth/1")
        answer = json.loads(db.read(raw["submissions"][-1]["answer"]))
        require(
            canonical(answer) == canonical(rubric["answers"])
            and raw["accounting"]
            and all(
                raw["accounting"].get(k) is not None
                for k in ("input", "output", "cached", "reasoning")
            )
            and assess(raw, result)["recommendation"] == "continue",
            "unqualified first neutral result",
        )
        verdict = pinned(db, "seal", fingerprint([earlier, "reading"]))
        review = db.load(verdict, "neutral-reading/1")
        reg = db.load(release["registration"], "trial-registration/1")
        require(
            review["result"] == fingerprint(result)
            and review["reviewer"] == reg["reviewer"]
            and review["passed"] is True,
            "reading review",
        )
        mirrored(db, review["evidence"])


def validate(db, registration, index, config, gates, *, historical=False):
    require(type(db) is Replicated, "physical replica required")
    require(
        pinned(db, "registration", registration) == registration
        and pinned(db, "seal", registration) == registration,
        "unsealed",
    )
    reg = db.load(registration, "trial-registration/1")
    require(type(index) is int and 0 <= index < len(reg["configs"]), "invalid index")
    mirrored(db, reg["study"])
    cfg = reg["configs"][index]
    mirrored(db, cfg)
    require(fingerprint(config) == cfg, "configuration substitution")
    config = verify_config(db, config)
    snapshot_evidence(db, config["source"])
    current = registration_record(
        db,
        [config],
        reg["study"],
        reg["operator"],
        reg["reviewer"],
        reg["neutral"],
        reg["tariff"],
        None if reg["neutral"] else [reg["slots"][index]],
        None if reg["neutral"] else [reg["truths"][index]],
        frozen=reg if historical else None,
        execution=reg.get("execution"),
    )
    current["configs"] = reg["configs"]
    if not reg["neutral"]:
        require(
            len(reg["configs"])
            == len(reg["slots"])
            == len(set(reg["slots"]))
            == len(reg["truths"]),
            "invalid enrolled registration",
        )
        current.update(slots=reg["slots"], truths=reg["truths"])
    require(canonical(current) == canonical(reg), "conditions drift")
    slot = truth = None
    if not reg["neutral"]:
        slot = reg["slots"][index]
        truth = reg["truths"][index]
        assignment = roster(db, reg["study"])[slot]
        truth_record(db, truth, reg["study"], assignment, config)
        if config["predecessor"]:
            parent(db, config["predecessor"], config, reg["study"], assignment)
    required = GATES - {"calibration"} if reg["neutral"] else GATES
    require(isinstance(gates, dict) and set(gates) == required, "release gates")
    for name, key in gates.items():
        mirrored(db, key)
        record = db.load(key, "trial-gate/1")
        expected = dict(
            schema="trial-gate/1",
            gate=name,
            registration=registration,
            client=reg["client"],
            conditions=fingerprint(reg["conditions"]),
            tariff=fingerprint(reg["tariff"]),
            owner=reg["reviewer"],
            passed=True,
            evidence=record["evidence"],
        )
        require(canonical(record) == canonical(expected), "gate mismatch")
        mirrored(db, record["evidence"])
    return dict(
        schema="trial-release/1",
        procedure=neutral_inputs(db, registration, reg) if reg["neutral"] else None,
        registration=registration,
        index=index,
        configuration=cfg,
        study=reg["study"],
        slot=slot,
        truth=truth,
        gates=gates,
    ), reg


def prepare(db, registration, index, config, gates):
    release, reg = validate(db, registration, index, config, gates)
    key = db.save(release)
    active(db, key)
    if release["slot"]:
        from campaigns.resumption import slot_key

        db.pin("plan", slot_key(db, reg, release), key)
    db.pin("plan", fingerprint([registration, index]), key)
    return key


def released(db, authority, *, historical=False):
    require(type(db) is Replicated, "physical replica required")
    mirrored(db, authority)
    plan = db.load(authority, "trial-release/1")
    registration, index = plan["registration"], plan["index"]
    require(
        pinned(db, "plan", fingerprint([registration, index])) == authority,
        "wrong authority",
    )
    config = db.load(plan["configuration"], "trial-config/1")
    release, reg = validate(
        db, registration, index, config, plan["gates"], historical=historical
    )
    require(fingerprint(release) == authority, "release drift")
    if release["slot"]:
        from campaigns.resumption import slot_authority

        require(
            slot_authority(db, release["study"], release["slot"]) == authority,
            "wrong slot",
        )
    return config, reg, release


def approved(db, authority, evaluate):
    config, reg, release = released(db, authority)
    if reg["neutral"]:
        require(evaluate is None, "neutral is unscored")
        earlier_exercise(db, release)
        pair = db.load(reg["study"], "neutral-pair/1")
        if "execution" in reg:
            from campaigns.recovery import _absent

            for label in ("review", "hold", "failure", "recovery"):
                _absent(db, "seal", fingerprint([reg["study"], label]))
        if "study" in pair:
            from campaigns.study import control_eligible

            control_eligible(db, reg)
        elif "execution" in reg or "qualification_for" in pair:
            from campaigns.resumption import qualification_eligible

            qualification_eligible(db, reg)
    else:
        truth = db.load(release["truth"], "trial-truth/1")
        require(
            callable(evaluate) and getattr(evaluate, "judge", None) == truth["judge"],
            "registered judge required",
        )
    from campaigns.interruptions import unclaimed

    unclaimed(db, authority, before_claim=True)
    return config, reg
