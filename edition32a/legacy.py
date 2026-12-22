"""Offline Windows replay of the 3.1 shelf. Run from benchmark with python -B
-m edition32a.legacy PATH_TO_3.1_REPORTS [unique_run_name]. No live study.
"""

import csv
import json
import os
import re
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition3.exports import ARMS, SCALES, goenv, resources
from edition3.measure import coverage
from edition3.oracle import directory
from edition3.qualification import inventory
from edition3.review import exercised
from edition31.exports import export
from edition31.mutations import observe
from edition31.oracle import trace
from edition31.population import population
from edition31.propagation import interventions
from edition31.qualification import ROSTER
from edition31.scale import specification

PRIVATE = Path(__file__).resolve().parents[1] / ".private"
CACHE = PRIVATE / "three"
CORE = [
    dict(Op="account", Customer="c", Active=True),
    dict(Op="list", SKU="s", Price=101),
    dict(Op="restock", SKU="s", Units=11),
    dict(Op="place", SKU="s", ID="order", Customer="c", Units=11),
    dict(Op="pay", ID="order"),
    dict(Op="ship", ID="order"),
]


def qualify(out, level, row, tests, cases, core):
    arm, scale = row["arm"], SCALES[level]
    name = scale + "/" + arm
    require(
        row["oracle"] == tests["oracle"]
        and all(int(row[k]) == tests[k] for k in ("commands", "sessions")),
        name + " histories",
    )
    base = out / scale / arm
    src = export(CACHE, scale, arm, base / "source")
    source = fingerprint(inventory(src))
    require(source == row["source"], name + " source")
    binary = base / "app.exe"
    subprocess.run(
        ["go", "build", "-buildvcs=false", "-trimpath", "-o", str(binary), "."],
        cwd=src,
        check=True,
        env=goenv(),
        timeout=300,
    )
    native = subprocess.check_output(
        ["go", "test", "-buildvcs=false", "-count=1", "-json", "./..."],
        cwd=src,
        env=goenv(),
        timeout=300,
    )
    (base / "native.jsonl").write_bytes(native)
    passed = sorted(
        e["Test"]
        for e in map(json.loads, native.splitlines())
        if e.get("Test") and e["Action"] == "pass"
    )
    require(passed == sorted(" ".join(ROSTER[: level + 1]).split()), name + " roster")
    activity = exercised(base, out / (scale + ".jsonl"), tests["commands"], arm, level)
    require(fingerprint(inventory(src)) == source, name + " source drift")
    propagation = {}
    for label, case in cases.items():
        observed = observe(binary, case["commands"])
        require(canonical(observed) == canonical(case["replies"]), name + " " + label)
        propagation[label] = fingerprint(observed)
    observed = observe(binary, CORE)
    require(canonical(observed) == canonical(core), name + " pilot")
    order = dict(observed[-1]["State"]["Orders"]["order"], ID="order")
    require(
        order
        == dict(
            ID="order", Customer="c", SKU="s", Units=11, Total=1000, Status="shipped"
        ),
        name + " cut",
    )
    print(
        name, "passed", tests["commands"], "commands,", len(cases), "links", flush=True
    )
    win = identity(binary.read_bytes())
    return dict(
        source=source,
        oracle=tests["oracle"],
        windows=win,
        same_windows_build=win == row["windows"],
        passed=passed,
        coverage=fingerprint(activity),
        propagation=propagation,
        order=order,
        pilot_trace=fingerprint(observed),
        implementation_31={
            k: int(row[k])
            for k in (
                "production_files",
                "production_bytes",
                "packages",
                "edges",
                "logical",
                "functions",
                "interfaces",
                "longest",
                "data_bytes",
            )
        },
    )


def assess(before, after):
    ratios = {field: n / before[field] for field, n in after.items()}
    meets = [field for field in ratios if 2 * after[field] >= 3 * before[field]]
    return dict(ratios=ratios, meets=meets, passes="links" in meets and len(meets) >= 3)


