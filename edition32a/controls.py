"""Exercise legacy editor limits, directional exposure and behavioral counterfactuals."""

import json
import sys
from pathlib import Path

from campaigns.archive import Archive
from edition2.controller import preflight, size, Editor
from edition3.campaign import CAPACITY, RESERVE, manifest

from .build import ARMS, check, digest
from .peer import Driver
from .qualification import BASE, SEND, RECON, CLOSE, REV, REPORT, truth


def rejected(fn, reason):
    try:
        fn()
    except ValueError as e:
        check(reason in str(e), str(e))
        return
    raise ValueError("poison accepted")


def capacity(root, source):
    db = Archive(root)
    base = db.capture(source)
    files = db.snapshot(base)
    roles = manifest(files)
    secret = db.save(dict(private="synthetic canary"))

    def test(limits, hidden):
        return preflight(db, base, roles, limits, RESERVE, [hidden])

    pin = test(CAPACITY, secret)
    rejected(lambda: test(CAPACITY, files["main.go"]), "exposure")
    actual = size(db, files)
    tight = {**CAPACITY, **{k: v + RESERVE[k] for k, v in actual.items()}}
    test(tight, secret)
    for k in actual:
        rejected(
            lambda: test(dict(tight, **{k: tight[k] - 1}), secret),
            "instrument capacity",
        )
    edit = Editor(db, base, {}, CAPACITY)
    for name in files:
        check(edit.text(name).encode() == (source / name).read_bytes(), "read")
    edit.edit("write", "marker.go", {"text": "package main\n"})
    edit.edit("move", "marker.go", {"destination": "moved.go"})
    edit.edit("replace", "moved.go", dict(old="main", text="demo"))
    check(edit.text("moved.go") == "package demo\n", "edit")
    edit.edit("delete", "moved.go", {})
    check(edit.files == files, "restore")
    return dict(
        pin=pin,
        actual=actual,
        reserve=RESERVE,
        limit=CAPACITY,
        negative=["exposure", *actual],
    )


def dependency(folder, arm, witness):
    build = json.loads((folder / arm / "build.json").read_bytes())
    edges = {
        line.split()[0]: [x for x in line.split()[1:] if x.startswith("pilot/")]
        for line in build["dependencies"]
    }
    direct = set(edges["pilot"])
    via = {(a, b) for a in direct for b in edges[a]}
    check(all(a != b for a, b in via), "cycle")
    # The import graph cannot substitute for dynamic callbacks or ledger history.
    records = witness["traces"]["anchor"]
    confirmed = records[6]["route"]
    required = [
        v for v in confirmed if "bank.go:" in v and v not in records[7]["route"]
    ]
    check(required, "absent or spurious provider")
    check(any("grant" in x.lower() for x in witness["allocation"]), "grant")
    return dict(
        imports=edges, second_edges=sorted(via), confirmed=confirmed, bank=required
    )


def probes(app, root):
    # Distinguish direct from transitive effects with an independent mediator cut.
    histories = {
        "normal": BASE + [dict(SEND, Fault="lost"), RECON, CLOSE, REV, REPORT],
        "no_effect": BASE + [dict(SEND, Fault="offline"), RECON, CLOSE, REV, REPORT],
        "no_mediator": BASE + [dict(SEND, Fault="lost"), CLOSE, REV, REPORT],
        "no_reverse": BASE + [dict(SEND, Fault="lost"), RECON, CLOSE, REPORT],
        "interchange": BASE + [SEND, RECON, CLOSE, REV, REPORT],
    }
    traces = {}
    for kind, seq in histories.items():
        with Driver(app, root / kind) as d:
            got = [d.step(c) for c in seq]
            check(got == truth(seq), "mechanism")
            traces[kind] = got
    final = {k: t[-1][0] for k, t in traces.items()}
    check(traces["normal"][2][0] == traces["no_effect"][2][0], "symptom")
    check(final["normal"] == final["interchange"], "equivalent result")
    check(final["no_mediator"] == final["no_effect"], "mediator bypass")
    check(
        final["normal"]["Closed"] == final["no_reverse"]["Closed"] == {"1": 272},
        "frozen period",
    )
    check(
        final["normal"]["Net"] == 0 and final["no_reverse"]["Net"] == 272,
        "negative control",
    )
    check(final["no_effect"]["Closed"] == {"1": 0}, "missing bank impact")
    return dict(inputs=histories, outputs=traces)


def main(base, second, sense, root):
    root.mkdir(parents=True)
    results = {}
    for a in ARMS:
        b = base / a
        same = {n: digest(b / n) for n in ("app", "app.exe")}
        check(same == {n: digest(second / a / n) for n in same}, "nonreproducible")
        results[a] = dict(
            build=same,
            capacity=capacity(root / a / "archive", b / "source"),
            routes=dependency(
                base, a, json.loads((sense / a / "witness.json").read_bytes())
            ),
            interventions=probes(b / "app.exe", root / a),
        )
    (root / "controls.json").write_text(json.dumps(results, indent=2))


if __name__ == "__main__":
    main(*(Path(p).resolve() for p in sys.argv[1:]))
