"""Rehearse the frozen references only. Never run candidate code on the operator host."""

import json
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition3.exports import ARMS, ROOT, SCALES, export, goenv, resources
from edition3.oracle import directory, trace
from edition3.population import journey, population
from execution.worker import IMAGE
from suite.judge import strict
from verification.test_fidelity import PROBES
from verification.test_service import Service, database, endpoint

# A fresh child per independent session. Never interpolate JSON into shell code.
LOOP = """cp /src/app /tmp/app
chmod 700 /tmp/app
while IFS= read -r block; do
 printf '%s\\n' "$block" | tr '\\011' '\\012' | /tmp/app
done"""


def exchange(rows):
    return b"".join(b"\t".join(map(canonical, cmd)) + b"\n" for cmd, _ in rows)


def compare(raw, rows):
    actual = iter(raw.split(b"\n"))
    for i, (cmd, wants) in enumerate(rows):
        require(len(wants) == len(cmd), "incomplete expected stream")
        for j, want in enumerate(wants):
            got = strict(next(actual).decode("utf8"))
            if canonical(got) != canonical(want):
                raise ValueError(
                    (
                        "behavior",
                        i,
                        j,
                        cmd[j],
                        {
                            k: (got.get("State", {}).get(k), want["State"].get(k))
                            for k in (
                                got.get("State", {}).keys() | want["State"].keys()
                            )
                            if got.get("State", {}).get(k) != want["State"].get(k)
                        },
                        got.get("Code"),
                        want["Code"],
                    )
                )
    require(list(actual) == [b""], "trailing output")
    return identity(raw)


def external(app, rows):
    start = time.monotonic_ns()
    p = subprocess.run(
        [
            "docker",
            "run",
            "--rm",
            "-i",
            "--pull=never",
            "--network=none",
            "--read-only",
            "--cap-drop=ALL",
            "--user=65534:65534",
            "--security-opt=no-new-privileges",
            "--memory=2g",
            "--cpus=2",
            "--pids-limit=256",
            "--tmpfs=/tmp:rw,exec,size=1g,mode=1777",
            "--mount",
            f"type=bind,src={app.resolve()},dst=/src,readonly",
            IMAGE,
            "/bin/sh",
            "-ec",
            LOOP,
        ],
        input=exchange(rows),
        capture_output=True,
        timeout=300,
    )
    elapsed = time.monotonic_ns() - start
    require(not p.returncode and not p.stderr, repr(p.stderr[:500]))
    return dict(
        wire=compare(p.stdout, rows),
        elapsed_ns=elapsed,
        bytes=len(p.stdout),
        image=IMAGE,
    )


def run(where, *args, linux=False):
    env = goenv()
    if linux:
        env.update(GOOS="linux", GOARCH="amd64")
    begin = time.monotonic_ns()
    p = subprocess.run(
        ["go", *args], cwd=where, env=env, capture_output=True, timeout=300
    )
    ns = time.monotonic_ns() - begin
    require(not p.returncode, repr([args, p.stderr[:1000], p.stdout[-1100:]]))
    return dict(
        command=list(args), ns=ns, output=identity(p.stdout), errors=identity(p.stderr)
    ), p.stdout


