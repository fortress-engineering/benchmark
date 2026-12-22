"""Replay receipt patches independently and retain complete command histories."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor
from threading import Barrier, Event

from .build import ARMS, export, digest, check
from .qualification import imported, grant, REPORT, score, truth
from .peer import Driver


def compete(binary, dest, first, provider):
    rendezvous = Barrier(2)
    permit = Event()
    with Driver(binary, dest, provider) as d:
        d.step(imported())

        def submit(key):
            rendezvous.wait(timeout=15)
            if key != first:
                check(permit.wait(timeout=15), "schedule")
            d.step(grant(key, 7))
            permit.set()

        with ThreadPoolExecutor(2) as pool:
            list(pool.map(submit, ("red", "blue")))
        d.stop()
        view, _ = d.step(REPORT)
        check(list(view["Credits"]) == [first], "quarantine")
        score("ordered", [c for c, r in d.log], [r for c, r in d.log])
        return d.log


def replay(root, out):
    out.mkdir()
    ref = json.loads((root / "mutations/results.json").read_bytes())
    commands = list(ref["commands"].values())
    baseline = truth(commands)
    check(json.loads(json.dumps(baseline)) == list(ref["expected"].values()), "truth")
    env = dict(
        os.environ,
        GOPROXY="off",
        GOTOOLCHAIN="go1.25.0",
        GOWORK="off",
        CGO_ENABLED="0",
        GOCACHE=str(root / "build3/cache"),
        GOMAXPROCS="2",
    )

    def arm_cases(arm):
        started = time.perf_counter()
        records = {}
        for case in ref["arms"][arm]["results"]:
            site = case["site"]
            with tempfile.TemporaryDirectory(dir=out) as tmp:
                base = Path(tmp)
                source = base / "source"
                export(arm, source)
                if site:
                    path = source / site["file"]
                    data = path.read_text().splitlines(keepends=True)
                    location = site["line"] - 1
                    n = len(site["before"].splitlines())
                    check(
                        "".join(data[location : location + n]).rstrip()
                        == site["before"],
                        "site",
                    )
                    data[location : location + n] = [site["after"] + "\n"]
                    path.write_bytes("".join(data).encode())
                    check(digest(path) == site["sha256"], "mutant reconstruction")
                binary = base / "pilot.exe"
                subprocess.run(
                    [
                        "go",
                        "build",
                        "-trimpath",
                        "-mod=readonly",
                        "-buildvcs=false",
                        "-o",
                        binary,
                        ".",
                    ],
                    cwd=source,
                    check=True,
                    timeout=120,
                    env=env,
                )
                check(digest(binary) == case["binary"], "changed mutant")
                with Driver(binary, base / "ledger", "db") as client:
                    actual = [client.step(c) for c in commands]
                diff = {
                    k: a
                    for k, a, b in zip(ref["commands"], actual, baseline, strict=True)
                    if a != b
                }
                check(bool(diff) == (case["family"] != "valid"), "sensitivity")
                check(
                    json.loads(json.dumps(diff)) == case["observed_differences"],
                    "discrepancy",
                )
                records[case["name"]] = actual
        schedules = {
            p + "-" + k: compete(
                root / "build3" / arm / "app.exe", out / (arm + p + k), k, p
            )
            for k in ("red", "blue")
            for p in ("db", "json")
        }
        report = dict(
            schedules=schedules,
            histories=records,
            elapsed=time.perf_counter() - started,
        )
        (out / (arm + ".json")).write_text(json.dumps(report))
        print(arm, len(records), report["elapsed"], flush=True)

    with ThreadPoolExecutor(4) as pool:
        list(pool.map(arm_cases, ARMS))


if __name__ == "__main__":
    replay(*(Path(p).absolute() for p in sys.argv[1:]))
