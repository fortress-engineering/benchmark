"""Measure source and routes separately from observed business scope."""

from pathlib import Path
from collections import Counter, defaultdict
import json
from functools import cache
import sys
from edition32a.study import scope
from edition3.measure import coverage
from .build import ARMS, check, digest, inventory
from .scale import responsibilities


def graph(build):
    nodes = {}
    for module in ("network", "orders"):
        for s in (build / (module + "-imports.txt")).read_text().splitlines():
            name, *links = s.split()
            if name != "network/wire":
                nodes[name] = links
    edges = {k: sorted(set(v) & nodes.keys()) for k, v in nodes.items()}
    inbound = Counter(d for deps in edges.values() for d in deps)

    @cache
    def depth(p):
        return max((depth(k) + 1 for k in edges[p]), default=0)

    return dict(
        edges=edges,
        packages=len(nodes),
        local_edges=inbound.total(),
        depth=max(map(depth, nodes)),
        fan_in=max(inbound.values(), default=0),
        fan_out=max(map(len, edges.values())),
        shared=sorted(p for p, n in inbound.items() if n > 1),
    )


def census(build, probe):
    record = json.loads((build / "build.json").read_bytes())
    files = inventory(build / "source")
    check(record["files"] == files, "stale projection")
    stats = json.loads((probe / "inventory.json").read_bytes())
    pin = json.loads((probe / "contrasts.json").read_bytes())
    check(
        pin["source"] == record["source"]
        and digest(probe / "inventory.json") == pin["inventory"]
        and digest(probe / "routes.json") == pin["raw"],
        "trace identity",
    )
    check(set(stats) == {k for k in files if k.endswith(".go")}, "AST coverage")
    totals = defaultdict(Counter)
    homes = {}
    static = []
    for k in sorted(files):
        item = stats.get(k, {})
        n = (build / "source" / k).stat().st_size
        check(item.get("bytes", n) == n, k)
        kind = "production"
        if k.endswith("_test.go"):
            kind = "tests"
        elif k.startswith("network/wire/"):
            kind = "host"
        elif k.endswith(".json"):
            kind = "data"
        elif Path(k).name.startswith("LICENSE"):
            kind = "license"
        elif k.endswith(".md"):
            kind = "documentation"
        elif k.endswith("go.mod"):
            kind = "configuration"
        else:
            check(k.endswith(".go"), k)
            if k.startswith("network/") and not item.get("entries"):
                static.append(k)
        homes[k] = kind
        totals[kind].update(
            dict(item, files=1, bytes=n, path_chars=len(k), depth_sum=k.count("/"))
        )
    routes = json.loads((probe / "routes.json").read_bytes())
    groups = responsibilities()
    trace = defaultdict(set)
    peers = Counter()
    for samples in routes.values():
        for r in samples:
            cmd = r["command"]
            key = cmd["Service"] + "." + cmd["Op"]
            for v in r["visits"]:
                if v.startswith(">"):
                    peers[key + v] += 1
                    if v[1:] in groups:
                        trace[v[1:]].add(key)
                elif key in groups:
                    trace[key].add("network/" + v.split(":")[0])
    for op in groups:
        check(trace[op], op)
    return dict(
        projection=record["source"],
        roles=homes,
        inventory=totals,
        unentered=static,
        graph=graph(build),
        calls=peers,
        observed={k: sorted(v) for k, v in trace.items()},
    )


def measure(build, probe, out):
    plan = scope(coverage())
    arms = {a: census(build / a, probe / a) for a in ARMS}
    for a, r in arms.items():
        print(a, r["inventory"]["production"], r["unentered"])
    plan.update(
        identity="3.2B/network/1", arms=arms, responsibilities=responsibilities()
    )
    with out.open("xb") as f:
        f.write(json.dumps(plan).encode())


if __name__ == "__main__":
    measure(*(Path(x).absolute() for x in sys.argv[1:4]))
