"""Independent obligations and cross-domain histories, deterministic and replayable."""

from collections import Counter
from random import Random

from campaigns.archive import fingerprint
from edition2.checkpoints import require
from edition3.population import PACK, PAY, RETURN, ROUTE, SHIP
from edition3.population import population as legacy
from edition31.challenge import audit_cases
from edition31.oracle import LEVEL, Network, trace
from evaluation.scenarios import base


def work(op, key="", **args):
    return dict(Op=op, Work=dict(Key=key, **args))


def day(n):
    return dict(Op="advance", Day=n)


def retail(level):
    return base() + [PAY] + ([ROUTE, PACK] if level else []) + [SHIP]


def warranty(n=5):
    return [
        work("warrant", "W", ID="a", Units=n, Day=7, Actor="staff"),
        work("validate", "W", Actor="agent"),
    ]


def payment():
    return [
        work("terms", Customer="A", Currency="EUR", Limit=5000, Rate=2500, Day=2),
        work("rate", Currency="EUR", Rate=104),
        work("offer", "bill1", ID="a", Customer="A", Day=5, Amount=251, Rate=1000),
        work("rate", Currency="EUR", Rate=121),
        work("bill", "bill1"),
        work("deposit", "cash", Amount=200, Customer="A"),
        work("statement", "line", Ref="cash", Amount=242),
        work("match", "one", Ref="bill1", From="cash", Amount=99),
        work("match", "two", Ref="bill1", From="cash", Amount=100),
    ]


def service_stock():
    return [
        work("depot", "N", Limit=100),
        work("depot", "S", Limit=7),
        work("inbound", "2", Ref="LotB", To="N", SKU="X", Units=2, Amount=30, Day=10),
        work("inbound", "1", Ref="LotA", To="N", SKU="X", Units=1, Amount=20, Day=10),
        work("inbound", "0", Ref="LotB", To="N", SKU="X", Units=8, Amount=10, Day=30),
    ]


def staff():
    return [
        work(
            "grant", job, From="N", To=job, Ref=job, Day=90, Actor="admin", Role="admin"
        )
        for job in ["planner", "buyer", "auditor", "foreman", "cashier", "broker"]
    ]


def schedule():
    return [
        dict(Op="list", SKU="Kit", Price=990),
        dict(Op="list", SKU="Bolt", Price=2),
        work(
            "component",
            "screw",
            SKU="Kit",
            Ref="Bolt",
            Units=2,
            Actor="e",
            Role="engineer",
        ),
        work(
            "component",
            "panel",
            SKU="Kit",
            Ref="X",
            Units=1,
            Actor="e",
            Role="engineer",
        ),
        work(
            "inbound",
            "bolt-bin",
            SKU="Bolt",
            Units=10,
            Ref="components",
            To="N",
            Amount=3,
            Day=25,
        ),
    ]


def reorder():
    return [
        work("policy", "north", From="N", SKU="X", Units=15, Limit=20),
        work("forecast", "north", Day=2),
        work("vendor", "v", Limit=90, Day=1, Role="admin", Actor="owner"),
        work(
            "source", "po", Ref="north", From="v", Version=1, Amount=10, Actor="planner"
        ),
    ]


def clearing():
    return [
        work("batch", "b", From="N", Actor="cashier"),
        work("attach", "b", Ref="line", Actor="cashier"),
        work("detach", "b", Ref="line", Actor="cashier"),
        work("attach", "b", Ref="line", Actor="cashier"),
        work("certify", "b", Amount=242, Actor="auditor"),
        work("enqueue", "out", Ref="b", Actor="broker"),
    ]


def logistics():
    return [
        work("pick", "p", Ref="W", From="N"),
        work("replace", "W", Units=5),
        work("dispatch", "p"),
        work("rma", "r", Ref="p"),
        work("receiveback", "r"),
        work("dispose", "r", Active=True),
    ]


