"""Treatment-independent scenarios. Natural mutations are applied to a separate export."""

from collections import Counter
from itertools import product
from random import Random

from campaigns.archive import fingerprint
from edition2.checkpoints import require
from edition3.oracle import ACTIVATION, trace
from evaluation.fulfillment import extension_cases, trading_day
from evaluation.scenarios import base, cases

PAY = dict(Op="pay", ID="a")
SHIP = dict(Op="ship", ID="a")
RETURN = dict(Op="return", ID="a")
ROUTE = dict(Op="route", ID="a", Country="US", Region="CA", Locale="en")
PACK = dict(Op="pack", ID="a", Parcel="x", Units=11)
CLAIM = dict(
    Op="claim", ID="a", Case="c", Actor="maker", Points=501, Currency="USD", Locale="en"
)
APPROVE = dict(Op="approve", Case="c", Actor="checker", Role="service")
BUDGET = dict(Op="budget", Country="US", Actor="treasurer", Role="treasury", Points=800)
SIGN = dict(Op="countersign", Case="c", Actor="third", Role="payments")
REDEEM = dict(Op="redeem", Case="c", Actor="maker")
LANG = dict(Op="interpret", Case="c", Actor="maker", Language="fr", Locale="en")
INSPECT = dict(Op="inspect", ID="a", Actor="q", Role="quality", Units=5)
RECOVER = dict(Op="recover", ID="a", Actor="supplier", Role="supplier", Units=3)

PURCHASE = dict(
    Op="purchase",
    SKU="X",
    PO="p",
    Supplier="mill",
    Price=35,
    Units=10,
    Role="buyer",
    Actor="buyer",
)
AUTH = dict(Op="authorize", PO="p", Role="manager", Actor="lead")
ARRIVE = dict(
    Op="receive", PO="p", Lot="batch", Units=10, Actor="dock", Role="receiving"
)
GRADE = dict(Op="grade", PO="p", Lot="batch", Units=9, Actor="qc", Role="quality")
INVOICE = dict(Op="invoice", PO="p", Amount=315, Bill="b", Role="payables", Actor="ap")
PAYMENT = dict(Op="settle", PO="p", Actor="cash", Role="treasury")


def journey(level):
    seq = base() + [PAY]
    if level:
        seq += [ROUTE, PACK]
    seq += [SHIP]
    if level >= 2:
        seq += [CLAIM]
    if level >= 3:
        seq += [BUDGET, LANG, APPROVE, SIGN]
    elif level == 2:
        seq += [APPROVE]
    if level >= 2:
        seq += [REDEEM]
    seq += [RETURN]
    if level >= 3:
        seq += [INSPECT, RECOVER, PURCHASE, AUTH, ARRIVE, GRADE, INVOICE, PAYMENT]
    return seq


def samples(level, tables):
    # One positive commercial lookup from every single supported upstream book.
    seen = set()
    for key, value in sorted(tables.items()):
        kind, book, code, *area = key
        if not value or (kind, book) in seen:
            continue
        if kind == "subdivision":
            if not tables.get(("country", "en", code)):
                continue
            seq = base() + [PAY, dict(ROUTE, Country=code, Book=book, Region=area[0])]
        elif kind == "country":
            # Country name lookup needs a compatible destination. Treasury uses only English.
            region = next(
                (k[-1] for k in tables if k[:3] == ("subdivision", code, code)), None
            )
            if region is None:
                continue
            seq = base() + [PAY, dict(ROUTE, Country=code, Region=region, Locale=book)]
        elif kind == "language":
            seq = base() + [
                PAY,
                ROUTE,
                PACK,
                SHIP,
                CLAIM,
                dict(LANG, Language=code, Locale=book),
            ]
        else:
            seq = base() + [
                PAY,
                ROUTE,
                PACK,
                SHIP,
                dict(CLAIM, Locale=book, Currency=code),
            ]
        seen.add((kind, book))
        yield seq
    require(seen == {k[:2] for k in tables}, "unreachable resource")


