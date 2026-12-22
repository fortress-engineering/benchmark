"""Read-only reconciliation of frozen orders-1. Emit only to a separate restricted store."""

import json
from collections import Counter, defaultdict

from campaigns.archive import Archive, identity, canonical, fingerprint
from campaigns.history import correction, verify_seal
from recovery.extension import joined
from publication.research import product
from publication.analysis import adjudicate
from evaluation.accounting import aggregate, stats
from execution.workspace import ACTIONS
from edition2.agreement import convergence, ratio
from edition2.checkpoints import require, CAP, anchor

FIELDS = ("input", "cached", "writes", "output", "reasoning")


def get(db, key):
    return json.loads(db.read(key))


def action(text):
    try:
        item, at = json.JSONDecoder().raw_decode(text.strip())
    except (ValueError, RecursionError):
        return "unparseable"
    if text.strip()[at:].strip():
        return "extra_text"
    if (
        not isinstance(item, dict)
        or not isinstance(item.get("action"), str)
        or item["action"] not in ACTIONS | {"finish", "submit"}
    ):
        return "unsupported"
    return item["action"]


def exposure(db, transcript, tools):
    """Only complete lines from untruncated read/search responses. No interpretation of intent."""
    replies = transcript["messages"][2:]
    seen = Counter()
    full_bytes = omitted = cursor = 0
    for i in range(0, len(replies) - 1, 2):
        content, reply = replies[i]["content"], replies[i + 1]["content"]
        if reply.startswith("Candidate saved. No hidden feedback."):
            continue
        if cursor >= len(tools):
            break
        tool = tools[cursor]
        cursor += 1
        if tool["action"] not in ("read", "search") or reply.startswith("input error:"):
            continue
        if "[continued at offset " in reply or json.loads(content).get("offset", 0):
            omitted += 1
            continue
        for n, line in enumerate(reply.splitlines(), 1):
            if tool["action"] == "search":
                if reply == "[empty]":
                    continue
                path, idx, line = line.split(":", 2)
                n = int(idx)
            else:
                path = tool["paths_read"][0]
            seen[path, n, line] += 1
            full_bytes += len(line.encode())
    return dict(
        lines=len(seen),
        repeated=seen.total() - len(seen),
        delivered_line_bytes=full_bytes,
        unique_line_bytes=sum(len(k[2].encode()) for k in seen),
        excluded_pages=omitted,
        fixed_bytes=sum(len(m["content"].encode()) for m in transcript["messages"][:2]),
    )


def audit_run(db, row, ids, historic):
    run = get(db, get(db, row["evidence"])["observation"])
    sub = get(db, run["subscription"])
    trans = get(db, run["transcript"])
    for key, value in [("thread", sub["thread"]), ("run", run["id"])]:
        require(value and value not in ids[key], "shared " + key)
        ids[key].add(value)
    turns = [m["content"] for m in trans["messages"] if m["role"] == "assistant"]
    intervals = []
    end = 0
    for stage, start, stop in run["spans"]:
        require(
            end <= start <= stop <= run["elapsed_ms"], "overlap or invalid interval"
        )
        if stage == "model":
            intervals.append(stop - start)
        end = stop
    require(len(turns) <= len(intervals) <= len(turns) + 1, "response count")
    ledger = Counter()
    malformed = Counter()
    bad_ms = 0
    provider = get(db, run["provider_log"])
    for i, (log, charge, text) in enumerate(
        zip(provider, run["requests"], turns, strict=True)
    ):
        require(
            log["id"] == charge["request"] and log["id"] not in ids["turn"],
            "turn lineage",
        )
        ids["turn"].add(log["id"])
        for key, field in zip(
            FIELDS,
            (
                "inputTokens",
                "cachedInputTokens",
                "cacheWriteInputTokens",
                "outputTokens",
                "reasoningOutputTokens",
            ),
        ):
            ledger[key] += charge[key]
            require(ledger[key] == log["total"][field], "usage disagrees")
        require(
            ledger["input"] >= ledger["cached"] + ledger["writes"]
            and ledger["output"] >= ledger["reasoning"],
            "usage subsets",
        )
        kind = action(text)
        if kind in ("unsupported", "unparseable", "extra_text"):
            malformed[kind] += 1
            bad_ms += intervals[i]
    outstanding = sum(intervals[len(turns) :])
    if historic:
        require(
            bad_ms == historic["invalid_ms"]
            and malformed.total() == historic["malformed"]
            and outstanding == sum(historic["unreturned_intervals_ms"]),
            "timing disagreement",
        )
    last = 0
    correct = []
    judgments = 0
    deltas = []
    before = db.snapshot(run["inputs"]["baseline"])
    for attempt, item in zip(run["attempts"], trans["submissions"], strict=True):
        stamp = item["elapsed_ms"]
        require(
            attempt["elapsed_ms"] == stamp
            and last <= stamp <= run["elapsed_ms"]
            and stamp < CAP[row["task"]]
            and item["source"] == attempt["source"]
            and identity(item["answer"].encode()) == attempt["output"],
            "submission link",
        )
        last = stamp
        verdict = get(db, attempt["verdict"])
        facts = verdict["observations"]
        require(
            verdict["run"] == run["id"]
            and verdict["source"] == item["source"]
            and verdict["output"] == attempt["output"]
            and all(f["pass"] for f in facts.values()) == attempt["accepted"],
            "verdict",
        )
        judgments += len(facts)
        if attempt["accepted"]:
            correct.append(stamp)
        after = db.snapshot(attempt["source"])
        touched = [
            k for k in before.keys() | after.keys() if before.get(k) != after.get(k)
        ]
        deltas.append(
            dict(
                source=item["source"],
                ms=stamp,
                accepted=attempt["accepted"],
                paths=sorted(touched),
                bytes_delta=sum(
                    len(db.read(after[k])) if k in after else 0 for k in touched
                )
                - sum(len(db.read(before[k])) if k in before else 0 for k in touched),
                unrelated=None,
                evidence=attempt["verdict"],
            )
        )
    ledger["uncached"] = ledger["input"] - ledger["cached"] - ledger["writes"]
    return dict(
        **row,
        series_plan=run["inputs"]["plan"],
        started=run["started"],
        ended=run["ended"],
        baseline=run["inputs"]["baseline"],
        observed=dict(ledger) if turns else None,
        partial=run["incomplete_usage"],
        malformed=dict(malformed),
        malformed_ms=bad_ms,
        outstanding_ms=outstanding,
        intervals=intervals,
        turns=len(turns),
        first_correct_ms=min(correct, default=None),
        candidates=deltas,
        lost=bool(correct and not row["accepted"]),
        judgments=judgments,
        navigation=exposure(db, trans, run["tools"]),
        stop_stage=run["spans"][-1][0] if run["spans"] else None,
        local_passes=historic["passes"] if historic else None,
    )


