"""Positive Review 3.0 — closed inventories, evidence attributions and substitution probes."""

import json
import subprocess
import sys
from pathlib import Path

from campaigns.archive import canonical, fingerprint, identity
from edition2.checkpoints import require
from edition2.inventory import census, compilers
from edition3.exports import ARMS, ROOT, SCALES, goenv, resources
from edition3.oracle import directory
from edition3.population import population
from edition3.qualification import inventory
from verification.test_profiles import BOUNDARIES

# Each entry covers the actual policy owner, not every consumer of the value.
# Owners are in scale order. Shared dispatchers and ports are reviewed separately.
DOMAINS = {
    "stock": "account list restock",
    "sales": "place pay ship cancel return report",
    "price": "place amend",
    "expiry": "schedule advance amend hold release",
    "outbox": "subscribe deliver retry",
    "packing": "route pack unpack ship",
    "support": "claim approve deny redeem",
    "regional": "budget countersign interpret",
    "supplier": "inspect recover",
    "inbound": "purchase authorize void receive grade invoice settle",
}
OWNER = {
    "conventional_go": "shop/shop shop/shop shop/fulfillment shop/fulfillment shop/outbox shop/manifest shop/support shop/governance shop/governance shop/inbound",
    "hexagonal": "core/service core/service core/fulfillment core/fulfillment core/outbox core/shipping core/care core/governance core/governance core/procurement",
    "clean": "usecase/orders entity/sale entity/sale usecase/operations entity/delivery entity/manifest entity/fund entity/network entity/inspection entity/inbound",
    "domain_driven": "warehouse/item sales/order sales/order commerce/operations notifications/dispatch dispatch/registry care/register care/controls returns/ledger procurement/order",
}
AUX = {
    "forms/inbound": "purchase and lot records",
    "memory/procurement": "atomic receipt adapter",
    "usecase/procurement": "purchase authorization",
    "commerce/procure": "cross-aggregate replenishment",
    "procurement/office": "bill and lot uniqueness",
    "core/messages": "typed port records",
    "commerce/messages": "commerce projection",
    "usecase/messages": "presentation values",
    "memory/store": "serial store adapter",
    "stream/input": "driving adapter",
    "adapter/boundaries": "gateway and presenter",
    "forms/shipping": "destination and parcel values",
    "forms/claims": "award values",
    "forms/network": "inspection and limit values",
    "tables/table": "exact market resolution",
    "tables/language": "interpreter catalog",
    "tables/currency": "denomination catalog",
    "commerce/desk": "order orchestration and projection",
    "commerce/prepare": "dispatch coordination",
    "commerce/support": "case coordination",
    "commerce/assurance": "settlement and inspection coordination",
    "memory/shipping": "allocation writes",
    "memory/network": "budget and inspection writes",
    "memory/care": "award writes",
    "adapter/directory": "region gateway",
    "adapter/currency": "currency gateway",
    "adapter/language": "language gateway",
    "usecase/routing": "manifest interactor",
    "usecase/care": "reserve and decide",
    "usecase/controls": "approval and recovery coordination",
}
EXT = {
    "conventional_go": {},
    "hexagonal": {"core": "forms", "memory": "forms tables"},
    "clean": {"entity": "forms", "usecase": "forms", "adapter": "tables"},
    "domain_driven": {"commerce": "dispatch forms tables", "dispatch": "forms"},
}
PROBE = {
    "conventional_go": """
func TestSeam(t *testing.T){
 apply:=routed(t)
 apply(Command{Op:"pack",ID:"one",Parcel:"p",Units:7})
 _,state:=apply(Command{Op:"report"})
 if state.Parcels["p"].Units!=7||state.Orders["one"].Units!=11{t.Fatal(state)}
}""",
    "hexagonal": """
import ("orders/internal/core";"orders/internal/forms")
type mirror struct{core.Store; recorded string}
func(p *mirror) View()core.State {s:=core.Empty();s.Orders["x"]=core.Order{Status:"paid"};return s}
func(p *mirror) Destination(a,b,c,d string)(forms.Address,bool){return forms.Address{Label:"boundary"},true}
func(p *mirror) Route(id string,a forms.Address){p.recorded=id+a.Label}
func TestSeam(t *testing.T){
 m:=&mirror{}
 code,_:=core.New(m).Handle(Command{Op:"route",ID:"x"})
 if code!="ok"||m.recorded!="xboundary"{t.Fatal(code,m)}
}""",
    "clean": """
import ("orders/internal/entity";"orders/internal/forms")
func TestSeam(t *testing.T){
 var m entity.Manifest
 m.Route("x",forms.Address{Area:"a",Label:"b"})
 if m.Ready("x",1)||m.Pack("x","r",2,1,false)!="capacity"||m.Pack("x","r",1,1,false)!="ok"||!m.Ready("x",1){t.Fatal("inner policy")}
}""",
    "domain_driven": """
import ("orders/internal/dispatch";"orders/internal/forms")
func TestSeam(t *testing.T){
 r:=dispatch.Open()
 for _,id:=range []string{"x","y"}{r.Assign(id,1,forms.Address{Label:"x",Area:"b"})}
 if r.Adjust("x","s",1,false)!="ok"||r.Adjust("y","s",1,false)!="duplicate"||r.Complete("y")||!r.Complete("x"){t.Fatal("invalid ownership")}
}""",
}


