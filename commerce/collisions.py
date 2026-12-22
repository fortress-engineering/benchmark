"""Cut-point exploration and competing writers for optional authorities.
Each restarted worker must match an admissible history in both models.
"""

from .model import Model
from .audit import Audit
from .recovery import require, CUT
from .cases import s, w, m, sale, stock, pricing, sourcing, payables, fulfillment
from .repairs import d, fixture, repairs
from .factory import f, manufacture, planned
from .accounting import g, journals, chart


def history(seq):
    a, b = Model(), Audit()
    result = []
    for cmd in seq:
        left, right = a.execute(cmd), b.execute(cmd)
        require(left == right, (cmd, left, right))
        result.append(left)
    return result


def before(seq, target):
    prior = []
    for i, c in enumerate(seq):
        if (
            c["Op"] == target["Op"]
            and c["Service"] == target["Service"]
            and c["ID"] == target["ID"]
        ):
            prior.append(i)
            if c.get("Fault") == "lost":
                return seq[:i]
    if not prior:
        raise ValueError(target)
    return seq[: prior[0]]


def failure(t, seq, target, reads, at):
    prefix = before(seq, target)
    wanted = history(prefix + [target])[-1]
    require(wanted == {"Code": "ok", "Rows": None}, (target, wanted))
    t.run(prefix, history(prefix))
    t.crash(target, at)
    observed = list(prefix)
    if at == "after":
        observed.append(target)
    elif at != "contact":
        # Local write discarded after independent commit. Lost replies
        # model this state even when a peer operation was read-only.
        observed.append(dict(target, Fault="lost"))
        require(history(observed)[-1]["Code"] == "deferred", target)
    probe = reads + [target] + reads
    t.run(probe, history(observed + probe)[len(observed) :])
    final = history(prefix + [target] + reads)[-len(reads) :]
    require(history(observed + probe)[-len(reads) :] == final, "retry did not converge")


def threats():
    from .counts import checks, c

    yield checks(), c("post"), [c("sheet"), stock(), w("adjustment", "s")]
    from .queueing import queue, z

    yield (
        queue(),
        z("deliver", "l1", Actor="a"),
        [m("balance"), z("job", "one"), dict(Service="bank", Op="audit")],
    )
    from .hire import hire, rent

    for op in ("reserve", "commission"):
        yield hire(), rent(op), [stock(), rent("asset"), w("reservation", "L~unit")]
    for action in (rent("secure", "repair"), rent("install", "repair", Actor="tech")):
        yield (
            hire(),
            action,
            [stock(), rent("maintenance", "repair"), w("reservation", "L~P~repair")],
        )
    yield hire(), rent("settle", "j"), [m("balance"), rent("performance")]
    from .remedy import q, remedy

    for op in ("isolate", "dispose"):
        yield (
            remedy(),
            q(op, "h"),
            [stock(), q("custody", "h"), w("reservation", "Q~h")],
        )
    yield (
        remedy(),
        q("issue", "g"),
        [m("balance"), m("payment", "Q~g"), q("grant", "g")],
    )
    from .metering import metering, u

    yield metering(), u("export", "i"), [m("balance"), u("invoice", "i")]
    from .freight import freight, h

    for op in ("reserve", "load", "receive"):
        yield (
            freight(),
            h(op, "c"),
            [stock("A"), stock("B"), h("cargo", "c"), w("reservation", "W~c")],
        )
    inventory = stock()
    yield (
        sourcing(),
        s("putaway", "a"),
        [s("inbound", "a"), inventory, s("purchase", "po")],
    )
    yield (
        payables(),
        s("remit", "a"),
        [m("balance"), m("payment", "P:a"), s("bill", "a")],
    )
    yield (
        fulfillment(),
        sale("allocate", "s"),
        [inventory, w("reservation", "S~s"), sale("progress", "s")],
    )
    yield (
        fulfillment(),
        sale("ship", "s"),
        [inventory, w("reservation", "S~s"), sale("progress", "s")],
    )
    yield (
        fulfillment(),
        sale("route", "s"),
        [dict(Service="carrier", Op="audit"), sale("progress", "s")],
    )
    yield (
        fulfillment(),
        sale("export", "s"),
        [m("entitlement", "S~s"), sale("progress", "s")],
    )
    yield repairs(), d("reserve", "filter"), [inventory, d("component", "filter")]
    yield (
        repairs(),
        d("install", "filter", Actor="mechanic"),
        [inventory, d("component", "filter")],
    )
    yield repairs(), d("release"), [dict(Service="carrier", Op="audit"), d("case")]
    yield manufacture(), f("store"), [inventory, f("quality"), f("trace", "lot")]
    yield (
        manufacture(),
        f("secure", "q"),
        [w("stock", Site="A", SKU="w"), f("input", "q")],
    )
    yield (
        manufacture(),
        f("consume", "q"),
        [w("stock", Site="A", SKU="w"), f("input", "q")],
    )
    yield journals(), g("attach", Ref="j", Kind="build"), [g("source"), f("entry", "j")]