def cell_summary(rows):
    valid = [r for r in rows if r["valid"]]
    passed = [r for r in valid if r["accepted"]]
    n = len(valid)
    elapsed = sum(r["elapsed_ms"] for r in valid)
    known = Counter()
    for r in valid:
        if r["observed"]:
            known.update(r["observed"])
    partial = sum(r["partial"] for r in valid)
    cap = CAP[valid[0]["task"]]
    return dict(
        profile=valid[0]["profile"],
        task=valid[0]["task"],
        valid=n,
        outcomes=dict(Counter(r["outcome"] for r in rows)),
        first=sum(r["first_accepted"] for r in valid),
        accepted=len(passed),
        submitted=sum(bool(r["submissions"]) for r in valid),
        first_correct_by_ms={
            str(t): sum(
                r["first_correct_ms"] is not None and r["first_correct_ms"] <= t
                for r in valid
            )
            for t in (cap // 4, cap // 2, cap)
        },
        lost=sum(r["lost"] for r in valid),
        elapsed_ms=elapsed,
        seconds_per_success=ratio(elapsed / 1000, len(passed)),
        accepted_ms=stats([r["elapsed_ms"] for r in passed]),
        valid_ms=stats([r["elapsed_ms"] for r in valid]),
        overhead_invalid_ms=sum(r["elapsed_ms"] for r in rows if not r["valid"]),
        evaluation_ms=sum(r["review_ms"] for r in rows),
        partial=partial,
        observed=dict(known),
        tokens_per_success={
            k: None if partial else ratio(v, len(passed)) for k, v in known.items()
        },
        turns=sum(r["turns"] for r in valid),
        malformed=sum(sum(r["malformed"].values()) for r in valid),
        navigation={
            k: sum(r["navigation"][k] for r in valid) for k in valid[0]["navigation"]
        },
        malformed_ms=sum(r["malformed_ms"] for r in valid),
        outstanding_ms=sum(r["outstanding_ms"] for r in valid),
    )


def review_cells(rows, review):
    outputs = {}
    for cell in sorted({r["cell"] for r in rows if r["task"] != "comprehension"}):
        group = [r for r in rows if r["cell"] == cell and r["valid"]]
        outputs[cell] = {}
        for point, idx in [("first", 0), ("final", -1)]:
            result = {}
            for key, vocabulary in review["catalog"].items():
                items = []
                for r in group:
                    sheet = None
                    if r["candidates"]:
                        sheet = review["sheets"][
                            r["id"] + "/" + r["candidates"][idx]["source"]
                        ]
                    choice = sheet["decisions"][key] if sheet else None
                    items.append(
                        dict(
                            id=r["id"],
                            cell=cell,
                            label=choice["value"] if choice else None,
                            accepted=r["first_accepted" if idx == 0 else "accepted"],
                            adherent=sheet["adherent"] if sheet else None,
                        )
                    )
                result[key] = convergence(items, vocabulary, "unresolved")
            outputs[cell][point] = result
    return outputs


def reconcile(db, root, checkpoint, derived):
    record = db.load(root, "research-record/1")
    for key in record["files"].values():
        db.read(key)

    def ptr(label):
        return db.read(record["files"][label + ".id"]).decode()

    refs = sorted(p.read_text() for p in (db.root / "refs/seal").iterdir())
    studies = {}
    ids = defaultdict(set)
    for label in ("original", "development", "modification", "calibration"):
        web = None
        timings = {}
        architecture = {}
        if label == "calibration":
            seals = list(set(refs) - ids["seal"])
            require(len(seals) == 1, "missing or extra series")
        else:
            web = get(db, ptr(label + "-web"))
            seals = web["seals"]
            require(
                len(seals) == (2 if label == "original" else 1), "unexpected recovery"
            )
            private = get(db, ptr(label + "-analysis"))
            require(fingerprint(web) == private["website"], "incorrect derived product")
            timings = {r["run"]: r for r in get(db, ptr(label + "-latency"))["runs"]}
        definitions = {}
        for seal in seals:
            require(
                seal in refs and seal not in ids["seal"] and not correction(db, seal),
                "seal status",
            )
            ids["seal"].add(seal)
            rec, d, rows = verify_seal(db, seal)
            require(
                d["kind"] == ("competitor" if web else "calibration"),
                "registration kind",
            )
            reg = db.lookup("registration", rec["plan"])
            require(get(db, reg)["plan"] == rec["plan"], "registration mismatch")
            definitions[rec["plan"]] = dict(
                registration=reg,
                definition=fingerprint(d),
                tasks={k: fingerprint(v) for k, v in d["tasks"].items()},
            )
        if len(seals) > 1:
            rows = joined(db, seals[0], seals[1:])
        if web:
            require(
                rows == web["rows"]
                and [fingerprint(product(db, k)) for k in seals] == web["studies"],
                "joined reporting mismatch",
            )
            require(set(timings) == {r["id"] for r in rows}, "missing timings")
            raw = get(db, private["analysis"])
            raw["runs"] = {r["id"]: raw["runs"][r["id"]] for r in rows}
            require(
                canonical(adjudicate(raw, private["review"]))
                == canonical(web["convergence"]),
                "cannot reproduce convergence",
            )
            for cell in web["cells"]:
                require(
                    aggregate([r for r in rows if r["cell"] == cell["cell"]]) == cell,
                    "aggregation",
                )
        runs = [audit_run(db, r, ids, timings.get(r["id"])) for r in rows]
        cells = {
            cell: cell_summary([r for r in runs if r["cell"] == cell])
            for cell in sorted({r["cell"] for r in rows})
        }
        if web:
            require(
                len(cells) == (16 if label == "original" else 4)
                and all(c["valid"] == 5 for c in cells.values()),
                "cell size",
            )
            architecture = review_cells(runs, private["review"])
        else:
            require(len(runs) == 6 and all(r["accepted"] for r in runs), "calibration")
        studies[label] = dict(
            seals=seals,
            definitions=definitions,
            rows=runs,
            cells=cells,
            architecture=architecture,
            independent_double_review=False,
        )
        print(label, len(rows), len(ids["turn"]), flush=True)
    runs = [r for s in studies.values() for r in s["rows"]]
    for name in ("start", "receipt"):
        require(
            ids["run"] == {p.name for p in (db.root / "refs" / name).iterdir()},
            "extra or missing pins",
        )
    require(
        len(ids["run"]) == 131 and sum(not r["valid"] for r in runs) == 5, "population"
    )
    timeouts = {r["id"]: r for r in runs if r["outcome"] == "timeout"}
    secondary = derived.load(checkpoint, "checkpoint/2.1")
    require(len(secondary["rows"]) == len(timeouts) == 19, "checkpoint count")
    for item in secondary["rows"]:
        row = timeouts.pop(item["run"])
        run = get(db, get(db, row["evidence"])["observation"])
        require(
            anchor(db, run, CAP[row["task"]]) == (item["source"], item["checkpoint_ms"])
            and row["evidence"] == item["receipt"],
            "unbound checkpoint",
        )
        for fact in (item["checks"] or {}).values():
            detail = get(derived, fact["evidence"])
            if "execution" in detail:
                derived.read(detail["execution"])
        row["secondary"] = item
    return dict(
        schema="retrospective/2.1",
        register=root,
        checkpoint=checkpoint,
        eligibility="exploratory only, no cross-edition reuse",
        series=studies,
        counts={k: len(v) for k, v in ids.items()},
        controls=get(db, ptr("control-study")),
        population=fingerprint([r["evidence"] for r in runs]),
    )


if __name__ == "__main__":
    import sys

    _, primary, register, out, checkpoint = sys.argv
    derived = Archive(out)
    print(derived.save(reconcile(Archive(primary), register, checkpoint, derived)))
