"""Positive and null instrument controls. No live subjects or effort inference."""

from pathlib import Path
import json
import os
import sys
import subprocess
from concurrent.futures import ThreadPoolExecutor

from .qualification import truth, TRACE, BASE, SEND, CLOSE, REPORT, RECON
from .build import ARMS, ROOT, check, export


def run_sequence(app, path, commands):
    path.mkdir()
    log = []
    for c, (want, call) in zip(commands, truth(commands), strict=True):
        inp = json.dumps(c) + "\n"
        if call:
            inp += json.dumps(call[-1]) + "\n"
        proc = subprocess.run(
            [app],
            input=inp,
            text=True,
            capture_output=True,
            cwd=path,
            check=True,
            timeout=15,
        )
        out = [json.loads(x) for x in proc.stdout.splitlines()]
        expected = [want]
        if call:
            expected.insert(0, dict(Verb=call[0], Key=call[1], Amount=call[2]))
        check(out == expected, "instrumentation altered behavior")
        log.append(dict(command=c, route=proc.stderr.splitlines(), observed=out))
    return log


def sites(row):
    return set(row["route"])


def changed(a, b):
    return sorted(k for k, v in a.items() if b[k] != v)


def measure(arm, root, env):
    dest = root / arm
    src = dest / "source"
    export(arm, src)
    counts = json.loads(subprocess.check_output([root / "probe.exe", src]))
    app = dest / "probe-app.exe"
    subprocess.run(
        ["go", "build", "-trimpath", "-buildvcs=false", "-o", app, "."],
        env=env,
        cwd=src,
        check=True,
        timeout=240,
    )
    # Anchor, pending settlement, already-paid retry, late reversal and a null edit.
    log = run_sequence(app, dest / "base", TRACE + [dict(REPORT, ID="ignored")])
    check(
        log[-2]["observed"] == log[-1]["observed"] and sites(log[-1]) == sites(log[-2]),
        "irrelevant identifier changed report",
    )
    # A report, credit allocation and settlement require different source evidence.
    report = sites(log[-1])
    allocation = sites(log[1]) - report
    contact = sites(log[6]) - sites(log[7])
    check(
        all([allocation, contact]) and not contact.issubset(allocation),
        "owner separation",
    )
    check(any("bank.go:" in site for site in contact), "bank path missed")
    check(len(log[6]["observed"]) == 2 and len(log[7]["observed"]) == 1, "retry")
    # Direct settle vs interrupted send + later reconciliation. Equal merchant outcome.
    simple = run_sequence(app, dest / "direct", BASE + [SEND, CLOSE, REPORT])
    delayed = run_sequence(
        app, dest / "retry", BASE + [dict(SEND, Fault="lost"), RECON, CLOSE, REPORT]
    )
    omitted = run_sequence(
        app, dest / "omitted", BASE + [dict(SEND, Fault="lost"), CLOSE, REPORT]
    )

    def final(rows):
        return rows[-1]["observed"][-1]

    check(final(simple) == final(delayed), "equivalence")
    effects = changed(final(delayed), final(omitted))
    check(effects == ["Closed", "Credits", "Net"], "propagation")

    def visits(rows):
        return sum(len(r["observed"]) - 1 for r in rows)

    check((visits(simple), visits(delayed)) == (1, 2), "coordination")

    # Query controls use necessary evidence sets rather than one required path.
    def discovery(answer, required):
        return dict(
            missed=sorted(required - answer), unrelated=sorted(answer - required)
        )

    complete = allocation | contact
    enough = discovery(complete, complete)
    partial = discovery(allocation, complete)
    check(not enough["missed"] and partial["missed"], "incomplete discovery")
    traces = dict(anchor=log, direct=simple, retry=delayed, omitted=omitted)
    exercised = {
        s.split(":")[0] for rows in traces.values() for r in rows for s in r["route"]
    }
    check(
        exercised
        == {
            k
            for k, v in counts.items()
            if v.get("functions") and not k.startswith("wire/")
        },
        ("missing executed file", arm, exercised),
    )
    result = dict(
        arm=arm,
        counts=counts,
        allocation=sorted(allocation),
        contact=sorted(contact),
        partial=partial,
        complete=enough,
        effects=effects,
        traces=traces,
    )
    (dest / "witness.json").write_text(json.dumps(result, indent=2))
    print(arm, len(allocation), len(contact), len(exercised), flush=True)


if __name__ == "__main__":
    root = Path(sys.argv[1]).resolve()
    root.mkdir(parents=True)
    env = dict(
        os.environ,
        GOPROXY="off",
        GOTOOLCHAIN="go1.25.0",
        GOWORK="off",
        GOCACHE=str(Path(sys.argv[2]).resolve()),
        CGO_ENABLED="0",
        GOMAXPROCS="2",
    )
    subprocess.run(
        [
            "go",
            "build",
            "-trimpath",
            "-buildvcs=false",
            "-o",
            root / "probe.exe",
            ROOT / "probe.go",
        ],
        env=env,
        check=True,
    )
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda a: measure(a, root, env), ARMS))
