"""Public examples. Never use these as hidden performance assignments."""

from random import Random


def m(op, ID="r", **kwargs):
    return dict(Op=op, Service="merchant", ID=ID, **kwargs)


def w(op, ID="r", **kwargs):
    return dict(Op=op, Service="warehouse", ID=ID, **kwargs)


def stock(site="A"):
    return w("stock", Site=site, SKU="s")


def inspection():
    return [
        m("order", "order", SKU="s", Units=11, Amount=1000, Tax=120, Format=1),
        m("request", Ref="order", Units=3, Actor="buyer", Site="A", Format=1),
        m("return", Version=1),
        m("entitlement", "order"),
        m("label", "parcel", Ref="r", Actor="clerk"),
        m("collect"),
        m("tender", "parcel", Fault="lost"),
        m("tender", "parcel"),
        m("track", "parcel"),
        dict(Service="carrier", Op="deliver", ID="parcel"),
        m("track", "parcel"),
        m("shipment", "parcel"),
        m("collect"),
        w("site", "A", Units=20),
        m("collect", Fault="lost"),
        stock(),
        w("receipt"),
        w("restrict", "A", Kind="frozen"),
        m("collect"),
        stock(),
        m("confirm", Actor="clerk"),
        w("inspect", Kind="release", Actor="tech"),
        m("confirm", Actor="tech"),
        m("confirm", Actor="clerk"),
        m("return"),
        stock(),
    ]


def finance():
    return inspection() + [
        m("fund", "f", Amount=1000),
        m("refund", "tx", Ref="r", Actor="clerk"),
        m("refund", "tx", Ref="r", Actor="teller"),
        m("payout", "z", Amount=729, Actor="seller"),
        m("authorize", "tx", Actor="teller"),
        m("authorize", "tx", Actor="boss"),
        m("void", "tx", Actor="teller"),
        m("balance"),
        m("payment", "tx"),
        m("reconcile", "tx"),
        m("send", "tx", Fault="offline"),
        m("send", "tx", Fault="lost"),
        m("balance"),
        dict(Service="bank", Op="audit"),
        m("statement", "s1", Ref="tx", Amount=271, Actor="reader"),
        m("match", "s1", Actor="checker"),
        m("line", "s1"),
        m("close", Day=1),
        m("reconcile", "tx"),
        m("send", "tx"),
        m("payment", "tx", Version=1),
        m("match", "s1", Actor="checker"),
        m("correct", "s1", Actor="reader", Amount=272),
        m("correct", "s1", Actor="checker", Amount=272),
        m("line", "s1"),
        m("reverse", "tx", Actor="chief"),
        m("close", Day=1),
        m("book", Day=1),
        m("reverse", "tx", Actor="chief"),
        m("return"),
        m("payment", "tx"),
        m("amend", "a", Ref="tx", Day=1, Actor="chief", Amount=-9),
        m("amendment", "a"),
        m("close", Day=2),
        m("book", Day=2),
        m("book", Day=1),
        m("balance"),
        dict(Service="carrier", Op="audit"),
    ]


def warehouse():
    return [
        w("site", "A", Units=20),
        w("site", "B", Units=4),
        w("receive", "supply", Site="A", SKU="s", Units=10),
        w("reserve", "a", SKU="s", Site="A", Units=6),
        w("reservation", "a"),
        stock(),
        w("move", Site="A", Ref="B", SKU="s", Units=5),
        w("move", Site="A", Ref="B", SKU="s", Units=4),
        stock(),
        stock("B"),
        w("restrict", "A", Kind="frozen"),
        w("dispatch", "a"),
        w("cancel", "a"),
        w("restrict", "A", Kind="open"),
        w("reserve", "b", Site="A", SKU="s", Units=6),
        w("dispatch", "b"),
        stock(),
        w("reservation", "b"),
        w("cancel", "b"),
        w("move", Site="B", Ref="A", SKU="s", Units=4),
        stock(),
        stock("B"),
    ]