def roles(files):
    return {
        p: ("data", "vendored")
        if p.endswith(".json")
        else ("metadata", "vendored")
        if "/LICENSE-" in p
        else (
            "configuration"
            if p == "go.mod"
            else "documentation"
            if p == "README.md"
            else "testing"
            if p.endswith("_test.go")
            else "production",
            "authored",
        )
        for p in files
    }


def policies(level, arm):
    return {
        d: "internal/" + p + ".go"
        for d, p in list(zip(DOMAINS, OWNER[arm].split(), strict=True))[
            : [5, 6, 7, 10][level]
        ]
    }


def boundary(level, arm, topology):
    want = {k: set(v) for k, v in BOUNDARIES[arm].items()}
    if level:
        want.update(forms=set(), tables=set())
        changes = dict(EXT[arm])
        if arm == "conventional_go":
            changes = {"shop": "forms tables"}
        if arm == "domain_driven":
            if level >= 2:
                changes.update(commerce=changes["commerce"] + " care", care="forms")
            if level >= 3:
                changes.update(
                    commerce=changes["commerce"] + " returns procurement",
                    returns="forms",
                    procurement="forms",
                )
        for k, imports in changes.items():
            want.setdefault(k, set()).update(imports.split())
    observed = {p.removeprefix("internal/"): set() for p in topology["nodes"]}
    for a, b in topology["edges"]:
        observed[a.removeprefix("internal/")].add(b.removeprefix("internal/"))
    require(want == observed and not topology["cycles"], str((want, observed)))
    return {p: sorted(deps) for p, deps in observed.items()}


def review_file(path, owners, manifest):
    if path == "main.go":
        return ["serial input and output"]
    if path.endswith(".json"):
        require(path in manifest, "unapproved data")
        return ["directory/" + path.split("/")[-2]]
    if path.endswith("_test.go"):
        require(
            path
            in (
                "orders_test.go",
                "shipping_test.go",
                "support_test.go",
                "network_test.go",
                "procurement_test.go",
            ),
            "undesignated tests",
        )
        return ["contract tests"]
    if path in ("go.mod", "README.md"):
        return ["module pin" if path == "go.mod" else "developer guide"]
    if "/LICENSE-" in path:
        return ["attribution"]
    labels = [k for k, v in owners.items() if path == v]
    aux = AUX.get(path.removeprefix("internal/").removesuffix(".go"))
    if aux:
        labels.append(aux)
    require(labels, "unreviewed source " + path)
    return labels