def check(cache, out, scale, arm, rows, info):
    label = scale + "/" + arm
    base = out / label
    path = export(cache, scale, arm, base / "source")
    source = inventory(path)
    (base / "linux").mkdir()
    log = {}
    log["build"], _ = run(
        path, "build", "-trimpath", "-o", str(base / "linux/app"), ".", linux=True
    )
    log["binary"] = identity((base / "linux/app").read_bytes())
    log["size"] = (base / "linux/app").stat().st_size
    log["wire"] = external(base / "linux", rows)
    log["windows"], _ = run(
        path, "build", "-trimpath", "-o", str(base / "app.exe"), "."
    )
    log["vet"], _ = run(path, "vet", "./...")
    log["test"], events = run(path, "test", "-json", "-count=1", "./...")
    passed = sorted(
        e["Test"]
        for line in events.splitlines()
        if (e := json.loads(line)).get("Test") and e["Action"] == "pass"
    )
    names = [
        "TestDeadlineAndReprice",
        "TestHoldAndDelivery",
        "TestOrderIsolation",
        "TestRefundOnce",
    ]
    for n in range(SCALES.index(scale)):
        names += [
            ["TestSplitShipment"],
            ["TestClaimRelease"],
            ["TestIndependentApproval", "TestRecoveryOnce", "TestPurchaseMatching"],
        ][n]
    require(passed == sorted(names), "test scope")
    log["passed"] = passed
    probe = path / "boundary_test.go"
    with probe.open("x", encoding="utf8") as f:
        f.write('package main\nimport "testing"\n' + PROBES[arm])
    try:
        log["probe"], _ = run(path, "test", "-count=1", "-run", "^TestBoundary$", ".")
    finally:
        probe.unlink()
    require(inventory(path) == source, "source drift")
    report = dict(
        schema="qualification/3",
        scale=scale,
        arm=arm,
        source=fingerprint(source),
        tests=info,
        log=log,
    )
    (base / "result.json").write_bytes(canonical(report))
    print(label, len(source), info["commands"], log["wire"]["wire"][:10], flush=True)
    return report


def inventory(path):
    return {
        p.relative_to(path).as_posix(): identity(p.read_bytes())
        for p in sorted(path.rglob("*"))
        if p.is_file()
    }


def transport(cache, out):
    service = out / "journal.exe"
    run(ROOT.parent / "application/service", "build", "-o", str(service), ".")
    results = {}
    with database() as (url, sql):
        for level, scale in enumerate(SCALES):
            tables = directory(resources(cache, level))
            seq = journey(level)
            expected = trace(level, tables, seq)
            for arm in ARMS:
                key = scale + "/" + arm
                app = out / key / "app.exe"
                Service().exercise(service, app, url, sql)
                sql("DROP TABLE IF EXISTS order_requests")
                # Recover a live previous-tier prefix, then append the new-tier suffix.
                split = 4 if level else 2
                prior = out / SCALES[max(0, level - 1)] / arm / "app.exe"
                with endpoint(service, prior, url) as send:
                    for i in range(split):
                        require(send(str(i), seq[i]) == expected[i], "initial service")
                with endpoint(service, app, url) as send:
                    for i in range(split, len(seq)):
                        require(send(str(i), seq[i]) == expected[i], "upgrade")
                with endpoint(service, app, url) as send:
                    require(
                        send(str(len(seq) - 1), seq[-1]) == expected[-1]
                        and send("final", {"Op": "report"}) == expected[-1],
                        "new replay",
                    )
                require(
                    int(sql("SELECT count(*) FROM order_requests")) == len(seq) + 1,
                    "duplicate append",
                )
                results[key] = dict(
                    legacy_control=True,
                    prior=identity(prior.read_bytes()),
                    application=identity(app.read_bytes()),
                    requests=len(seq),
                    reply=fingerprint(expected),
                )
                print("persistence", key, flush=True)
    (out / "persistence.json").write_bytes(canonical(results))


def matrix(cache, out, workers=2):
    require(
        subprocess.check_output(["go", "env", "GOVERSION"], env=goenv()).strip()
        == b"go1.25.0",
        "toolchain",
    )
    out.mkdir(parents=True, exist_ok=False)
    for level, scale in enumerate(SCALES):
        rows, info = population(level, directory(resources(cache, level)))
        with ThreadPoolExecutor(workers) as executor:
            results = list(
                executor.map(
                    lambda arm: check(cache, out, scale, arm, rows, info), ARMS
                )
            )
        require(len({r["tests"]["oracle"] for r in results}) == 1, "differential input")
        require(
            len({r["log"]["wire"]["wire"] for r in results}) == 1,
            "byte-level differential failure",
        )
    transport(cache, out)


if __name__ == "__main__":
    matrix(Path(sys.argv[1]).resolve(), Path(sys.argv[2]).resolve())