def controls(level, seed):
    yield base(stock=999999) + [
        dict(Op="restock", SKU="X", Units=1),
        dict(Op="cancel", ID="a"),
        dict(Op="restock", SKU="X", Units=1),
    ]
    if not level:
        return
    paid = base() + [PAY]
    routed = paid + [ROUTE]
    shipped = routed + [PACK, SHIP]
    yield [dict(Op=k) for k, v in ACTIVATION.items() if v <= level]
    yield base() + [
        ROUTE,
        PACK,
        PAY,
        PACK,
        dict(ROUTE, Region="?"),
        dict(ROUTE, Book="../country/en"),
        dict(ROUTE, Locale="EN"),
        dict(ROUTE, Book="CA"),
        ROUTE,
        SHIP,
    ]
    for n in [-1, 0, 1, 10, 11, 12, 2**62]:
        yield routed + [
            dict(PACK, Units=n),
            PACK,
            dict(PACK, Parcel=""),
            ROUTE,
            dict(Op="hold", ID="a"),
            SHIP,
            dict(Op="release", ID="a"),
            SHIP,
            dict(PACK, Op="unpack"),
            dict(PACK, Op="unpack"),
            ROUTE,
        ]
    second = [dict(base()[-1], ID="b"), dict(PAY, ID="b"), dict(ROUTE, ID="b")]
    yield (
        routed
        + [dict(PACK, Units=5)]
        + second
        + [
            dict(PACK, ID="b"),
            dict(PACK, ID="b", Op="unpack"),
            dict(PACK, Parcel="y", Units=6),
            SHIP,
            RETURN,
            PACK,
        ]
    )
    yield routed + [PACK, dict(Op="cancel", ID="a"), SHIP, dict(PACK, Op="unpack")]
    if level < 2:
        return
    yield paid + [CLAIM, SHIP, CLAIM]
    yield shipped + [
        dict(CLAIM, Case=""),
        dict(CLAIM, Currency="!"),
        CLAIM,
        CLAIM,
        dict(CLAIM, Case="d", Points=540),
        dict(APPROVE, Op="deny"),
        dict(CLAIM, Case="d", Points=1040),
        RETURN,
    ]
    for days, role, points in product(
        [7, 8], ["service", "supervisor"], [-1, 0, 1, 1040, 1041, 2**62]
    ):
        yield shipped + [
            dict(CLAIM, Points=points),
            dict(Op="advance", Day=days),
            dict(APPROVE, Actor="maker", Role=role),
            dict(APPROVE, Role=role),
            dict(APPROVE, Op="deny", Role=role),
            dict(REDEEM, Actor="stranger"),
            REDEEM,
            REDEEM,
        ]
    if level < 3:
        return
    yield shipped + [
        CLAIM,
        dict(BUDGET, Points=500),
        BUDGET,
        dict(BUDGET, Role=""),
        dict(BUDGET, Points=0),
        dict(BUDGET, Points=1000000001),
        dict(LANG, Language="missing"),
        dict(LANG, Actor="other"),
        LANG,
        APPROVE,
        LANG,
        REDEEM,
        dict(SIGN, Actor="maker"),
        dict(SIGN, Actor="checker"),
        SIGN,
        SIGN,
        REDEEM,
    ]
    yield (
        shipped
        + [BUDGET, CLAIM]
        + second
        + [
            dict(PACK, ID="b", Parcel="z"),
            dict(SHIP, ID="b"),
            dict(CLAIM, ID="b", Case="d"),
            dict(APPROVE, Op="deny"),
            dict(CLAIM, ID="b", Case="d"),
            dict(BUDGET, Points=501),
        ]
    )
    for n in (-1, 0, 5, 11, 12):
        yield shipped + [
            INSPECT,
            RETURN,
            dict(INSPECT, Actor=""),
            dict(INSPECT, Units=n),
            INSPECT,
            dict(RECOVER, Actor="q"),
            RECOVER,
            RECOVER,
            dict(RECOVER, Units=2),
        ]
    yield base() + [
        PURCHASE,
        dict(AUTH, Actor="buyer"),
        dict(AUTH, Op="void"),
        AUTH,
        ARRIVE,
    ]
    yield base() + [
        PURCHASE,
        AUTH,
        dict(AUTH, Op="void"),
        ARRIVE,
        GRADE,
        INVOICE,
        PAYMENT,
    ]
    yield base() + [
        PURCHASE,
        AUTH,
        ARRIVE,
        dict(AUTH, Op="void"),
        dict(GRADE, Actor="dock"),
        dict(GRADE, Units=11),
        GRADE,
        GRADE,
        dict(INVOICE, Amount=350),
        INVOICE,
        dict(PAYMENT, Actor="lead"),
        PAYMENT,
        PAYMENT,
    ]
    yield base(stock=999999) + [
        PURCHASE,
        AUTH,
        ARRIVE,
        GRADE,
        dict(GRADE, Units=1),
        dict(INVOICE, Amount=35),
        PAYMENT,
        dict(Op="cancel", ID="a"),
    ]
    yield base() + [
        PURCHASE,
        PURCHASE,
        AUTH,
        dict(ARRIVE, Units=3),
        dict(ARRIVE, Units=2),
        dict(GRADE, Units=1),
        INVOICE,
        dict(ARRIVE, Units=7, Lot="two"),
        dict(GRADE, Units=4, Lot="two"),
        dict(INVOICE, Amount=175),
    ]
    yield base() + [
        PURCHASE,
        AUTH,
        ARRIVE,
        GRADE,
        INVOICE,
        PAYMENT,
        dict(PURCHASE, PO="q"),
        dict(AUTH, PO="q"),
        dict(ARRIVE, PO="q", Lot="two"),
        dict(GRADE, PO="q", Lot="two"),
        dict(INVOICE, PO="q"),
        dict(INVOICE, PO="q", Bill="b2"),
    ]
    for n in [-1, 0, 1, 1000000, 1000001]:
        yield base() + [
            dict(PURCHASE, Units=n),
            AUTH,
            dict(ARRIVE, Units=n),
            dict(GRADE, Units=0),
            dict(INVOICE, Amount=0),
            PAYMENT,
        ]
    rand = Random(seed)
    for _ in range(12):
        seq = shipped + [CLAIM]
        for i in range(32):
            c = rand.choice(
                [
                    INSPECT,
                    RECOVER,
                    BUDGET,
                    APPROVE,
                    REDEEM,
                    SIGN,
                    LANG,
                    RETURN,
                    dict(APPROVE, Op="deny"),
                    dict(CLAIM, Case=str(i)),
                ]
            )
            seq.append(
                dict(c, Points=rand.randrange(-3, 1050), Units=rand.randrange(-1, 13))
            )
        yield seq


