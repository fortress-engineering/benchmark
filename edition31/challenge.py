"""Additional independent review cases. Preserve literal expected codes and state assertions."""

import json
from random import Random

from edition2.checkpoints import require
from edition31.oracle import LEVEL, Network, trace


def wire(x):
    return json.dumps(x, sort_keys=True, separators=(",", ":")).encode()


def work(op, key="", **kw):
    return {"Op": op, "Work": dict(kw, Key=key)}


def adv(n):
    return {"Op": "advance", "Day": n}


def retail():
    return [
        dict(Op="list", SKU="X", Price=1),
        dict(Op="account", Customer="A", Active=True),
        dict(Op="restock", SKU="X", Units=100),
        dict(Op="place", SKU="X", Customer="A", ID="a", Units=10),
        dict(Op="pay", ID="a"),
        dict(Op="ship", ID="a"),
    ]


def audit_cases(level, tables, positive):
    examples = []

    def run(level, tag, seq, codes=None, repeat=1):
        states = trace(level, tables, seq)
        if codes:
            require([s["Code"] for s in states] == codes.split(), tag)
        examples.append((tag, seq))
        return states[-1]["State"]

    def precedence(level):
        # Multi-field invalid alternatives at each successful transition and again after success.
        # Keep state unchanged between alternatives. Include changed key reuse and exact duplicates.
        rng = Random(20012)
        seen = set()
        for title, seq in positive(level):
            probe = []
            m = Network(level, tables)
            for cmd in seq:
                op = cmd["Op"]
                if op not in LEVEL:
                    probe.append(cmd)
                    require(m.observe(cmd)["Code"] == "ok", "review prefix")
                    continue
                args = cmd["Work"]
                for phase in [0, 1]:
                    if phase:
                        probe.append(cmd)
                        require(m.observe(cmd)["Code"] == "ok", "review prefix")
                    if (op, phase) in seen:
                        continue
                    seen.add((op, phase))
                    fields = list(args)
                    tested = set()
                    for i in range(23):
                        d = dict(args)
                        for f in (
                            rng.sample(fields, rng.randint(1, len(fields))) if i else []
                        ):
                            v = d[f]
                            d[f] = (
                                not v
                                if type(v) is bool
                                else rng.choice([0, -(10**9), 10**9, -1, 365001])
                                if type(v) is int
                                else rng.choice(
                                    ["", "absent", " ", "N", "a", args["Key"]]
                                )
                            )
                        x = {"Op": op, "Work": d}
                        if wire(x) in tested:
                            continue
                        tested.add(wire(x))
                        saved = m.data
                        code = m.observe(x)["Code"]
                        m.data = saved
                        if code != "ok":
                            probe.append(x)
            if len(probe) > len(seq):
                run(level, "multi-" + title, probe)
        require(
            seen == {(op, p) for op, n in LEVEL.items() if n <= level for p in [0, 1]},
            "review checkpoint",
        )

    def custom(level):
        w = work
        rootseq = retail()

        def ok(n):
            return "ok " * n

        seq = rootseq + [
            w("warrant", "Z", ID="a", Actor="cc", Units=10, Day=3),
            adv(3),
            w("validate", "Z", Actor="cc"),
            w("validate", "Z", Actor="CC"),
            w("withdraw", "Z"),
            w("warrant", "z", ID="a", Actor=" ", Units=10, Day=365000),
            w("validate", "z", Actor="cc"),
            adv(365000),
            w("replace", "z", Units=10),
            w("withdraw", "z"),
        ]
        st = run(level, "inclusive", seq, ok(8) + "forbidden " + ok(6) + "conflict")
        require(
            st["Warranties"]["Z"]["Status"] == "void"
            and st["Warranties"]["z"]["Status"] == "replaced",
            "review checkpoint",
        )
        if level < 1:
            return
        start = rootseq + [
            w("terms", Currency="GBP", Customer="A", Limit=20, Day=1, Rate=2500),
            w("rate", Currency="GBP", Rate=50),
        ]
        seq = start
        for k in ["one", "two"]:
            seq += [
                w("offer", k, ID="a", Customer="A", Amount=7, Rate=5000),
                w("bill", k),
            ]
        seq += [w("rate", Currency="GBP", Rate=150)]
        for k in ["one", "two"]:
            seq += [w("deposit", k, Customer="A", Amount=4)]
        seq += [
            w("match", "z", Ref="one", From="one", Amount=1),
            w("match", "a", Ref="one", From="two", Amount=2),
            w("match", "b", Ref="two", From="one", Amount=2),
            w("unmatch", "z"),
            w("unmatch", "b"),
            w("unmatch", "z"),
            w("unmatch", "a"),
            w("unmatch", "z"),
            w("unmatch", "z"),
        ]
        st = run(
            level, "fx-reversal", seq, ok(18) + "sequence ok sequence ok ok conflict"
        )
        require(
            st["Offers"]["one"]["Net"] == 3
            and st["Offers"]["one"]["Tax"] == 1
            and st["Invoices"]["one"]["Open"] == 4
            and st["Receipts"]["one"]["Free"] == 4,
            "review checkpoint",
        )
        require(
            st["Allocations"]["z"]["Debt"] == 0 and st["Allocations"]["z"]["Cash"] == 1,
            "review checkpoint",
        )
        require(
            st["Journal"][0]["Tax"] == -1
            and st["Journal"][0]["Income"] == -1
            and st["Journal"][0]["Debtors"] == 2,
            "review checkpoint",
        )
        if level < 2:
            return
        stock = rootseq + [w("depot", "N", Limit=10), w("depot", "S", Limit=10)]
        bins = ["😀", "é", "e\u0301"]
        for idx, b in enumerate(bins):
            stock.append(
                w(
                    "inbound",
                    b,
                    To="N",
                    Ref="L",
                    SKU="X",
                    Units=3,
                    Day=32,
                    Amount=idx + 1,
                )
            )
        seq = stock + [
            w("warrant", "W", ID="a", Actor="cc", Units=7, Day=1),
            w("validate", "W", Actor="dd"),
            w("pick", "P", Ref="W", From="N"),
            w("replace", "W", Units=7),
            w("dispatch", "P"),
            adv(30),
            w("rma", "R", Ref="P"),
            w("count", bins[0], Units=4, Actor="a"),
            w("receiveback", "R"),
            w("count", bins[0], Units=3, Actor="a"),
            w("receiveback", "R"),
            w("count", bins[0], Units=0, Actor="a"),
            w("dispose", "R"),
            w("dispose", "R", Active=True),
            w("move", "M", Ref=bins[1], To="S", Units=3),
            w("recall", "r", Ref="L"),
            w("pause", "S", Active=True),
            adv(32),
            w("arrive", "M", Ref="child"),
        ]
        st = run(
            level, "fefo-rma", seq, ok(19) + "capacity ok ok ok capacity " + ok(6), 2
        )
        require(
            st["Picks"]["P"]["Value"] == 16
            and st["Recalls"]["r"] == {"Batch": "L", "Units": 3, "Picks": ["P"]}
            and st["Bins"]["child"]["Blocked"],
            "review checkpoint",
        )
        if level < 3:
            return

        def grant(job, who, site="N"):
            return w(
                "grant",
                job + who + site,
                From=site,
                Actor="boss",
                Role="admin",
                To=who,
                Ref=job,
                Day=30,
            )

        base = rootseq + [
            w("depot", "N", Limit=100),
            w("depot", "S", Limit=100),
            grant("planner", "p"),
            grant("foreman", "f"),
            grant("auditor", "d"),
            grant("auditor", "d", "S"),
        ]

        def comp(k, sku, ref):
            return w(
                "component", k, SKU=sku, Ref=ref, Role="engineer", Actor="e", Units=1
            )

        def make(k, sku, n):
            return [
                w("plan", k, SKU=sku, Actor="p", From="N", Units=n),
                w("startjob", k, Actor="f"),
                w("complete", k, Actor="f", Ref=k, Day=20, Amount=1),
            ]

        seq = (
            base
            + [
                dict(Op="list", SKU="Y", Price=2),
                dict(Op="list", SKU="Z", Price=3),
                comp("a", "Y", "Z"),
                comp("b", "X", "Y"),
                comp("c", "Z", "X"),
                w(
                    "inbound",
                    "root",
                    SKU="Z",
                    Ref="lot",
                    Amount=3,
                    To="N",
                    Day=20,
                    Units=8,
                ),
                w(
                    "inbound",
                    "peer",
                    SKU="Z",
                    Ref="lot",
                    Amount=1,
                    To="S",
                    Day=20,
                    Units=4,
                ),
            ]
            + make("A", "Y", 6)
            + make("B", "X", 4)
            + [
                w("move", "M", Ref="B", To="S", Units=2),
                w("arrive", "M", Ref="C"),
                w("warrant", "W", ID="a", Actor="cc", Units=2, Day=1),
                w("validate", "W", Actor="dd"),
                w("pick", "P", Ref="W", From="S"),
                w("replace", "W", Units=2),
                w("dispatch", "P"),
                w("tracebatch", "T", Ref="root"),
                w("audit", "one", Actor="d", From="N"),
                w("audit", "two", Actor="d", From="S"),
            ]
        )
        st = run(level, "trace-chain", seq, ok(16) + "cycle " + ok(18), 3)
        require(
            st["Traces"]["T"]
            == {"Bins": ["A", "B", "C", "root"], "Picks": ["P"], "Origin": "root"}
            and not st["Bins"]["peer"]["Blocked"],
            "review checkpoint",
        )
        require(
            st["Snapshots"]["one"]["Stock"] == 24
            and st["Snapshots"]["two"]["Stock"] == 4,
            "review checkpoint",
        )
        seq = base + [
            grant("broker", "a"),
            grant("cashier", "c"),
            w("terms", Currency="USD", Customer="A", Day=1, Limit=50),
            w("delegate", "b", Ref="brokeraN", Actor="a", To="b", Day=10),
            w("delegate", "z", Ref="b", Actor="b", To="z", Day=10),
            w("delegate", "xx", Ref="z", Actor="z", To="a", Day=8),
        ]
        for key in ["1", "2"]:
            seq += [
                w("deposit", key, Customer="A", Amount=1),
                w("statement", key, Ref=key, Amount=1),
                w("batch", key, Actor="c", From="N"),
                w("attach", key, Actor="c", Ref=key),
                w("certify", key, Actor="d", Amount=1),
                w("enqueue", key, Actor="z", Ref=key),
                w("lease", key, Actor="z"),
            ]
        seq += [
            w("ack", "1", Version=1, Actor="z", Ref="r"),
            w("ack", "2", Version=1, Actor="z", Ref="r"),
            w("rescind", "b", Actor="a"),
            w("ack", "2", Version=1, Actor="z", Ref="r2"),
            adv(2),
            w("reap", "2", Actor="a"),
            adv(3),
            w("lease", "2", Actor="a"),
            w("ack", "2", Version=2, Actor="a", Ref="r2"),
            w("audit", "T", Actor="d", From="N"),
        ]
        st = run(
            level,
            "lease-owner",
            seq,
            ok(17) + "conflict " + ok(15) + "duplicate ok forbidden " + ok(6),
            2,
        )
        require(
            st["Snapshots"]["T"]["Exported"] == 2
            and st["Snapshots"]["T"]["Pending"] == 0,
            "review checkpoint",
        )
        seq = base + [
            grant("buyer", "b"),
            grant("cashier", "c"),
            w("terms", Currency="USD", Customer="A", Day=1, Limit=50),
            w("offer", "x", ID="a", Amount=20, Customer="A"),
            w("bill", "x"),
            w("vendor", "v", Limit=50, Day=1, Role="admin", Actor="boss"),
            w("policy", "p", From="N", SKU="X", Units=1, Limit=10),
            w("forecast", "p", Day=2),
        ]

        def src(k, v, price):
            return w("source", k, Actor="p", Ref="p", From="v", Version=v, Amount=price)

        seq += [
            src("K", 1, 5),
            src("K2", 1, 1),
            w("award", "K", Actor="b"),
            w("vendor", "v", Limit=49, Day=1, Role="admin", Actor="boss"),
            w("forecast", "p", Day=1),
            src("K2", 2, 1),
            w("award", "K2", Actor="b"),
            w("tender", "K", Actor="b", Ref="ext"),
            w("audit", "N", Actor="d", From="N"),
            w("audit", "S", Actor="d", From="S"),
            w("blacklist", "v", Actor="boss", Role="admin", Active=True),
            w("award", "K2", Actor="b"),
            w("pause", "N", Active=True),
            w("unload", "K", Actor="d", Ref="bin", Day=2),
            w("pause", "N"),
            w("unload", "K", Actor="d", Ref="bin", Day=2),
            w("blacklist", "v", Actor="boss", Role="admin"),
            w("award", "K2", Actor="b"),
            w("tender", "K2", Actor="b", Ref="ext"),
            w("tender", "K2", Actor="b", Ref="ext2"),
            w("unload", "K2", Actor="d", Ref="bin2", Day=2),
            w("reconcile", "K", Actor="c", Amount=50, From="wire"),
            w("reconcile", "K2", Actor="c", Amount=10, From="wire"),
            w("reconcile", "K2", Actor="c", Amount=10, From="wire2"),
            w("audit", "end", Actor="d", From="N"),
        ]
        st = run(
            level,
            "cross-site",
            seq,
            ok(21)
            + "capacity ok capacity ok ok capacity ok ok ok ok conflict ok conflict ok ok ok ok duplicate ok ok ok duplicate ok ok",
        )
        require(
            [st["Snapshots"][k]["Debt"] for k in ["N", "S", "end"]] == [20] * 3,
            "review checkpoint",
        )
        require(
            [st["Snapshots"][k]["Committed"] for k in ["N", "S", "end"]] == [50, 0, 0],
            "review checkpoint",
        )
        require(
            [st["Snapshots"][k]["Stock"] for k in ["N", "S", "end"]] == [0, 0, 60],
            "review checkpoint",
        )

    custom(level)
    precedence(level)
    return examples