def histories(seeds=8):
    from .alternatives import alternatives

    yield from alternatives()
    from .counts import checks

    yield "count", checks()
    from .queueing import queue, deliveries

    yield "queue", queue()
    yield from deliveries()
    from .hire import hire

    yield "hire", hire()
    from .remedy import remedy

    yield "remedy", remedy()
    from .metering import metering

    yield "metering", metering()
    from .freight import freight

    yield "freight", freight()
    from .accounting import journals, linked

    yield "journals", journals()
    yield from linked()
    from .factory import manufacture, f
    from .repairs import d

    yield (
        "calendar",
        [
            d("advance", Day=365001),
            d("advance", Day=365000),
            d("advance", Day=0),
            f("advance", Day=365001),
        ],
    )
    yield "manufacture", manufacture()
    yield "waste", manufacture(2)
    from .repairs import repairs, intake

    yield "repairs", repairs()
    yield "aftercare", fulfillment() + intake("S~s")
    yield "fulfillment", fulfillment()
    yield (
        "recall",
        warehouse()
        + pricing()
        + [
            sale("allocate", "s"),
            sale("recall", "s", Actor="chief"),
            sale("cancel", "s", Fault="lost"),
            sale("cancel", "s"),
            sale("account", "c"),
            sale("pool", "p"),
            sale("quota", "d"),
            sale("sale", "s2", Ref="x", Actor="other"),
            sale("offer", "x", Version=1),
            stock(),
        ],
    )
    yield "financial", finance()
    yield "sourcing", sourcing()
    yield "payables", payables()
    yield "inventory", warehouse()
    yield (
        "payout",
        [
            m("fund", "f", Amount=500),
            m("payout", Amount=500, Actor="one"),
            m("void", Actor="one"),
            m("payout", "p", Amount=500, Actor="two"),
            m("authorize", "p", Actor="one"),
            m("send", "p"),
            m("statement", "sl", Ref="p", Amount=500, Actor="st"),
            m("close", Day=1),
            m("book", Day=1),
            m("reverse", "p", Actor="treasurer"),
            m("balance"),
        ],
    )
    for seed in range(seeds):
        rng = Random(320100 + seed)
        qty = rng.randint(4, 38)
        price = rng.randint(2 * qty, 1000000)
        tax = rng.randint(0, price)
        seq = [
            m("order", "order", SKU="s", Units=qty, Amount=price, Tax=tax),
            w("site", "A", Units=qty),
        ]
        while qty:
            units = rng.randint(1, qty)
            k = str(qty)
            req = m("request", k, Ref="order", Site="A", Units=units, Actor="a")
            seq.extend(
                [
                    req,
                    dict(req),
                    dict(req, Units=units + 1),
                    m("collect", k, Fault=rng.choice(["lost", "offline", ""])),
                    m("collect", k),
                    w("inspect", k, Actor="b", Kind=rng.choice(["release", "scrap"])),
                    m("confirm", k, Actor="c"),
                    m("return", k),
                    stock(),
                    m("entitlement", "order"),
                ]
            )
            qty -= units
        yield "allocation-" + str(seed), seq
    yield (
        "edge",
        [
            m("x"),
            w("x"),
            w("dock"),
            m("fund", Amount=-1),
            m("order", SKU="s", Units=10001, Amount=12),
            m("order", SKU="s", Units=10000, Amount=1),
            m("request", Ref="r", Site="A", Actor="a", Units=1),
            m("request", Ref="r", Site="A", Actor="a", Units=10000),
            m("return", Version=1),
            m("order", "big", SKU="s", Units=10000, Amount=10**10, Tax=1000000),
            m("request", "all", Ref="big", Actor="a", Site="A", Units=10000),
            m("return", "all"),
        ],
    )


def s(op, ID="v", **rest):
    return dict(Service="supply", Op=op, ID=ID, **rest)


def sourcing():
    return [
        w("site", "A", Units=100),
        s("supplier", Amount=5000, Day=5, Kind="domestic"),
        s("supplier", "x", Amount=5000, Day=7, Kind="import"),
        s("terms", "f", Ref="v", SKU="s", Amount=100, Units=2, Tax=1250, Day=10),
        s("terms", "f2", Ref="x", SKU="s", Amount=150, Units=1, Tax=0, Day=10),
        s("agreement", "f"),
        s("plan", "p", Site="A", SKU="s", Units=3, Amount=20),
        s("survey", "p", Fault="lost"),
        s("forecast", "p"),
        s("survey", "p"),
        s("forecast", "p"),
        s("solicit", "t", Ref="p", Units=10, Actor="buyer", Day=2),
        s("rank", "t"),
        s("bid", "b", Ref="t", Key="f", Amount=99, Day=5),
        s("bid", "c", Ref="t", Key="f2", Amount=113, Day=4),
        s("rank", "t"),
        s("suspend"),
        s("rank", "t"),
        s("reinstate"),
        s("rank", "t"),
        s("award", "po", Ref="t", Actor="boss"),
        s("advance", Day=3),
        s("award", "po", Ref="t", Actor="buyer"),
        s("award", "po", Ref="t", Actor="boss"),
        s("partner"),
        s("tender", "t"),
        s("revise", Day=2, Amount=1000),
        s("revise", Day=2, Amount=4000),
        s("rescind", "f"),
        s("agreement", "f"),
        s("slot", "d", Site="A", Day=4, Units=10),
        s("book", "a", Ref="po", Key="d", Units=3),
        s("book", "b", Ref="po", Key="d", Units=7),
        s("terminate", "po", Actor="boss"),
        s("window", "d"),
        s("purchase", "po"),
        s("arrive", "a", Actor="staff"),
        s("advance", Day=4),
        s("arrive", "a", Actor="staff"),
        s("accept", "a", Actor="staff"),
        s("accept", "a", Actor="qa"),
        s("putaway", "a", Fault="lost"),
        stock(),
        s("putaway", "a"),
        s("inbound", "a"),
        s("quality"),
        s("purchase", "po"),
        s("advance", Day=7),
        s("arrive", "b", Actor="staff"),
        s("accept", "b", Actor="qa"),
        s("putaway", "b"),
        stock(),
        s("inbound", "b"),
        s("quality"),
        s("purchase", "po"),
    ]