def audit(key):
    return work("audit", key, From="N", Actor="auditor")


def positive(level):
    root = retail(level)
    yield "warranty", root + warranty() + [day(10), work("replace", "W", Units=5)]
    yield "withdrawal", root + warranty() + [RETURN, work("withdraw", "W")]
    if level < 1:
        return
    yield (
        "billing",
        root
        + payment()
        + [
            work("unmatch", "two"),
            work("unmatch", "one"),
            work("dispute", "bill1", Active=True),
            work("dispute", "bill1"),
            day(3),
            work("chase", "bill1"),
            day(4),
            work("chase", "bill1"),
            work("forgive", "bill1", Role="manager", Actor="head"),
            work("closebooks", Day=5),
        ],
    )
    yield (
        "suspension",
        root
        + payment()[:3]
        + [work("suspend", Customer="A", Active=True), work("revoke", "bill1")],
    )
    if level < 2:
        return
    start = root + service_stock()
    yield (
        "aftercare",
        start
        + warranty()
        + [work("pick", "try", Ref="W", From="N"), work("releasepick", "try")]
        + logistics()
        + [work("recall", "r", Ref="LotB")],
    )
    yield (
        "mobility",
        start
        + [
            work("move", "y", Ref="1", To="S", Units=1),
            work("divert", "y"),
            work("move", "x", Ref="0", To="S", Units=5),
            work("pause", "S", Active=True),
            work("arrive", "x", Ref="3"),
            work("isolate", "3", Active=True),
            work("count", "3", Units=4, Actor="i"),
        ],
    )
    yield (
        "forecast",
        start
        + warranty()
        + logistics()[:3]
        + [
            work("policy", "north", From="N", SKU="X", Units=15, Limit=20),
            work("forecast", "north", Day=2),
        ],
    )
    if level < 3:
        return
    company = start + staff()
    yield (
        "delegation",
        company
        + [
            work(
                "delegate",
                "backup",
                Ref="planner",
                Actor="planner",
                To="planner2",
                Day=5,
            ),
            work("rescind", "backup", Actor="planner"),
        ],
    )
    yield (
        "buy",
        company
        + reorder()
        + [
            work("award", "po", Actor="buyer"),
            audit("due"),
            work("tender", "po", Ref="ext", Actor="buyer"),
            day(2),
            work("unload", "po", Ref="arrived", Actor="auditor", Day=9),
            work("reconcile", "po", Actor="cashier", Amount=90, From="wire"),
            audit("settled"),
        ],
    )
    yield (
        "cancel-buy",
        company
        + reorder()
        + [
            work("abandon", "po", Actor="planner"),
            work("blacklist", "v", Actor="admin", Role="admin", Active=True),
        ],
    )
    yield (
        "make",
        company
        + schedule()
        + [
            work("plan", "j", From="N", SKU="Kit", Units=4, Actor="planner", Day=2),
            work("removecomponent", "panel", Actor="e", Role="engineer"),
            day(2),
            work("startjob", "j", Actor="foreman"),
            audit("in-progress"),
            work("complete", "j", Ref="out", Actor="foreman", Amount=3, Day=10),
            work("move", "truck", Ref="out", To="S", Units=3),
            work("arrive", "truck", Ref="south"),
            work("tracebatch", "t", Ref="1"),
            audit("finish"),
        ],
    )
    yield (
        "abort",
        company
        + schedule()
        + [
            work("plan", "j", From="N", SKU="Kit", Units=4, Actor="planner"),
            work("abortjob", "j", Actor="planner"),
        ],
    )
    lease = work("lease", "out", Actor="broker")
    yield (
        "integration",
        company
        + payment()
        + clearing()
        + [
            lease,
            day(2),
            work("reap", "out", Actor="broker"),
            day(3),
            lease,
            work("nack", "out", Actor="broker", Version=2),
            day(5),
            lease,
            work("nack", "out", Actor="broker", Version=3),
            audit("blocked"),
            work("replay", "out", Actor="auditor"),
            lease,
            work("ack", "out", Actor="broker", Version=4, Ref="remote"),
            audit("paid"),
        ],
    )