def population(level, tables):
    legacy = [*cases(), *extension_cases(), list(trading_day())]
    require(len(legacy) == 289 and sum(map(len, legacy)) == 3436, "legacy drift")
    groups = {
        "legacy": legacy,
        "business": [journey(level), *controls(level, 3701)],
        "directory": list(samples(level, tables)),
    }
    coverage = Counter()
    rows = []
    for group, group_cases in groups.items():
        for seq in group_cases:
            wants = trace(level, tables, seq)
            if group == "directory" or seq == journey(level):
                require(
                    all(x["Code"] == "ok" for x in wants), "invalid positive control"
                )
            for cmd, reply in zip(seq, wants):
                coverage[cmd.get("Op", "") + "/" + reply["Code"]] += 1
            rows.append([seq, wants])
    for op in (
        "account",
        "list",
        "restock",
        "place",
        "pay",
        "amend",
        "schedule",
        "advance",
        "ship",
        "cancel",
        "return",
        "hold",
        "release",
        "subscribe",
        "deliver",
        "retry",
        *[k for k, v in ACTIVATION.items() if v <= level],
    ):
        require(
            coverage[op + "/ok"]
            and any(k.startswith(op + "/") and not k.endswith("/ok") for k in coverage),
            "uncovered " + op,
        )
    return rows, dict(
        groups={k: len(v) for k, v in groups.items()},
        coverage=dict(coverage),
        sessions=len(rows),
        commands=sum(len(r[0]) for r in rows),
        oracle=fingerprint(rows),
    )
