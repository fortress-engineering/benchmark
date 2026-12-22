"""Scale evidence. Never use source inventory to decide product scope."""

from pathlib import Path
import sys
import json
from .build import ROOT, check
from .model import Model
from .cases import histories
from .effects import CUTS, effects
from campaigns.archive import canonical, fingerprint


def responsibilities():
    result = {}
    for section in (ROOT / "responsibilities.txt").read_text().strip().split("\n\n"):
        service, *lines = section.splitlines()
        for text in lines:
            name, *ops = text.split()
            for op in ops:
                key = service + "." + op
                check(key not in result, key)
                result[key] = service + "." + name
    return result


# Model record path and independent external observation (zero-based column).
VIEWS = {
    "merchant": "returns:return:5 transfers:payment:4 labels:shipment:2 lines:line:2",
    "warehouse": "receipts:receipt:4 reservations:reservation:3",
    "supply": "supply.vendors:partner:1 supply.frames:agreement:6 supply.tenders:tender:4 supply.awards:purchase:6 supply.goods:inbound:5 supply.bills:bill:4",
    "sales": "trade.customers:account:3 trade.offers:offer:14 trade.sales:progress:2 trade.invoices:receivable:8 trade.chases:collection:4",
    "service": "depot.device:device:5 depot.recall:bulletin:3 depot.ticket:case:6 depot.part:component:4 depot.claim:claim:3",
    "plant": "plant.recipes:revision:4 plant.jobs:sheet:5 plant.slips:input:5",
    "ledger": "ledger.journal:status:3 ledger.lines:detail:3",
    "fleet": "fleet.run:trip:5 fleet.load:cargo:4",
    "subscription": "billing.orders:contract:3 billing.bill:invoice:10 billing.review:decision:3",
    "assurance": "assurance.incidents:case:4 assurance.holds:custody:3 assurance.notices:noticeview:5 assurance.grants:grant:2",
    "rental": "rental.assets:asset:3 rental.orders:booking:6 rental.jobs:maintenance:5",
    "count": "count.sheets:sheet:5 count.bins:tally:2",
    "scheduler": "scheduler.runs:progress:2 scheduler.jobs:job:3 scheduler.leases:lease:5",
}


def projections(model):
    for service, views in VIEWS.items():
        for view in views.split():
            path, op, index = view.split(":")
            x = model
            for attr in path.split("."):
                x = getattr(x, attr)
            for k in x:
                cmd = dict(Service=service, Op=op, ID=k)
                result = model.execute(cmd)
                check(result["Code"] == "ok", cmd)
                status = result["Rows"][k].split(":")[int(index)]
                check(status.isalpha(), (cmd, status))
                yield (service, op, k), status, cmd


def transitions(base):
    selected = {}
    for name, seq in base.items():
        if name.startswith(("worker-", "allocation-", "link-")):
            continue
        model = Model()
        prior = {}
        augmented = []
        for i, c in enumerate(seq):
            model.execute(c)
            picked = []
            for key, state, cmd in projections(model):
                old = prior.get(key)
                if old == state:
                    continue
                prior[key] = state
                service, op, k = key
                label = f"{service}.{op}/{old or '-'}>{state}"
                if label not in selected:
                    picked.append((label, k, cmd))
                    selected[label] = [name, i, None, k, len(augmented)]
                    augmented.append(cmd)
            augmented.append(c)
            for label, k, cmd in picked:
                selected[label][2] = len(augmented)
                augmented.append(cmd)
        if len(augmented) > len(seq):
            yield name, augmented, selected


def portfolio():
    base = dict(histories())
    yield from base.items()
    yield from effects(base)
    for name, commands, _ in transitions(base):
        yield "status-" + name, commands


def recovery(rows):
    # Same business payload after an observed rejection. Ignore injected
    # transport controls only. Include read retries in raw labels.
    witnesses = {}
    for name, seq, replies in rows:
        refused = {}
        for i, (c, reply) in enumerate(zip(seq, replies, strict=True)):
            key = canonical(
                {k: v for k, v in c.items() if k not in ("Fault", "Format", "Cut")}
            )
            if reply["Code"] != "ok":
                refused.setdefault(key, {})[reply["Code"]] = i
            elif key in refused:
                for error, j in refused.pop(key).items():
                    witnesses.setdefault(
                        c.get("Service", "orders") + "." + c["Op"] + "/" + error,
                        [name, j, i],
                    )
    return witnesses


