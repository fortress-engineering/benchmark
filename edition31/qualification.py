"""Native and cross-platform qualification for trusted, public 3.1 exports only."""

import json
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition3.exports import ARMS, SCALES, goenv, resources
from edition3.oracle import directory
from edition3.qualification import (
    compare,
    database,
    endpoint,
    external,
    inventory,
    run,
    transport,
)
from edition3.review import exercised
from edition31.exports import export
from edition31.population import population
from verification.test_fidelity import PROBES

ROSTER = [
    "TestRefundOnce TestHoldAndDelivery TestOrderIsolation TestDeadlineAndReprice TestEntitlement",
    "TestSplitShipment TestCollection",
    "TestClaimRelease TestShortPick",
    "TestIndependentApproval TestRecoveryOnce TestPurchaseMatching TestRevokeParent",
]


def qualification(cache, out, level, arm, rows, info):
    scale = SCALES[level]
    base = out / scale / arm
    src = export(cache, scale, arm, base / "source")
    files = inventory(src)
    linux = base / "linux"
    linux.mkdir()
    log = {}
    log["vet"], _ = run(src, "vet", "./...")
    log["test"], events = run(src, "test", "-json", "-count=1", "./...")
    (base / "native.jsonl").write_bytes(events)
    passed = sorted(
        e["Test"]
        for e in map(json.loads, events.splitlines())
        if e.get("Test") and e["Action"] == "pass"
    )
    require(passed == sorted(" ".join(ROSTER[: level + 1]).split()), "native scope")
    log["passed"] = passed
    probe = src / "boundary_test.go"
    with probe.open("x", encoding="utf8") as f:
        f.write('package main\nimport "testing"\n' + PROBES[arm])
    try:
        log["probe"], _ = run(src, "test", "-count=1", "-run", "^TestBoundary$", ".")
    finally:
        probe.unlink()
    log["windows"], _ = run(src, "build", "-trimpath", "-o", str(base / "app.exe"), ".")
    log["win_digest"] = identity((base / "app.exe").read_bytes())
    log["build"], _ = run(
        src, "build", "-trimpath", "-o", str(linux / "app"), ".", linux=True
    )
    log["binary"] = identity((linux / "app").read_bytes())
    log["size"] = (linux / "app").stat().st_size
    log["wire"] = external(linux, rows)
    # The independently built Windows process checks each new case, plus a complete
    # Windows in-process corpus below. Legacy-only transport is also checked on Linux.
    win = []
    for seq, wants in rows:
        if not any("Work" in c for c in seq):
            continue
        proc = subprocess.run(
            [base / "app.exe"],
            input=b"".join(canonical(x) + b"\n" for x in seq),
            capture_output=True,
            timeout=45,
        )
        require(not proc.returncode and not proc.stderr, "Windows transport")
        win.append(compare(proc.stdout, [(seq, wants)]))
    log["windows_streams"] = win
    activity = exercised(base, out / (scale + ".jsonl"), info["commands"], arm, level)
    require(files == inventory(src), "source drift")
    result = dict(
        schema="qualification/3.1",
        arm=arm,
        scale=scale,
        source=fingerprint(files),
        tests=info,
        log=log,
        activity=activity,
    )
    (base / "result.json").write_bytes(canonical(result))
    print("qualified", scale, arm, len(files), info["commands"], flush=True)
    return result


def interruptions(out, journeys):
    evidence = {}
    with database() as (url, sql):
        for s in SCALES:
            seq, wants = journeys[s]
            milestone = dict(
                small="validate", moderate="bill", large="pick", enterprise="lease"
            )[s]
            cut = next(i + 1 for i, c in enumerate(seq) if c["Op"] == milestone)
            require(cut < len(seq) and wants[cut - 1]["Code"] == "ok", "restart anchor")
            for a in ARMS:
                host = out / "journal.exe"
                app = out / s / a / "app.exe"
                sql("DROP TABLE IF EXISTS order_requests")
                with endpoint(host, app, url) as send:
                    for i in range(cut):
                        require(send(str(i), seq[i]) == wants[i], "before restart")
                with endpoint(host, app, url) as send:
                    require(
                        send(str(cut - 1), seq[cut - 1]) == wants[cut - 1], "duplicate"
                    )
                    for i in range(cut, len(seq)):
                        require(send(str(i), seq[i]) == wants[i], "after restart")
                require(
                    int(sql("SELECT count(*) FROM order_requests")) == len(seq),
                    "duplicated movement",
                )
                evidence[s + "/" + a] = dict(
                    split=cut,
                    length=len(seq),
                    requests=fingerprint(seq),
                    replies=fingerprint(wants),
                )
                print("recovered", s, a, len(seq), flush=True)
    (out / "recovery.json").write_bytes(canonical(evidence))


def matrix(cache, out):
    require(
        subprocess.check_output(["go", "env", "GOVERSION"], env=goenv()).strip()
        == b"go1.25.0",
        "toolchain",
    )
    out.mkdir(parents=True, exist_ok=False)
    journeys = {}
    for i, s in enumerate(SCALES):
        rows, info = population(i, directory(resources(cache, i)))
        (out / (s + ".jsonl")).write_bytes(b"".join(canonical(x) + b"\n" for x in rows))
        journeys[s] = rows[
            info["controls"][["warranty", "billing", "aftercare", "integration"][i]]
        ]
        with ThreadPoolExecutor(2) as pool:
            reports = list(
                pool.map(
                    lambda arm: qualification(cache, out, i, arm, rows, info), ARMS
                )
            )
        require(
            len({r["log"]["wire"]["wire"] for r in reports})
            == len({fingerprint(r["log"]["windows_streams"]) for r in reports})
            == 1,
            "differential drift",
        )
    transport(cache, out)
    interruptions(out, journeys)


if __name__ == "__main__":
    matrix(*[Path(p).resolve() for p in sys.argv[1:]])