def exercised(base, fixture, expected, arm, level):
    src = base / "source"
    probes = {"witness_test.go": (ROOT / "witness.go.txt").read_text(encoding="utf8")}
    if level:
        probes["seam_test.go"] = 'package main\nimport "testing"\n' + PROBE[arm]
    coverage = base / "coverage.txt"
    for k, data in probes.items():
        with (src / k).open("x", encoding="utf8") as f:
            f.write(data)
    try:
        p = subprocess.run(
            [
                "go",
                "test",
                "-count=1",
                "-coverpkg=./...",
                "-coverprofile",
                str(coverage),
                "-v",
                ".",
            ],
            cwd=src,
            env=dict(goenv(), EDITION3_FIXTURE=str(fixture)),
            capture_output=True,
            timeout=300,
        )
        require(
            not p.returncode
            and f"observed={expected}".encode() in p.stdout
            and (not level or b"PASS: TestSeam" in p.stdout),
            repr((p.stderr[:550], p.stdout[-950:])),
        )
    finally:
        for k in probes:
            (src / k).unlink()
    activity = {}
    for row in coverage.read_text().splitlines()[1:]:
        block, n, hits = row.split()
        key = block.split(":")[0].removeprefix("orders/")
        item = activity.setdefault(key, dict(total=0, hit=0))
        item["total"] += int(n)
        if int(hits):
            item["hit"] += int(n)
    return activity


def audit(cache, out, level, arm, fixture, info, programs):
    scale = SCALES[level]
    base = out / scale / arm
    src = base / "source"
    result = json.loads((base / "result.json").read_bytes())
    before = inventory(src)
    require(
        result["source"] == fingerprint(before) and result["tests"] == info,
        "prior evidence",
    )
    native = exercised(base, fixture, info["commands"], arm, level)
    require(before == inventory(src), "changed")
    owners = policies(level, arm)
    ops = sorted({op for d in owners for op in DOMAINS[d].split()})
    require(
        set(ops) == {k[:-3] for k in info["coverage"] if k.endswith("/ok")},
        "obligation coverage",
    )
    queries = [("main.go", file, 1) for file in owners.values()]
    metrics = census(src, roles(before), programs, ops, ops, queries)
    edges = boundary(level, arm, metrics["topology"])
    resources_expected = resources(cache, level)
    for path, data in resources_expected.items():
        require(identity(data) == before[path], "vendor drift")
    require(
        len(resources_expected)
        == sum(v["origin"] == "vendored" for v in metrics["files"].values()),
        "extra vendor",
    )
    for path, item in metrics["files"].items():
        item["responsibilities"] = review_file(path, owners, resources_expected)
        item["exercised"] = native.get(path)
        if item["role"] == "production" and item["analysis"]["Functions"]:
            require(native.get(path, {}).get("hit"), "unexercised logic " + path)
    require(
        info["groups"]["directory"] == sum(x.endswith(".json") for x in before),
        "lookup scope",
    )
    report = dict(
        schema="review/3",
        profile=arm,
        scale=scale,
        source=result["source"],
        evidence=fingerprint(result),
        inventory=metrics,
        dependencies=edges,
        trace={
            d: dict(
                primary=file,
                checks={
                    k: v
                    for k, v in info["coverage"].items()
                    if k.split("/")[0] in DOMAINS[d].split()
                },
            )
            for d, file in owners.items()
        },
    )
    (base / "review.json").write_bytes(canonical(report))
    print("review", scale, arm, len(before), len(ops), flush=True)
    return report


def inspect(cache, out):
    tools = out / "tools"
    tools.mkdir(exist_ok=True)
    compilers(tools)
    for level, scale in enumerate(SCALES):
        rows, info = population(level, directory(resources(cache, level)))
        fixture = out / (scale + ".jsonl")
        fixture.write_bytes(b"".join(canonical(r) + b"\n" for r in rows))
        for arm in ARMS:
            audit(cache, out, level, arm, fixture, info, tools)


if __name__ == "__main__":
    inspect(*[Path(x).resolve() for x in sys.argv[1:]])
