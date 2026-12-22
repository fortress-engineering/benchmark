"""Architectural scale 3.1. Keep functional witnesses independent of filing choices."""

import json
import subprocess
from collections import Counter, defaultdict
from graphlib import TopologicalSorter
from pathlib import Path

from campaigns.archive import canonical, fingerprint
from edition2.checkpoints import require
from edition2.inventory import census, compilers
from edition3.exports import ARMS, SCALES
from edition3.qualification import inventory
from edition3.review import DOMAINS, policies, roles
from edition31.oracle import GROUPS

# Primary rule locations. The full file ledger covers collaborators and adapters.
OWNERS = {
    "conventional_go": "warranty credit offers bank allocation warehouse transfer picking rma forecast access contracts fabrication remittance export audit",
    "hexagonal": "warranty credit credit collection postings stockroom transfers picking returns planning authority sourcing workshop treasury export treasury",
    "clean": "exchange credit credit payments payments inventory transfers picking returns replenishment authority contracts assembly batches export office",
    "domain_driven": "warranty/register receivables/credit receivables/credit receivables/book receivables/allocation spares/network spares/transfer spares/pick spares/returns spares/replenishment mandates/register sourcing/contract spares/workshop treasury/register treasury/queue commerce/enterprise",
}
PREFIX = dict(zip(ARMS, ["shop/", "core/", "entity/", ""], strict=True))

# Explicit provider => consumer witnesses, each in one successful history in order.
LINKS = [
    "stock:list sales:place, sales:place expiry:schedule, sales:ship service:warrant, sales:pay outbox:deliver",
    "sales:pay packing:route, sales:ship quotation:offer, credit:terms quotation:offer, credit:terms treasury:deposit, quotation:bill receivables:match, treasury:deposit receivables:match",
    "sales:ship support:claim, warehousing:inbound distribution:move, warehousing:inbound spares:pick, service:validate spares:pick, spares:dispatch returns:rma, warehousing:depot demand:policy",
    "demand:forecast supply:source, mandates:grant supply:award, mandates:grant fabrication:plan, warehousing:inbound fabrication:startjob, treasury:statement clearing:attach, mandates:grant clearing:certify, clearing:certify transmission:enqueue, mandates:grant transmission:lease, transmission:ack consolidation:audit",
]


def mapping(i, a):
    old = policies(i, a)
    domains = {d: DOMAINS[d] for d in old}
    primary = old.copy()
    for d, p in zip((d for g in GROUPS for d in g), OWNERS[a].split(), strict=True):
        if any(d in g for g in GROUPS[: i + 1]):
            primary[d] = "internal/" + PREFIX[a] + p + ".go"
    for g in GROUPS[: i + 1]:
        domains.update(g)
    return {
        d: dict(owner=primary[d], operations=ops.split()) for d, ops in domains.items()
    }


def specification(i, rows, tests):
    require(fingerprint(rows) == tests["oracle"], "wrong corpus")
    index = mapping(i, ARMS[0])
    groups = {k: v["operations"] for k, v in index.items()}
    ops = {op for commands in groups.values() for op in commands}
    pairs = Counter()
    post = defaultdict(set)
    transitions = defaultdict(set)
    errors = {}
    links = {}
    targets = [
        tuple(edge.split()) for line in LINKS[: i + 1] for edge in line.split(",")
    ]
    for n, (commands, results) in enumerate(rows):
        before = {}
        seen = {}
        for j, (cmd, r) in enumerate(zip(commands, results, strict=True)):
            op = cmd.get("Op", "")
            code = r["Code"]
            pairs[op + "/" + code] += 1
            state = r["State"]
            if code == "ok":
                for field, value in state.items():
                    if before.get(field) == value:
                        continue
                    post[op].add(field)
                    if type(value) is dict:
                        for k, row in value.items():
                            if type(row) is dict:
                                prior = (before.get(field) or {}).get(k, {})
                                for label, end in row.items():
                                    if (
                                        label in ("Status", "State", "Phase")
                                        or type(end) is bool
                                    ) and prior.get(label) != end:
                                        transitions[field + "." + label].add(
                                            (prior.get(label), end)
                                        )
                for src, dst in targets:
                    prev = src.split(":")[1]
                    if op == dst.split(":")[1] and prev in seen:
                        links.setdefault(src + " " + dst, [n, seen[prev], j])
                seen.setdefault(op, j)
            elif op in ops:
                errors.setdefault(op + "/" + code, [n, j])
            before = state
    require(
        dict(pairs) == tests["coverage"]
        and {x[:-3] for x in pairs if x.endswith("/ok")} == ops,
        "obligation drift",
    )
    require(
        len(links) == len(targets),
        str(set(" ".join(t) for t in targets) - links.keys()),
    )
    workflows = {}
    for label, n in tests["controls"].items():
        seq, result = rows[n]
        require(all(r["Code"] == "ok" for r in result), "workflow failure")
        workflows[label] = sorted(
            {d for c in seq for d, v in groups.items() if c["Op"] in v}
        )
        require(len(workflows[label]) >= 2, "isolated control")
    return dict(
        schema="specification/3.1",
        operations=sorted(ops),
        groups=groups,
        errors=errors,
        writes={k: sorted(v) for k, v in post.items()},
        relations=sorted(set().union(*post.values())),
        transitions={k: sorted(v, key=canonical) for k, v in transitions.items()},
        links=links,
        workflows=workflows,
        boundaries=["JSON stream", "durable HTTP journal"]
        + (["destination directory"] if i else [])
        + (
            ["regional language and currency directories", "simulated bank export"]
            if i == 3
            else []
        ),
    )