def payables():
    seq = sourcing() + [m("fund", "capital", Amount=2000)]
    for k, g, tax in (("a", 334, 37), ("b", 780, 87)):
        seq += [
            s("invoice", k, Ref=k, Amount=g + 1, Tax=tax, Actor="supplier"),
            s("bill", k),
            s("aging"),
            s("resolve", k, Amount=g, Tax=tax, Actor="match"),
            s("approve", k, Actor="staff"),
            s("approve", k, Actor="controller"),
            s("remit", k, Fault="lost"),
            s("bill", k),
            m("balance"),
            s("remit", k),
            s("clear", k),
            m("authorize", "P:" + k, Actor="manager"),
            m("send", "P:" + k),
            m("payment", "P:" + k),
            s("clear", k),
            s("bill", k),
            s("purchase", "po"),
            s("partner"),
        ]
    return seq + [m("balance"), s("aging"), s("advance", Day=99), s("partner")]


def sale(op, ID="i", **kw):
    return dict(Service="sales", Op=op, ID=ID, **kw)


def pricing():
    return [
        sale("customer", "c", Amount=5000, Kind="USD", Day=5),
        sale("rate", "fx", Kind="USD", Amount=12500),
        sale("tariff", "z", SKU="s", Kind="USD", Units=1, Amount=109, Day=40),
        sale("tariff", "a", SKU="s", Kind="USD", Units=2, Amount=109, Day=50),
        sale("deal", "d", Ref="c", SKU="s", Units=5, Amount=105, Day=40),
        sale("promotion", "p", SKU="s", Kind="USD", Amount=50, Tax=1000, Day=20),
        sale(
            "quote", "q", Ref="c", Site="A", Key="p", SKU="s", Units=3, Tax=1200, Day=20
        ),
        sale(
            "quote", "x", Ref="c", Site="A", Key="p", SKU="s", Units=4, Tax=1200, Day=20
        ),
        sale("offer", "q"),
        sale("retire", "a"),
        sale("sale", "s", Ref="q", Actor="seller"),
        sale("sale", "s2", Ref="x", Actor="second"),
        sale("progress", "s"),
        sale("quota", "d"),
        sale("pool", "p"),
        sale("limit", "c", Amount=10),
        sale("account", "c"),
    ]


def fulfillment():
    seq = payables() + pricing()
    seq += [
        sale("allocate", "s", Fault="lost"),
        stock(),
        sale("allocate", "s"),
        sale("pick", "s", Actor="seller"),
        sale("pick", "s", Actor="clerk"),
        sale("ship", "s", Fault="lost"),
        stock(),
        sale("ship", "s"),
        sale("route", "s", Fault="lost"),
        sale("route", "s"),
        sale("prove", "s"),
        dict(Service="carrier", Op="deliver", ID="S~s"),
        sale("prove", "s"),
        sale("export", "s", Fault="lost"),
        sale("export", "s"),
        m("entitlement", "S~s"),
        sale("bill", Ref="s", Actor="clerk"),
        sale("bill", Ref="s", Actor="auditor"),
        sale("progress", "s"),
        sale("receivable"),
        sale("age", "c"),
        sale("clock", Day=8),
        sale("chase", "case", Ref="i", Actor="clerk", Day=10),
        sale("review", "case"),
        sale("clock", Day=11),
        sale("review", "case"),
        sale("collection", "case"),
        sale("account", "c"),
        sale("statement", "old", Ref="c"),
        sale("deposit", "pay", Ref="c", Amount=900, Actor="counter"),
        sale("rate", "new", Kind="USD", Amount=15000),
        sale("apply", "part", Ref="i", Key="pay", Units=101, Actor="finance"),
        sale("allocation", "part"),
        sale("receivable"),
        sale("history", "old"),
        sale("apply", "rest", Ref="i", Key="pay", Units=216, Actor="finance"),
        sale("receipt", "pay"),
        sale("receivable"),
        sale("account", "c"),
        sale("age", "c"),
        sale("release", "c"),
        m("request", "return", Ref="S~s", Actor="customer", Site="A", Units=2),
        m("collect", "return"),
        w("inspect", "return", Kind="scrap", Actor="worker"),
        m("confirm", "return", Actor="foreman"),
        m("return", "return"),
        stock(),
    ]
    return seq
