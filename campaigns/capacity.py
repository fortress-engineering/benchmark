"""Offline, provider-free qualification of complete treatment exports."""

from pathlib import Path
import json
import sys
from tempfile import TemporaryDirectory

from campaigns.archive import Archive, canonical, fingerprint
from commerce.build import check, inventory
from retail.exports import ARMS, export
from trials import configuration, rehearse, verify
from trials.workspace import InputError, commands


def sequence(path):
    leaf = path + "qualification.go"
    return [
        dict(action="list"),
        dict(action="search", text="package main"),
        dict(action="read", path=path + "main.go"),
        dict(action="write", path=leaf, text="package main\n"),
        dict(action="move", path=leaf, destination=leaf + ".txt"),
        dict(action="diff"),
        dict(action="delete", path=leaf + ".txt"),
        *[dict(action=a) for a in ("test", "build", "vet", "format")],
        dict(action="finish", answer="prepared"),
    ]


def judge(db, candidate):
    evidence = dict(answer=db.read(candidate["answer"]) == b"prepared")
    return dict(
        candidate=fingerprint(candidate),
        accepted=evidence["answer"],
        evidence=db.save(evidence),
    )


def exercise(db, root, destination):
    src = db.capture(root)
    files = db.snapshot(src)
    cfg = configuration(
        db, src, "Check the source export.", 30, hidden=[db.put(b"hidden witness")]
    )
    try:
        configuration(
            db, src, "Check the source export.", 30, hidden=[next(iter(files.values()))]
        )
    except InputError as err:
        check(str(err) == "hidden exposure", str(err))
    else:
        raise ValueError("leak undetected")
    path = "network/" if "network/main.go" in files else ""
    actions = sequence(path)
    result = rehearse(db, cfg, [json.dumps(x) for x in actions], judge)
    receipt = fingerprint(result)
    check(verify(db, receipt) == result, "replay")
    raw = db.load(result["receipt"], "trial-session/1")
    report = dict(
        source=src,
        manifest=files,
        configuration=db.save(cfg),
        limits=cfg["limits"],
        result=receipt,
    )
    with destination.open("xb") as stream:
        stream.write(canonical(report))

    check(
        result["accepted"] and raw["synthetic"] and raw["source"] == src,
        (receipt, raw["invalid"]),
    )
    check(all(not t.get("error") for t in raw["tools"]), "navigation")
    expected = [
        c for op in ("test", "build", "vet", "format") for c in commands(files, op)
    ]
    check([p["command"] for p in raw["processes"]] == expected, "mapping")
    for p in raw["processes"]:
        check(
            p["source"] == src
            and p["exit"] == 0
            and p["reason"] is None
            and p["cpu_ns"] > 0
            and p["peak_bytes"] > 0,
            (p["command"][:5], p["reason"], p["stderr"][:300], p["stdout"][-400:]),
        )
    print(destination, receipt, flush=True)


def run(scale, base, out, arms, db=None):
    out.mkdir(parents=True, exist_ok=True)
    db = db or Archive(out / "store")
    for arm in arms or ARMS:
        check(arm in ARMS, arm)
        with TemporaryDirectory() as folder:
            if scale in ("small", "moderate"):
                root = export(base, scale, arm, Path(folder) / "source")
            else:
                check(scale in ("large", "enterprise"), scale)
                root = base / arm / "source"
                check(
                    inventory(root)
                    == json.loads((root.parent / "build.json").read_bytes())["files"],
                    "source drift",
                )
            exercise(db, root, out / (arm + ".json"))


if __name__ == "__main__":
    run(
        sys.argv[1],
        Path(sys.argv[2]).absolute(),
        Path(sys.argv[3]).absolute(),
        sys.argv[4:],
    )