def growth(specs):
    def vector(x):
        return [
            len(x[k])
            for k in (
                "operations",
                "groups",
                "relations",
                "errors",
                "links",
                "workflows",
            )
        ] + [sum(map(len, x["transitions"].values()))]

    require(len(specs) == 4, "scale count")
    for x, y in zip(specs, specs[1:]):
        require(
            set(x["operations"]) < set(y["operations"])
            and all(a < b for a, b in zip(vector(x), vector(y), strict=True)),
            "scale plateau",
        )
    return list(map(vector, specs))


def instruments(folder):
    folder.mkdir(parents=True, exist_ok=True)
    compilers(folder)
    subprocess.run(
        [
            "go",
            "build",
            "-o",
            str(folder / "facts.exe"),
            str(Path(__file__).with_name("facts.go")),
        ],
        check=True,
    )
    return folder


def graph_metrics(graph, arm):
    require(not graph["cycles"], "dependency cycle")
    imports = {k: set() for k in graph["nodes"]}
    for u, v in graph["edges"]:
        imports[u].add(v)
    depth = {}
    for k in TopologicalSorter(imports).static_order():
        depth[k] = max([depth[t] + 1 for t in imports[k]] or [0])
    require(depth["."] == max(depth.values()), "detached root")
    reached = {"."}
    for k in reversed(list(depth)):
        if k in reached:
            reached.update(imports[k])
    require(reached == imports.keys(), "unreachable package")
    allowed = {
        "conventional_go": {".": "shop trade", "shop": "forms tables trade"},
        "hexagonal": {
            ".": "core stream memory trade",
            "core": "forms trade",
            "stream": "core",
            "memory": "core forms trade tables",
        },
        "clean": {
            ".": "adapter usecase trade",
            "usecase": "entity forms trade",
            "entity": "forms trade",
            "adapter": "entity usecase tables",
        },
        "domain_driven": {
            ".": "commerce trade",
            "commerce": "care dispatch forms mandates notifications procurement receivables returns sales sourcing spares tables trade treasury warehouse warranty",
            "care": "forms",
            "dispatch": "forms",
            "procurement": "forms",
            "returns": "forms",
        },
    }[arm]
    for k, deps in imports.items():
        require(
            {x.removeprefix("internal/") for x in deps}
            <= set(allowed.get(k.removeprefix("internal/"), "").split()),
            str((arm, k, deps)),
        )
    return dict(
        longest=max(depth.values()), fanout=max(map(len, imports.values())), paths=depth
    )


def review(base, spec, programs, ledger):
    check = json.loads((base / "result.json").read_bytes())
    src = base / "source"
    files = inventory(src)
    require(check["source"] == fingerprint(files), "source binding")
    a = check["arm"]
    s = check["scale"]
    i = SCALES.index(s)
    trace = mapping(i, a)
    manifest = roles(files)
    prod = sorted(
        k for k, (r, o) in manifest.items() if r == "production" and o == "authored"
    )
    require(
        set(prod) <= ledger[a].keys() and (i < 3 or ledger[a].keys() == set(prod)),
        "file review scope",
    )
    facts = json.loads(
        subprocess.check_output(
            [programs / "facts.exe"], input=canonical(prod), cwd=src
        )
    )
    require(
        sorted(facts) == prod and not any(f["Generated"] for f in facts.values()),
        "generated",
    )
    inv = census(
        src,
        manifest,
        programs,
        spec["operations"],
        spec["operations"],
        [("main.go", v["owner"], 1) for v in trace.values()],
    )
    index = inv["files"]
    stats = Counter()
    for k, d in index.items():
        if k not in prod:
            d["responsibilities"] = [d["role"]]
            continue
        why = ledger[a][k]
        require(why.strip() and d["sha256"] == files[k], "unreviewed")
        d["responsibilities"] = [x for x, v in trace.items() if v["owner"] == k] or [
            why
        ]
        d["justification"] = why
        d["facts"] = f = facts[k]
        d["blocks"] = hits = check["activity"].get(k, dict(hit=0, total=0))
        analysis = d["analysis"]
        require(
            hits["hit"] or (not analysis["Functions"] and f["Types"]),
            str((s, a, k, "inactive")),
        )
        stats.update(
            production_files=1,
            logical=analysis["Logical"],
            functions=len(analysis["Functions"]),
            types=len(f["Types"] or []),
            interfaces=len(f["Interfaces"] or []),
            struct_fields=f["StateFields"],
            covered=hits["hit"],
            coverable=hits["total"],
            production_path_chars=len(k),
        )
    for domain, row in trace.items():
        require(
            row["owner"] in prod and check["activity"][row["owner"]]["hit"] > 0, domain
        )
        row["dispatch"] = {
            op: sorted(k for k, f in facts.items() if op in (f["Operations"] or []))
            for op in row["operations"]
        }
        require(all(row["dispatch"].values()), domain)
    return dict(
        schema="review/3.1",
        scale=s,
        profile=a,
        source=check["source"],
        inventory=inv,
        trace=trace,
        statistics=dict(stats),
        graph=graph_metrics(inv["topology"], a),
        evidence=fingerprint(check),
    )
