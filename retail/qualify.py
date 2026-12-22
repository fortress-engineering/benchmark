"""Reproduce the frozen retail qualification offline against private histories."""

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from campaigns.archive import canonical, fingerprint, identity
from .exports import ROOT, ARMS, SCALES, export, goenv, render, resources
from .market import directory, require
from .oracle import trace

BASELINE = json.loads((ROOT / "baseline.json").read_bytes())


def verify_source(inventory, scale, arm):
    original = BASELINE[scale]["original"][arm]
    # Authenticate the boundary correction and reconstruct the historical inventory.
    previous = inventory.copy()
    if arm == "clean":
        for path, (before, after) in json.loads((ROOT / "boundary.json").read_bytes())[
            scale
        ].items():
            require(previous.get(path) == after, f"{scale}/{arm} source drift")
            previous[path] = before
    require(
        "README.md" in inventory
        and fingerprint(previous | {"README.md": original["readme"]})
        == original["source"],
        f"{scale}/{arm} source drift",
    )
    count = sum(p.endswith(".go") and not p.endswith("_test.go") for p in inventory)
    require(count == original["production_files"], "production file count")
    return count


def inventory(root):
    return {
        p.relative_to(root).as_posix(): identity(p.read_bytes())
        for p in root.rglob("*")
        if p.is_file()
    }


def histories(cache, replay, scale):
    fixture = replay / (scale + ".jsonl")
    rows = [json.loads(row) for row in fixture.read_bytes().splitlines()]
    cuts = json.loads((replay / (scale + "-cuts.json")).read_bytes())
    base = BASELINE[scale]
    require(fingerprint(rows) == base["oracle"], scale + " histories")
    require(fingerprint(cuts) == base["interventions"], scale + " interventions")
    require(
        len(rows) == base["sessions"]
        and sum(len(seq) for seq, _ in rows) == base["commands"],
        "incomplete histories",
    )
    tables = directory(resources(cache, scale))
    for i, (seq, replies) in enumerate(rows):
        require(
            canonical(trace(scale, tables, seq)) == canonical(replies),
            f"{scale} oracle session {i}",
        )
    for label, case in cuts.items():
        require(
            canonical(trace(scale, tables, case["commands"]))
            == canonical(case["replies"]),
            f"{scale} oracle intervention {label}",
        )
    return fixture, cuts


def run_go(root, *args, **extra):
    return subprocess.check_output(
        ["go", *args], cwd=root, env=goenv() | extra, timeout=300
    )


def verify_app(cache, root, scale, arm, fixture, cuts):
    label = f"{scale}/{arm}"
    base = BASELINE[scale]
    expected = {k: identity(v) for k, v in render(cache, scale, arm).items()}
    files = verify_source(expected, scale, arm)
    require(inventory(root) == expected, label + " exported files")
    native = run_go(root, "test", "-buildvcs=false", "-count=1", "-json", "./...")
    passed = sorted(
        e["Test"]
        for e in map(json.loads, native.splitlines())
        if e["Action"] == "pass" and e.get("Test")
    )
    require(passed == base["tests"], label + " native test roster")
    run_go(root, "vet", "-buildvcs=false", "./...")
    with TemporaryDirectory() as temp:
        binary = Path(temp).resolve() / "orders.exe"
        run_go(root, "build", "-buildvcs=false", "-trimpath", "-o", str(binary), ".")
        build = identity(binary.read_bytes())
        for key, case in cuts.items():
            raw = b"".join(canonical(c) + b"\n" for c in case["commands"])
            observed = subprocess.check_output(
                [str(binary)], cwd=root, input=raw, timeout=30
            )
            require(
                canonical([json.loads(line) for line in observed.splitlines()])
                == canonical(case["replies"]),
                label + " process " + key,
            )
    driver = root / "retail_replay_test.go"
    with driver.open("xb") as f:
        f.write((ROOT / "replay.go.txt").read_bytes())
    try:
        out = run_go(
            root,
            "test",
            "-buildvcs=false",
            "-count=1",
            "-v",
            "-run",
            "^TestRetailHistories$",
            ".",
            RETAIL_HISTORIES=str(fixture.resolve()),
        )
        signature = f"sessions={base['sessions']} commands={base['commands']}"
        require(
            signature.encode() in out and b"--- PASS: TestRetailHistories" in out,
            label + " replay count",
        )
    finally:
        driver.unlink()
    require(inventory(root) == expected, label + " test side effects")
    print(label, signature, "process probes", len(cuts), flush=True)
    return dict(
        source=fingerprint(expected),
        binary=build,
        tests=passed,
        production_files=files,
        tables_and_licenses=sum(
            k.startswith("internal/tables/") and not k.endswith(".go") for k in expected
        ),
        process_probes=len(cuts),
    )


def qualify(cache, replay):
    version = run_go(ROOT, "version").decode().strip()
    require(
        version.startswith("go version go1.25.0 ")
        and version.endswith(("/amd64", "/arm64")),
        version,
    )
    report = {"toolchain": version, "baseline": fingerprint(BASELINE), "scales": {}}
    for scale in SCALES:
        fixture, cuts = histories(cache, replay, scale)

        def check(arm):
            with TemporaryDirectory() as temp:
                root = export(cache, scale, arm, Path(temp) / "source")
                return verify_app(cache, root, scale, arm, fixture, cuts)

        with ThreadPoolExecutor(2) as pool:
            arms = dict(zip(ARMS, pool.map(check, ARMS), strict=True))
        report["scales"][scale] = {
            k: BASELINE[scale][k]
            for k in ("sessions", "commands", "oracle", "interventions")
        } | {"arms": arms}
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=Path)
    parser.add_argument("replay", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    result = qualify(args.cache, args.replay)
    with args.output.open("xb") as f:
        f.write(canonical(result) + b"\n")
