"""Offline composition qualification. Run from benchmark with
python -B -m commerce.bridge BUILDROOT NEW_OUT [arms...].
"""

import json
import os
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from campaigns.archive import canonical, fingerprint
from .build import ARMS, ROOT, check, digest, environment
from .qualification import compare


def aftercare(binary, home):
    commands, wants = [], []

    def add(op, key="", service="merchant", rows=None, **kw):
        commands.append(dict(Service=service, Op=op, ID=key, **kw))
        wants.append(dict(Code="ok", Rows=rows))

    add("entitlement", "Sale", rows={"Sale": "Part:11:11:1000:173"})
    add("site", "Shop", "warehouse", Units=12)
    add("request", "R", Ref="Sale", Site="Shop", Units=11, Actor="A")
    add("collect", "R")
    add("inspect", "R", "warehouse", Kind="release", Actor="B")
    add("confirm", "R", Actor="C")
    add("fund", "F", Amount=1000)
    add("refund", "T", Ref="R", Actor="D")
    add("authorize", "T", Actor="E")
    add("send", "T")
    add("audit", service="bank", rows={"T": "refund:1000"})
    add(
        "stock",
        service="warehouse",
        Site="Shop",
        SKU="Part",
        rows={"Part": "11:0:0:0:1:open"},
    )
    add("balance", rows={"cash": "0:0:0:1000:173:1"})
    add("entitlement", "Sale", rows={"Sale": "Part:11:0:1000:173"})
    p = subprocess.run(
        [binary],
        cwd=home,
        input=b"".join(canonical(c) + b"\n" for c in commands),
        env=dict(os.environ, NETWORK_BANK="register"),
        capture_output=True,
        timeout=60,
        check=True,
    )
    actual = list(map(json.loads, p.stdout.splitlines()))
    compare(home, commands, wants, actual)
    (home / "aftercare.json").write_bytes(canonical([commands, actual]))


