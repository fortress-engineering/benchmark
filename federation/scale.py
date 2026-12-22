"""Witness group scope from public projections and omission interventions."""

from pathlib import Path
from collections import defaultdict
from commerce.build import check
from commerce.scale import responsibilities as inherited
from campaigns.archive import canonical, fingerprint
from .oracle import Group
from .histories import steps, finance
from .closing import reporting
from .distribution import border
from .attendance import work
from .financing import financing
from .registry_cases import records
from .utilities import utilities
from .timing import hazards
from .properties import population, check_properties
from .incidents import continuity
from .delivery import delivery


def portfolio():
    for name, script in finance():
        yield name, steps(script)
    yield from reporting()
    yield from border()
    yield from work()
    yield from financing()
    yield from records()
    yield from utilities()
    yield from continuity()
    yield from delivery()


def owners():
    result = {}
    for group in (
        Path(__file__)
        .with_name("responsibilities.txt")
        .read_text()
        .strip()
        .split("\n\n")
    ):
        service, *rules = group.splitlines()
        for line in rules:
            name, *ops = line.split()
            for op in ops:
                label = f"{service}.{op}"
                check(label not in result, label)
                result[label] = service + "." + name
    return result


# Each path maps a model record collection to a public read and zero-based field.
STATES = {
    "metering": "meters:instrument:3 readings:reading:3 windows:period:3",
    "grid": "rounds:round:5 bids:award:4 lines:line:7 bills:payable:2",
    "outage": "sites:facility:5 incidents:event:3",
    "cover": "policies:policy:5 claims:claim:3",
    "project": "jobs:project:5 tasks:activity:4 changes:variation:3",
    "assets": "assets:register:5 parts:part:4 adjustments:assessment:4",
    "filing": "senders:sender:3 returns:filing:4 items:item:5",
    "disclosure": "vaults:inventory:3 docs:document:5 holds:restriction:2 requests:access:6",
    "factor": "lines:facility:6 loans:loan:9",
    "control": "statements:statement:5 cases:case:3 proofs:proof:4 periods:register:5",
    "roster": "people:worker:4 skills:credential:3 leaves:absence:3 shifts:duty:5",
    "payroll": "staff:profile:3 runs:summary:3 contributions:source:8 payments:payment:3",
    "customs": "agents:identity:3 docs:declaration:3 goods:item:4 deliveries:delivery:2",
    "transit": "batches:batch:5 rights:authority:4 shipments:shipment:6",
    "charter": "firms:firm:2 units:unit:3 permits:permit:5",
    "treasury": "pockets:position:3 facilities:route:4 wires:wire:7",
    "recognition": "books:owner:3 contracts:origin:5 lines:line:5 cuts:period:1 entries:movement:4 proposals:offer:4",
    "consolidation": "members:affiliation:5 packs:pack:3",
}


def state_reads(g):
    for name, views in STATES.items():
        for view in views.split():
            collection, op, field = view.split(":")
            for i, item in getattr(g.services[name], collection).items():
                yield (name, op, i), int(field), item.status


def label(c):
    return c["Service"] + "." + c["Op"]


def outputs(seq):
    g = Group()
    return [g.execute(c) for c in seq]


def probes():
    seen = set()
    for name, seq in portfolio():
        prior = {}
        model = Group()
        augmented = []
        witnesses = {}
        for j, c in enumerate(seq):
            model.execute(c)
            reads = []
            for key, col, status in state_reads(model):
                old = prior.get(key, "-")
                if status == old:
                    continue
                prior[key] = status
                service, op, i = key
                tag = f"{service}.{op}/{old}>{status}"
                if tag in seen:
                    continue
                seen.add(tag)
                query = dict(Service=service, Op=op, ID=i)
                witnesses[tag] = dict(
                    source=name, index=j, id=i, column=col, before=len(augmented)
                )
                reads.append((tag, query))
                augmented.append(query)
            augmented.append(c)
            for tag, query in reads:
                witnesses[tag]["after"] = len(augmented)
                augmented.append(query)
        if witnesses:
            yield "status-" + name, augmented, witnesses


def interventions():
    """One successful writer omitted at a time. Preserve each first and later changed outcome."""
    extra = owners()
    index = inherited() | extra
    observed = set()
    direct = set()
    for name, seq in portfolio():
        baseline = outputs(seq)
        for j, (cmd, r) in enumerate(zip(seq, baseline, strict=True)):
            if label(cmd) not in extra or r != {"Code": "ok", "Rows": None}:
                continue
            edited = seq[:j] + seq[j + 1 :]
            actual = outputs(edited)
            changed = [
                k for k in range(j + 1, len(seq)) if baseline[k] != actual[k - 1]
            ]
            effects = {}
            for k in changed:
                target = index.get(label(seq[k]))
                source = index[label(cmd)]
                if target is None or target == source:
                    continue
                edge = source + ">" + target
                if edge in observed and (edge in direct or k != changed[0]):
                    continue
                observed.add(edge)
                if k == changed[0]:
                    direct.add(edge)
                effects[edge] = dict(base=name, omitted=j, first=changed[0], endpoint=k)
            if effects:
                end = max(x["endpoint"] for x in effects.values())
                yield f"without-{name}-{j}", edited[:end], effects


