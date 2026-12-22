"""Use the existing campaign tools against complete source projections."""

import json
from pathlib import Path
import sys
from concurrent.futures import ThreadPoolExecutor
from campaigns.archive import Archive
from edition2.controller import preflight, size, Editor
from edition3.campaign import CAPACITY, RESERVE
from edition3.review import roles
from edition32a.controls import rejected
from .build import ARMS, check, inventory


def census(files):
    labels = {}
    for module in ("orders", "network"):
        names = {
            k.split("/", 1)[1]: v
            for k, v in files.items()
            if k.startswith(module + "/")
        }
        for name, (role, origin) in roles(names).items():
            if name.startswith("wire/"):
                role = "tooling"
            labels[module + "/" + name] = (role, origin, names[name])
    check(len(labels) == len(files), "unclassified paths")
    return labels


def exercise(build, folder, arm):
    source = build / arm / "source"
    check(
        inventory(source)
        == json.loads((source.parent / "build.json").read_bytes())["files"],
        "source drift",
    )
    db = Archive(folder / arm)
    base = db.capture(source)
    files = db.snapshot(base)
    labels = census(files)
    canary = db.save(dict(test="private negative witness"))

    def trial(limits, hidden):
        return preflight(db, base, labels, limits, RESERVE, [hidden])

    pin = trial(CAPACITY, canary)
    rejected(lambda: trial(CAPACITY, files["network/main.go"]), "exposure")
    actual = size(db, files)
    tight = {**CAPACITY, **{k: v + RESERVE[k] for k, v in actual.items()}}
    trial(tight, canary)
    for k in actual:
        rejected(
            lambda: trial(dict(tight, **{k: tight[k] - 1}), canary),
            "instrument capacity",
        )
    edit = Editor(db, base, {}, CAPACITY)
    for p in files:
        check(edit.text(p).encode() == (source / p).read_bytes(), p)
    for module in ("orders", "network"):
        probe = module + "/marker.go"
        moved = module + "/moved.go"
        check(probe not in files and moved not in files, "collision")
        edit.edit("write", probe, {"text": "package main\n"})
        edit.edit("move", probe, {"destination": moved})
        edit.edit("replace", moved, dict(old="main", text="demo"))
        check(edit.text(moved) == "package demo\n", "editor")
        edit.edit("delete", moved, {})
        check(edit.files == files, "restore")
    result = dict(
        pin=pin,
        source=base,
        manifest=labels,
        actual=actual,
        limit=CAPACITY,
        reserve=RESERVE,
        negative=["exposure", *actual],
    )
    (folder / (arm + ".json")).write_text(json.dumps(result))
    print(arm, actual, flush=True)


def run(build, folder):
    folder.mkdir(parents=True)
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda a: exercise(build, folder, a), ARMS))


if __name__ == "__main__":
    run(*(Path(x).absolute() for x in sys.argv[1:3]))