def writers(t, prefix, commands, reads, order):
    t.run(prefix, history(prefix))
    allowed = {}
    for indices in ((0, 1), (1, 0)):
        if order != "race" and (order == "AB") != (indices[0] == 0):
            continue
        sample = prefix + [commands[i] for i in indices] + reads
        results = history(sample)[len(prefix) :]
        pair = tuple(results[i]["Code"] for i in indices)
        require(
            pair not in allowed or allowed[pair] == results[2:], "ambiguous harness"
        )
        allowed[pair] = results[2:]
    t.events.append(
        dict(
            alternatives=[
                dict(codes=c, probes=reads, expected=x) for c, x in allowed.items()
            ]
        )
    )
    codes = t.compete(commands, order, [list(p) for p in allowed])
    t.run(reads, allowed[tuple(codes)])


def contests():
    from .counts import countable, c

    yield (
        "stale",
        countable(),
        [c("post"), w("reserve", "urgent", Site="A", SKU="s", Units=18)],
        [stock(), c("sheet"), w("adjustment", "s")],
    )
    from .queueing import queue, z

    yield (
        "leases",
        before(queue(), z("claim", "l1")),
        [
            z("claim", "a1", Ref="one", Actor="a"),
            z("claim", "b1", Ref="one", Actor="b"),
        ],
        [z("job", "one"), z("progress")],
    )
    yield (
        "repair-stock",
        fixture() + [w("reserve", "prior", Site="A", SKU="s", Units=1)] + pricing(),
        [d("reserve", "filter"), sale("allocate", "s")],
        [stock(), d("component", "filter"), sale("progress", "s")],
    )
    yield (
        "supply-cash",
        before(payables(), s("remit", "a")),
        [s("remit", "a"), m("payout", "others", Amount=1900, Actor="owner")],
        [m("balance"), m("payment", "P:a"), s("bill", "a")],
    )
    yield (
        "assembly",
        planned() + [w("receive", "in", Site="A", SKU="w", Units=205)],
        [f("secure", "p"), w("reserve", "urgent", Site="A", SKU="w", Units=6)],
        [w("stock", Site="A", SKU="w"), f("input", "p")],
    )
    yield (
        "posting",
        chart()
        + [
            g("line", "l", Ref="j", Key="cash", Amount=500),
            g("line", "p", Ref="j", Key="fees", Amount=-500),
            g("submit", Actor="staff"),
        ],
        [g("approve", Actor="finance"), g("void", Actor="staff")],
        [g("trial", "asset"), g("status")],
    )


def scenarios():
    for seq, target, reads in threats():
        for cut in CUT:
            yield (
                target["Service"] + "-" + target["Op"] + "-" + cut,
                failure,
                (seq, target, reads, cut),
            )
    for name, prefix, pair, reads in contests():
        for order in ("AB", "BA", "race"):
            yield name + "-" + order, writers, (prefix, pair, reads, order)
