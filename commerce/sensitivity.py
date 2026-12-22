"""Temporary function-entry tracing over immutable candidate builds."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from collections import Counter
from .build import ARMS, ROOT, check, digest, environment, inventory
from .qualification import compare
from .cases import histories, finance, m
from .model import Model


def trace(exe, seq, path, factory=Model):
    path.mkdir()
    spec = factory()
    want = [spec.execute(c) for c in seq]
    env = {k: os.environ[k] for k in ("SystemRoot", "WINDIR") if k in os.environ}
    p = subprocess.run(
        [exe],
        input="".join(json.dumps(c) + "\n" for c in seq),
        text=True,
        cwd=path,
        env=env,
        capture_output=True,
        check=True,
        timeout=120,
    )
    actual = [json.loads(s) for s in p.stdout.splitlines()]
    compare("instrumentation", seq, want, actual)
    routes = []
    for line in p.stderr.splitlines():
        if line == "@":
            routes.append([])
        elif routes:
            routes[-1].append(line)
    check(len(routes) == len(seq), "trace alignment")
    return [
        dict(command=c, visits=route, result=r)
        for c, route, r in zip(seq, routes, actual, strict=True)
    ]


def routes(rows, service, op):
    return [
        r
        for r in rows
        if (r["command"]["Service"], r["command"]["Op"]) == (service, op)
    ]


def contacts(r):
    return [x for x in r["visits"] if x.startswith(">")]


def evidence(rows):
    return {x for r in rows for x in r["visits"] if not x.startswith(">")}


def contrasts(data):
    flow = data["contrast"]
    check(
        flow[-1]["result"] == flow[-2]["result"]
        and flow[-1]["visits"] == flow[-2]["visits"],
        "null route",
    )
    recon = routes(flow, "merchant", "reconcile")[-1]
    retry = routes(flow, "merchant", "send")[-1]
    check(
        contacts(recon) == [">bank.reconcile"] and not contacts(retry), "coordination"
    )
    producer = routes(flow, "warehouse", "inspect")[-1]
    consumer = routes(flow, "merchant", "confirm")[-1]
    check(contacts(consumer) == [">warehouse.receipt"], "mediation")
    # Receiver sites may overlap, and a transaction can branch inside
    # one function. Bind each required observation to a single request.
    roles = {"recover": recon, "inspect": producer, "mediate": consumer}

    def signature(r):
        return (
            r["command"]["Service"],
            r["command"]["Op"],
            contacts(r),
            r["result"]["Code"],
        )

    sites = {name: evidence([r]) for name, r in roles.items()}
    check(
        all(sites.values())
        and all(r["result"]["Code"] == "ok" for r in roles.values()),
        "witness",
    )

    def discover(samples):
        return sorted(
            name
            for name, r in roles.items()
            if any(
                signature(s) == signature(r) and sites[name] <= evidence([s])
                for s in samples
            )
        )

    full = [producer, consumer, recon]
    check(discover(full) == discover(full[::-1]) == sorted(roles), "alternate ordering")
    check("recover" not in discover([producer, consumer, retry]), "false attribution")
    deep = data["journals"]
    lookup = routes(deep, "ledger", "attach")[-1]
    check(contacts(lookup) == [">plant.entry"], "costing")
    effects = Counter(x for row in deep for x in contacts(row))
    check(
        effects[">warehouse.dispatch"] >= 3 and effects[">plant.entry"] == 2,
        dict(effects),
    )
    unmatched = routes(flow, "merchant", "reconcile")[0]
    check("recover" not in discover([producer, consumer, unmatched]), "unmatched")
    forged = dict(recon, visits=retry["visits"])
    check("recover" not in discover([producer, consumer, forged]), "omitted provider")
    for name, r in roles.items():
        check(
            name not in discover([dict(r, visits=contacts(r))]),
            "missing source evidence",
        )
    return dict(
        required={
            k: dict(signature=signature(v), sites=sorted(sites[k]))
            for k, v in roles.items()
        },
        complete=discover(full),
        misplaced=discover([producer, consumer, retry]),
        contact=effects,
    )


def inspect(build, out, arm, groups=None, extra=None):
    base = build / arm
    target = out / arm
    src = target / "source"
    record = json.loads((base / "build.json").read_bytes())
    check(record["files"] == inventory(base / "source"), "build stale")
    shutil.copytree(base / "source", src, ignore=shutil.ignore_patterns("*.json"))
    counts = {}
    for module in ("orders", "network"):
        stats = json.loads(subprocess.check_output([out / "probe.exe", src / module]))
        counts.update({module + "/" + k: v for k, v in stats.items()})
    host = src / "network/wire/server.go"
    text = host.read_text()
    for anchor, insert in [
        ("var e envelope", 'println("@")'),
        ("called = true", 'println(">"+to+"."+c.Op)'),
    ]:
        check(text.count(anchor) == 1, anchor)
        text = text.replace(anchor, anchor + "\n" + insert)
    host.write_text(text, newline="\n")
    exe = target / "network.exe"
    subprocess.run(
        ["go", "build", "-trimpath", "-o", exe, "."],
        cwd=src / "network",
        env=environment(build / "go-cache"),
        check=True,
        timeout=240,
    )
    data = {
        name: trace(exe, seq, target / name)
        for name, seq in histories()
        if not groups or name in groups
    }
    data["contrast"] = trace(
        exe, finance() + [m("balance"), m("balance", "other")], target / "contrast"
    )
    if extra:
        extra(data, exe, target)
    result = target / "routes.json"
    result.write_text(json.dumps(data))
    hits = Counter(
        "network/" + site.split(":")[0]
        for rows in data.values()
        for row in rows
        for site in row["visits"]
        if not site.startswith(">")
    )
    for name, v in counts.items():
        if name.startswith("network/"):
            v["entries"] = hits[name]
    check(not set(hits) - set(counts), "missing site")
    (target / "inventory.json").write_text(json.dumps(counts))
    tests = contrasts(data)
    (target / "contrasts.json").write_text(
        json.dumps(
            dict(
                contrasts=tests,
                source=record["source"],
                raw=digest(result),
                probe=digest(exe),
                inventory=digest(target / "inventory.json"),
            )
        )
    )
    print(arm, len(hits), tests["misplaced"], flush=True)


def run(build, out, arms=ARMS, groups=None, extra=None):
    out.mkdir(parents=True)
    subprocess.run(
        [
            "go",
            "build",
            "-trimpath",
            "-o",
            out / "probe.exe",
            ROOT / "probe.go",
        ],
        env=environment(build / "go-cache"),
        check=True,
        timeout=240,
    )
    with ThreadPoolExecutor(3) as pool:
        list(pool.map(lambda a: inspect(build, out, a, groups, extra), arms))


if __name__ == "__main__":
    run(*(Path(v).absolute() for v in sys.argv[1:3]))