def delegations():
    """Perturb the unit immediately before first successful remote authorization per operation.

    Replay after reinstatement. Keep these correlated policy probes apart
    from ordinary repairs. Assert no receipt leaks on any denied request.
    """
    covered = set()
    for name, seq in portfolio():
        model = Group()
        requests = []
        checks = {}
        for cmd in seq:
            before = model.services["charter"].receipts
            model.execute(cmd)
            after = model.services["charter"].receipts
            additions = after.keys() - before.keys()
            if not additions or label(cmd) in covered:
                requests.append(cmd)
                continue
            check(len(additions) == 1, name)
            service, key = next(iter(additions))
            check(cmd["Service"] == service, cmd)
            _, site, actor, _, amount = after[service, key].identity
            branch = model.services["charter"].units[site]
            request = {k: v for k, v in cmd.items() if k != "Fault"}
            observation = dict(Service="charter", Op="receipt", ID=key, Key=service)

            def unit(op, **args):
                return dict(Service="charter", Op=op, ID=site, **args)

            def challenge(first, last, error):
                checks[len(requests) + 1] = error
                requests.extend([first, request, observation, last])

            challenge(unit("halt"), unit("resume"), "conflict")
            challenge(
                unit("appoint", Actor=actor),
                unit("appoint", Actor=branch.boss),
                "separation",
            )
            if amount > 1:
                challenge(
                    unit("cap", Amount=amount - 1),
                    unit("cap", Amount=branch.cap),
                    "ceiling",
                )
            requests.append(cmd)
            covered.add(label(cmd))
        if checks:
            yield "mandate-" + name, requests, checks


def experiments():
    yield from portfolio()
    yield from population()
    for name, seq, _ in hazards():
        yield name, seq
    for name, seq, _ in delegations():
        yield name, seq
    for name, seq, _ in probes():
        yield name, seq
    for name, seq, _ in interventions():
        yield name, seq


def verify(records):
    check_properties(records)
    registry = owners()
    outcomes = defaultdict(dict)
    recovery = {}
    transitions = {}
    links = defaultdict(list)
    cases = dict(experiments())
    check(cases.keys() == records.keys(), "history set")
    for name, (seq, replies) in records.items():
        check(seq == cases[name] and replies == outputs(seq), name)
    for name, seq in portfolio():
        rejected = {}
        for j, (c, r) in enumerate(zip(seq, records[name][1], strict=True)):
            op = label(c)
            if op not in registry:
                continue
            outcomes[op].setdefault(r["Code"], [name, j])
            key = canonical(
                {k: v for k, v in c.items() if k not in ("Fault", "Cut", "Format")}
            )
            if r["Code"] != "ok":
                rejected.setdefault(key, {})[r["Code"]] = j
            else:
                for error, prior in rejected.pop(key, {}).items():
                    recovery.setdefault(op + "/" + error, [name, prior, j])

    for name, _, proof in probes():
        for tag, event in proof.items():
            for field, wanted in zip(
                ("before", "after"), tag.split("/")[1].split(">"), strict=True
            ):
                response = records[name][1][event[field]]
                if wanted == "-":
                    check(response["Code"] == "missing", tag)
                else:
                    check(
                        response["Rows"][event["id"]].split(":")[event["column"]]
                        == wanted,
                        tag,
                    )
            transitions[tag] = dict(case=name, **event)
    for name, _, effects in interventions():
        for pair, proof in effects.items():
            j = proof["endpoint"]
            check(records[name][1][j - 1] != records[proof["base"]][1][j], pair)
            links[pair].append(dict(case=name, **proof))
    # A lost response plus a surviving external receipt witnesses the internal
    # signature operation. Count it separately from a public sign attempt.
    commands, replies = records["migration"]
    submit = commands.index(
        dict(Service="treasury", Op="approve", ID="W", Fault="lost")
    )
    receipt = commands.index(
        dict(Service="charter", Op="receipt", ID="W", Key="treasury")
    )
    check(
        submit < receipt
        and replies[submit]["Code"] == "deferred"
        and replies[receipt]["Rows"] == {"W": "send:X:pay:release:200:1"},
        "signature proof",
    )
    outcomes["charter.sign"]["nested"] = ["migration", submit, receipt]
    premature = {}
    for name, _, checks in hazards():
        seq, rows = records[name]
        for j, (cmd, error) in checks.items():
            check(seq[j] == cmd and rows[j] == dict(Code=error, Rows=None), (name, j))
            k = next(
                k
                for k in range(j + 1, len(seq))
                if seq[k] == cmd and rows[k] == dict(Code="ok", Rows=None)
            )
            premature.setdefault(label(cmd) + "/" + error, []).append([name, j, k])
    policy = {}
    for name, _, checks in delegations():
        seq, rows = records[name]
        for j, error in checks.items():
            check(
                [v["Code"] for v in rows[j - 1 : j + 3]]
                == ["ok", error, "missing", "ok"],
                (name, j, error, rows[j - 1 : j + 3]),
            )
            op = label(seq[j])
            end = next(
                k
                for k in range(j + 1, len(seq))
                if seq[k] == seq[j] and rows[k]["Code"] == "ok"
            )
            policy[op + "/" + error] = [name, j, end]
    missing = [op for op in registry if not {"ok", "nested"}.intersection(outcomes[op])]
    return dict(
        coverage=outcomes,
        missing=missing,
        recovery=recovery,
        policy=policy,
        premature=premature,
        transitions=transitions,
        links=links,
        observed=dict(
            R=len(
                {
                    registry[k]
                    for k, v in outcomes.items()
                    if {"ok", "nested"}.intersection(v)
                }
            ),
            T=len(transitions),
            L=len(links),
            H=len(recovery),
        ),
        direct=sum(
            any(x["endpoint"] == x["first"] for x in proof) for proof in links.values()
        ),
        truth=fingerprint(records),
    )