def assess(legacy, truth, out):
    owners = responsibilities()
    history = {}
    # Historical inputs are read under their original names only.
    for n, alias in [("small", "small"), ("enterprise", "moderate")]:
        spec = json.loads((legacy / (n + "-spec.json")).read_bytes())
        h = recovery(
            (i, *json.loads(x))
            for i, x in enumerate((legacy / (n + ".jsonl")).read_bytes().splitlines())
        )
        history[alias] = dict(
            R=len(spec["groups"]),
            L=len(spec["links"]),
            T=sum(map(len, spec["transitions"].values())),
            H=len(h),
        )
    records = json.loads(truth.read_bytes())
    base = dict(histories())
    check(len(records) == len(list(portfolio())), "history count")
    decisions = {}
    for name, seq in base.items():
        steps, replies = records[name]
        check(seq == steps, name)
        for i, (cmd, res) in enumerate(zip(steps, replies, strict=True)):
            k = cmd["Service"] + "." + cmd["Op"]
            if k in owners:
                decisions.setdefault(k, {}).setdefault(res["Code"], [name, i])
    for label, writer in (
        ("warehouse.dock", "merchant.collect"),
        ("warehouse.adjust", "count.post"),
    ):
        name, j = decisions[writer]["ok"]
        steps, replies = records[name]
        op = "receipt" if label.endswith("dock") else "adjustment"
        key = steps[j]["ID"]
        read = next(
            i
            for i, c in enumerate(steps[:j])
            if c["Service"] == "warehouse"
            and c["Op"] == op
            and c["ID"] == key
            and replies[i]["Code"] == "ok"
        )
        decisions[label]["nested"] = [name, read, j]
    check(
        set(decisions) == set(owners)
        and all("ok" in tests or "nested" in tests for tests in decisions.values()),
        "spec coverage",
    )
    for name, augmented, witness in transitions(base):
        check(records["status-" + name][0] == augmented, "status history")
    for label, (name, i, j, k, prior) in witness.items():
        service, details = label.split(".")
        op, status = details.split("/")
        index = next(
            int(s.split(":")[2])
            for s in VIEWS[service].split()
            if s.split(":")[1] == op
        )
        before = records["status-" + name][1][prior]
        old = status.split(">")[0]
        if old == "-":
            check(before["Code"] == "missing", (label, before))
        else:
            check(before["Rows"][k].split(":")[index] == old, (label, before))
        result = records["status-" + name][1][j]
        check(result["Rows"][k].split(":")[index] == status.split(">")[1], label)
    links = {}
    first_effects = {}
    for case, pairs in CUTS.items():
        seq, obs = records[case]
        for i, j in pairs:
            label = f"cut-{case}-{i}-{j}"
            altered, actual = records[label]
            check(
                altered == seq[:i] + seq[i + 1 : j + 1]
                and obs[i]["Code"] == "ok"
                and actual[-1] != obs[j],
                label,
            )
            u, v = [owners[c["Service"] + "." + c["Op"]] for c in (seq[i], seq[j])]
            if u != v:
                changed = next(
                    n for n in range(i + 1, j + 1) if obs[n] != actual[n - 1]
                )
                c = seq[changed]
                first_owner = owners.get(c["Service"] + "." + c["Op"])
                if first_owner and first_owner != u:
                    first_effects.setdefault(u + ">" + first_owner, []).append(
                        [label, changed]
                    )
                links.setdefault(u + ">" + v, []).append(
                    dict(name=label, first=changed, endpoint=j)
                )
    repairs = recovery((name, *records[name]) for name in base)
    new = dict(
        R=len(set(owners.values())), L=len(links), T=len(witness), H=len(repairs)
    )
    old = history["moderate"]
    combined = {k: v + old[k] for k, v in new.items()}
    # Conservative stress test. Exclude inherited source obligations from
    # the numerator, omit read and deferred retries and keep only edges
    # whose target is itself the first changed public observation.
    stress = dict(
        new,
        L=sum(
            any(t["first"] == t["endpoint"] for t in rows) for rows in links.values()
        ),
        H=sum(
            not label.endswith("/deferred") and records[n][1][j]["Rows"] is None
            for label, (n, _, j) in repairs.items()
        ),
    )
    margins = {
        str(m): {k: stress[k] >= m * v for k, v in old.items()} for m in (1.25, 1.5, 2)
    }
    check(all(margins["1.5"].values()), margins)
    result = dict(
        schema="commercial-scope/1",
        history=history,
        additional=new,
        composed=combined,
        stress=stress,
        margins=margins,
        owners=owners,
        witnesses=decisions,
        transitions=witness,
        links=links,
        first_observed=first_effects,
        recovery=repairs,
        truth=fingerprint(records),
    )
    with out.open("xb") as f:
        f.write(canonical(result))
    print(history, new, combined, stress, margins)


if __name__ == "__main__":
    assess(*(Path(v).absolute() for v in sys.argv[1:4]))