def qualify(out, base):
    arm = base.name
    parent = out / arm
    parent.mkdir()
    journal = [
        dict(Op="account", Customer="Buyer", Active=True),
        dict(Op="list", SKU="Part", Price=101),
        dict(Op="restock", SKU="Part", Units=11),
        dict(Op="place", SKU="Part", ID="Sale", Customer="Buyer", Units=11),
        dict(Op="list", SKU="Part", Price=777),
        dict(Op="pay", ID="Sale"),
        dict(Op="ship", ID="Sale"),
    ]
    warrant = dict(
        Op="warrant", Work=dict(ID="Sale", Key="w", Actor="A", Units=1, Day=1)
    )
    approve = dict(Op="validate", Work=dict(Key="w", Actor="B"))
    replace = dict(Op="replace", Work=dict(Key="w", Units=1))
    withdraw = dict(Op="withdraw", Work=dict(Key="w"))
    template = dict(
        Arm=arm,
        Build=digest(base / "build.json"),
        ID="Sale",
        Customer="Buyer",
        SKU="Part",
        Units=11,
        Total=1000,
        Tax=173,
        Journal=journal,
    )
    evidence = {}

    def run(home, name, expect="", fault="", pin=None, **changes):
        cert = dict(template, Home=str(home), **changes)
        path = parent / (name + ".json")
        path.write_bytes(canonical(cert))
        cmd = [out / "cutover.exe", base, path, pin or fingerprint(cert), fault]
        p = subprocess.run(cmd, cwd=home, capture_output=True, timeout=60)
        if expect:
            check(p.returncode == 1 and expect in p.stderr.decode(), (name, p))
        else:
            proof = home / "custody.json"
            receipt = digest(proof)
            check(
                p.returncode == 0
                and p.stdout.decode().strip() == receipt
                and (home / "applied.sha256").read_text() == receipt,
                (name, p),
            )
            check(json.loads(proof.read_bytes())["Certificate"] == cert, name)
        evidence[name] = dict(
            seal=cmd[-2], result=(p.stderr or p.stdout).decode().strip()
        )

    rejected = parent / "rejected"
    rejected.mkdir()
    for key, value in dict(
        ID="sale", Customer="buyer", SKU="part", Units=10, Total=999
    ).items():
        run(rejected, key, "shipment mismatch", **{key: value})
    run(rejected, "tax", "invalid certificate", Tax=1001)
    run(rejected, "unmatched", "unmatched build", Build="0" * 64)
    run(rejected, "paid", "shipment mismatch", Journal=journal[:-1])
    run(
        rejected,
        "returned",
        "shipment mismatch",
        Journal=journal + [dict(Op="return", ID="Sale")],
    )
    run(rejected, "failed", "rejected journal", Journal=journal + [journal[-1]])
    for key, tail in [
        ("open", [warrant]),
        ("approved", [warrant, approve]),
        ("replaced", [warrant, approve, replace]),
    ]:
        run(rejected, key, "legacy warranty", Journal=journal + tail)
    check(not any(rejected.iterdir()), "rejected export modified store")
    template["Journal"] = journal + [warrant, withdraw]
    contaminated = parent / "contaminated"
    contaminated.mkdir()
    run(contaminated, "interrupted", "merchant exit status 73", "before")
    alien = dict(
        Service="merchant",
        Op="order",
        ID="Sale",
        SKU="Part",
        Units=11,
        Amount=1000,
        Tax=174,
    )
    injected = subprocess.check_output(
        [base / "network.exe"],
        input=canonical(alien) + b"\n",
        cwd=contaminated,
        timeout=30,
    )
    check(json.loads(injected)["Code"] == "ok", "injection control")
    run(contaminated, "collision", "entitlement mismatch")
    check(not (contaminated / "applied.sha256").exists(), "foreign duplicate adopted")
    fresh = parent / "concurrent"
    fresh.mkdir()
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda name: run(fresh, name), ["first", "second"]))
    check(
        json.loads((fresh / "merchant.json").read_bytes())["Revision"] == 1,
        "duplicate import",
    )
    displaced = subprocess.run(
        [
            out / "cutover.exe",
            base,
            parent / "first.json",
            evidence["first"]["seal"],
            "",
        ],
        cwd=rejected,
        capture_output=True,
        timeout=30,
    )
    check(
        displaced.returncode == 1
        and b"wrong destination" in displaced.stderr
        and not any(rejected.iterdir()),
        "relocated cut",
    )
    typo = parent / "unrecognized"
    typo.mkdir()
    run(typo, "unrecognized", "unknown interruption", "prepard")
    check(
        not any(
            (typo / f).exists()
            for f in ("custody.json", "merchant.json", "applied.sha256")
        ),
        "unexpected import",
    )

    for fault, code in [("before", 73), ("prepared", 74), ("after", 75)]:
        home = parent / fault
        home.mkdir()
        run(home, fault, "merchant exit status " + str(code), fault)
        check((home / "merchant.json").exists() == (fault == "after"), fault)
        check(not (home / "applied.sha256").exists(), fault)
        proof = digest(home / "custody.json")
        run(
            home,
            fault + "-tamper",
            "unsealed certificate",
            pin=evidence[fault]["seal"],
            Tax=174,
        )
        run(home, fault + "-fork", "custody conflict", Tax=174)
        run(home, fault + "-retry")
        check(json.loads((home / "merchant.json").read_bytes())["Revision"] == 1, fault)
        aftercare(base / "network.exe", home)
        state = digest(home / "merchant.json")
        run(home, fault + "-again")
        check(
            state == digest(home / "merchant.json")
            and proof == digest(home / "custody.json"),
            fault,
        )
    (parent / "results.json").write_bytes(canonical(evidence))
    print(arm, len(evidence), "bridge probes passed", flush=True)


def main(build, output, *arms):
    root, out = Path(build).resolve(), Path(output).resolve()
    arms = arms or ARMS
    check(set(arms) <= set(ARMS) and len(set(arms)) == len(arms), "arm list")
    out.mkdir(parents=True)
    env = dict(environment(out / "go-cache"), GOVCS="*:off")
    for args in [
        ["test", "-count=1", "./..."],
        ["build", "-trimpath", "-o", str(out / "cutover.exe"), "."],
    ]:
        subprocess.run(
            ["go", *args], cwd=ROOT / "cutover", env=env, check=True, timeout=300
        )
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda arm: qualify(out, root / arm), arms))


if __name__ == "__main__":
    main(*sys.argv[1:])