def main(reports, run="legacy-replay"):
    require(re.fullmatch("legacy[a-z0-9_-]*", run), "run name")
    out = PRIVATE / "edition32a" / "legacy" / run
    sdk = (
        Path.home()
        / "go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.0.windows-amd64/bin"
    )
    require((sdk / "go.exe").is_file(), "missing offline SDK")
    os.environ["PATH"] = (
        str(sdk) + os.pathsep + str(Path(os.environ["SystemRoot"]) / "System32")
    )
    os.environ.update(
        GOPROXY="off", GOSUMDB="off", GOVCS="*:off", GOENV="off", GOTELEMETRY="off"
    )
    version = subprocess.check_output(["go", "version"], env=goenv()).decode().strip()
    require(version == "go version go1.25.0 windows/amd64", version)
    out.mkdir(parents=True, exist_ok=True)
    require(not any(out.iterdir()), "nonempty destination")
    apps = Path(reports) / "Edition-3.1-applications.csv"
    instruments = Path(reports) / "Edition-3.1-instruments.json"
    with apps.open(encoding="utf-8-sig", newline="") as f:
        records = list(csv.DictReader(f))
    rows = {(r["scale"], r["arm"]): r for r in records}
    require(len(records) == len(rows) == len(SCALES) * len(ARMS) == 16, "roster")
    registry = coverage()
    require(
        len(registry) == 68
        and canonical(registry) == canonical(json.loads(instruments.read_bytes())),
        "instrument drift",
    )
    (out / "registry.json").write_bytes(canonical(registry))
    summary = {}
    for level, scale in enumerate(SCALES):
        tables = directory(resources(CACHE, level))
        histories, tests = population(level, tables)
        spec = specification(level, histories, tests)
        inherent = dict(
            obligations=len(spec["operations"]),
            responsibilities=len(spec["groups"]),
            links=len(spec["links"]),
            transitions=sum(map(len, spec["transitions"].values())),
        )
        require(
            all(
                int(rows[scale, a]["obligations"]) == inherent["obligations"]
                for a in ARMS
            ),
            "scope",
        )
        cases = dict(interventions(level, tables, histories, spec))
        require(cases.keys() == spec["links"].keys(), "missing link")
        (out / (scale + ".jsonl")).write_bytes(
            b"".join(canonical(h) + b"\n" for h in histories)
        )
        (out / (scale + "-spec.json")).write_bytes(canonical(spec))
        (out / (scale + "-cuts.json")).write_bytes(canonical(cases))
        core = trace(level, tables, CORE)
        require(all(reply["Code"] == "ok" for reply in core), "pilot history")
        with ThreadPoolExecutor(2) as pool:
            futures = {
                a: pool.submit(qualify, out, level, rows[scale, a], tests, cases, core)
                for a in ARMS
            }
            arms = {a: task.result() for a, task in futures.items()}
        summary[scale] = dict(
            prospective={"small": "small", "enterprise": "compact moderate"}.get(
                scale, "historical only"
            ),
            inherent=inherent,
            commands=tests["commands"],
            sessions=tests["sessions"],
            oracle=tests["oracle"],
            arms=arms,
            specification=fingerprint(spec),
            interventions=fingerprint(cases),
            environment=dict(
                historical_boundaries=spec["boundaries"],
                replay="native in-process corpus and Windows JSON stream probes",
                excluded=["Linux", "HTTP journal", "database", "live agents"],
            ),
            pilot=core,
        )
    dims = {k: v["inherent"] for k, v in summary.items()}
    growth = {
        a + " to " + b: assess(dims[a], dims[b])
        for a, b in [*zip(SCALES, SCALES[1:]), ("small", "enterprise")]
    }
    record = dict(
        schema="historical-replay/3.2A",
        scales=summary,
        toolchain=version,
        inputs={p.name: identity(p.read_bytes()) for p in (apps, instruments)},
        registry=fingerprint(registry),
        pilot_commands=CORE,
        proposed_rule="At least 1.5x on three of four dimensions including links",
        growth=growth,
    )
    (out / "legacy.json").write_bytes(canonical(record))
    print(out, dims, growth)


if __name__ == "__main__":
    main(*sys.argv[1:])