def edge(level):
    root = retail(level)
    yield (
        root
        + warranty(11)
        + [
            work("warrant", "other", ID="a", Day=9, Units=1, Actor="a"),
            RETURN,
            work("replace", "W", Units=11),
            work("withdraw", "W"),
        ]
    )
    yield root + warranty()[:1] + [day(8), warranty()[1], work("withdraw", "W")]
    if level < 1:
        return
    yield (
        root
        + payment()
        + [
            work("unmatch", "one"),
            work("dispute", "bill1", Active=True),
            work("closebooks", Day=1),
            work("match", "new", Ref="bill1", From="cash", Amount=1),
            work("dispute", "bill1"),
            work("closebooks", Day=1),
            work("unmatch", "two"),
            day(1),
            work("unmatch", "two"),
        ]
    )
    yield root + payment()[:3] + [RETURN, work("bill", "bill1")]
    yield (
        root
        + payment()
        + [
            day(3),
            work("offer", "other", ID="a", Customer="A", Day=5, Amount=100),
            work("bill", "other"),
            work("chase", "bill1"),
            work("chase", "bill1"),
            work("forgive", "bill1", Role="manager", Actor="head"),
        ]
    )
    if level < 2:
        return
    start = root + service_stock()
    yield (
        start
        + warranty(11)
        + [
            work("isolate", "0", Active=True),
            work("pick", "u", From="N", Ref="W"),
            work("isolate", "0"),
            work("pick", "u", From="N", Ref="W"),
            day(10),
            work("replace", "W", Units=11),
            work("dispatch", "u"),
            work("releasepick", "u"),
        ]
    )
    yield start + [
        work("move", "x", Ref="0", To="S", Units=7),
        work("move", "y", Ref="1", To="S", Units=1),
        work("count", "0", Units=97, Actor="a"),
        work("divert", "x"),
        day(30),
        work("arrive", "x", Ref="new"),
        work("move", "z", Ref="new", To="N", Units=1),
    ]
    yield (
        start
        + warranty()
        + logistics()[:-1]
        + [day(11), work("dispose", "r", Active=True), work("dispose", "r")]
    )
    if level < 3:
        return
    company = start + staff()
    yield (
        company
        + reorder()
        + [
            work("forecast", "north", Day=1),
            work("award", "po", Actor="buyer"),
            work("tender", "po", Actor="x"),
        ]
    )
    yield (
        company
        + schedule()
        + [
            work(
                "component",
                "loop",
                SKU="Bolt",
                Ref="Kit",
                Role="engineer",
                Actor="e",
                Units=1,
            ),
            work("plan", "p", SKU="Kit", From="N", Units=6, Actor="planner"),
            work("plan", "p", SKU="Kit", From="N", Units=2, Actor="planner"),
            work("startjob", "p", Actor="foreman"),
            work("complete", "p", Actor="foreman", Ref="r", Day=11),
            work("isolate", "1", Active=True),
            work("complete", "p", Actor="foreman", Ref="r", Day=8),
            work("abortjob", "p", Actor="planner"),
        ]
    )
    yield (
        company
        + [
            work("delegate", "b", Actor="broker", Ref="broker", To="bob", Day=5),
            work("delegate", "c", Actor="bob", Ref="b", To="cam", Day=2),
            work("rescind", "broker", Actor="a", Role="admin"),
        ]
        + payment()
        + clearing()[:-1]
        + [work("enqueue", "out", Ref="b", Actor="cam")]
    )
    yield (
        company
        + payment()
        + clearing()
        + [
            work("lease", "out", Actor="broker"),
            work("ack", "out", Actor="broker", Ref="ok"),
            day(2),
            work("ack", "out", Actor="broker", Ref="ok", Version=1),
            work("reap", "out", Actor="broker"),
            work("lease", "out", Actor="broker"),
        ]
    )
    bulk = (
        company
        + payment()[:1]
        + [
            work("rate", Currency="EUR", Rate=1000),
            work("batch", "all", From="N", Actor="cashier"),
        ]
    )
    for i in range(11):
        bulk.extend(
            [
                work("deposit", str(i), Amount=10**7, Customer="A"),
                work("statement", str(i), Ref=str(i), Amount=10**8),
                work("attach", "all", Ref=str(i), Actor="cashier"),
            ]
        )
    confirm = work("certify", "all", Amount=10**9, Actor="auditor")
    yield bulk + [
        confirm,
        work("detach", "all", Ref="10", Actor="cashier"),
        confirm,
        work("batch", "rest", From="N", Actor="cashier"),
        work("attach", "rest", Actor="cashier", Ref="10"),
        work("certify", "rest", Amount=10**8, Actor="auditor"),
    ]


