"""Offline controller qualification using a scripted subject on the actual frozen projection."""

import json
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import Archive, canonical, fingerprint
from edition2.checkpoints import require
from edition2.controller import Script, session
from edition2.integrity import receipt
from edition3.campaign import materialize
from edition3.exports import ARMS, SCALES


def exercise(db, path, scale, arm, native):
    base = db.capture(path / "source")
    digest = json.loads((path / "result.json").read_bytes())["source"]
    files = db.snapshot(base)
    require(fingerprint(files) == digest, "wrong baseline")
    secret = db.save(dict(confirm="authority-only", value=42))
    spec = dict(
        task="development",
        source=base,
        prompt="Rehearse navigation, edits and a clean restore.",
        truth=secret,
    )
    editor, task, messages = materialize(db, spec)
    inventory = "\n".join(sorted(files))
    actions = [dict(action="list", offset=i) for i in range(0, len(inventory), 16000)]
    pages = len(actions)
    body = "package main\n\n// Temporary diagnostic receipt.\n"
    scratch = "internal/temporary/draft.go"
    dest = "receipt.go"
    commands = [
        dict(action="read", path="README.md"),
        dict(action="search", text='case "place"'),
        dict(action="write", path=scratch, text=body),
        dict(action="move", path=scratch, destination=dest),
        dict(action="replace", path=dest, old="Temporary", text="Reviewed"),
        dict(action="diff"),
        dict(action="delete", path=dest),
    ]
    if scale == "enterprise":
        last = sorted(p for p in files if p.endswith(".json"))[-1]
        commands.append(dict(action="read", path=last))
    if native:
        commands.extend([dict(action="build"), dict(action="test")])

    def grade(db, c):
        accepted = c["source"] == base and db.read(c["answer"]) == b"done"
        return dict(
            candidate=fingerprint(c),
            accepted=accepted,
            evidence={
                k: accepted
                for k in (
                    "functional",
                    "scope",
                    "compatibility",
                    "assurance",
                    "sensitivity",
                )
            },
            receipts=[secret],
        )

    script = Script(
        [json.dumps(x) for x in actions + commands]
        + ["not-json", '{"action":"finish","answer":"done"}']
    )
    result = session(editor, task, messages, script, grade)
    record = db.load(result["receipt"], "session/2")
    require(
        result["valid"] and result["accepted"] and receipt(db, record, result, task),
        "script",
    )
    replies = [
        record["transcript"][r["response_index"]]["content"] for r in record["tools"]
    ]
    require(
        len(replies) == pages + len(commands)
        and all(not r.startswith("input error") for r in replies),
        "action failure",
    )
    require(
        all(
            replies[i].startswith(inventory[i * 16000 : (i + 1) * 16000])
            for i in range(pages)
        ),
        "pagination",
    )
    require(
        'case "place"' in replies[pages + 1]
        and "Reviewed diagnostic" in replies[pages + 5],
        "navigation",
    )
    require(
        all(v not in str(record["transcript"]) for v in ("authority-only", secret)),
        "leak",
    )
    if scale == "enterprise":
        require(
            len(files) > 1024
            and db.read(files[last]).decode()[:120] in replies[pages + 7],
            "enterprise access",
        )
    if native:
        require(
            len(record["processes"]) == 2
            and all(
                not p["exit"] and not p["reason"] and p["source"] == base
                for p in record["processes"]
            ),
            "native command " + str(record["processes"])[-700:],
        )
        require("ok" in record["processes"][1]["stdout"], "missing tests")
        require(
            all(p["cpu_ns"] and p["peak_bytes"] for p in record["processes"]),
            "metering",
        )
    return dict(
        schema="rehearsal/3",
        source=base,
        files=len(files),
        pages=pages,
        record=result["receipt"],
        result=db.save(result),
        native=record["processes"],
    )


def run(out, db, workers=2):
    def one(pair):
        scale, arm = pair
        path = out / scale / arm
        rec = exercise(db, path, scale, arm, True)
        (path / "rehearsal.json").write_bytes(canonical(rec))
        print(
            scale,
            arm,
            rec["files"],
            rec["pages"],
            [x["wall_ms"] for x in rec["native"]],
            flush=True,
        )

    with ThreadPoolExecutor(workers) as pool:
        list(pool.map(one, [(s, a) for s in reversed(SCALES) for a in ARMS]))


if __name__ == "__main__":
    run(Path(sys.argv[1]).resolve(), Archive(sys.argv[2]))