def disruptive(level, tables, seed):
    """Derive valid prefixes, sample boundary replacements, retain distinct rejections and continue."""
    rng = Random(seed)
    seen = set()
    for name, seq in positive(level):
        m = Network(level, tables)
        trial = []
        for c in seq:
            op = c["Op"]
            if op in LEVEL:
                args = c["Work"]
                candidates = [
                    {},
                    dict(args, Key="invalid-key"),
                    dict(args, Actor="foreign"),
                ]
                for field, v in args.items():
                    for x in (
                        [not v]
                        if type(v) is bool
                        else [0, -1, 1, 10**9]
                        if type(v) is int
                        else ["", "absent"]
                    ):
                        candidates.append(dict(args, **{field: x}))
                rng.shuffle(candidates)
                for item in candidates:
                    probe = dict(Op=op, Work=item)
                    # Probe a copy. Inject only rejections into the uninterrupted business path.
                    from copy import copy, deepcopy

                    shadow = copy(m)
                    shadow.data = deepcopy(m.data)
                    code = shadow.observe(probe)["Code"]
                    if code != "ok" and (op, code) not in seen:
                        trial.append(probe)
                        seen.add((op, code))
            trial.append(c)
            require(m.observe(c)["Code"] == "ok", str((name, c)))
        yield trial


def population(level, tables):
    rows, prior = legacy(level, tables)
    # Independent old histories must retain exactly their original expected states.
    for seq, expected in rows:
        require(trace(level, tables, seq) == expected, "legacy regression")
    groups = {"historical": len(rows)}
    controls = {}

    def add(group, seq, positive_only=False):
        result = trace(level, tables, seq)
        if positive_only:
            require(all(o["Code"] == "ok" for o in result), group)
        groups[group] = groups.get(group, 0) + 1
        rows.append([seq, result])

    for name, seq in positive(level):
        add(name, seq, True)
        controls[name] = len(rows) - 1
    for seq in edge(level):
        add("edge", seq)
    for seq in disruptive(level, tables, 19371):
        add("perturb", seq)
    for label, seq in audit_cases(level, tables, positive):
        add("challenge-" + label, seq)
    add(
        "unsupported",
        [work(op) for op in LEVEL if LEVEL[op] > level] + [dict(Op="report")],
    )
    coverage = Counter(
        c.get("Op", "") + "/" + r["Code"]
        for seq, answers in rows
        for c, r in zip(seq, answers, strict=True)
    )
    for op, minlevel in LEVEL.items():
        if minlevel <= level:
            require(
                coverage[op + "/ok"]
                and any(x.startswith(op + "/") and x != op + "/ok" for x in coverage),
                "missing control " + op,
            )
    return rows, dict(
        groups=groups,
        coverage=dict(coverage),
        sessions=len(rows),
        commands=sum(len(seq) for seq, ans in rows),
        oracle=fingerprint(rows),
        prior=prior["oracle"],
        controls=controls,
    )
