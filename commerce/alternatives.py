"""Alternative valid paths, scope limits and adverse witnesses."""

from .cases import s, m, w, finance, sourcing, sale, pricing


def prefix(seq, op):
    return seq[: next(i for i, c in enumerate(seq) if c["Op"] == op)]


def alternatives():
    yield (
        "bid-withdraw",
        prefix(sourcing(), "award")
        + [
            s("withdraw", "t", Actor="clerk"),
            s("withdraw", "t", Actor="buyer"),
            s("forecast", "p"),
            s("tender", "t"),
            s("survey", "p"),
            s("forecast", "p"),
        ],
    )
    yield (
        "po-stop",
        prefix(sourcing(), "slot")
        + [
            s("terminate", "po", Actor="buyer"),
            s("terminate", "po", Actor="boss"),
            s("purchase", "po"),
            s("partner"),
        ],
    )
    yield (
        "offer-withdraw",
        prefix(pricing(), "sale")
        + [
            sale("limit", "c", Amount=4000),
            sale("block", "c"),
            sale("sale", Ref="q", Actor="x"),
            sale("abandon", "q"),
            sale("offer", "q"),
            sale("release", "c"),
            sale("account", "c"),
        ],
    )
    yield (
        "matched",
        prefix(finance(), "statement")
        + [
            m("statement", "s", Ref="tx", Amount=272, Actor="ops"),
            m("line", "s"),
            m("reconcile", "tx"),
            m("match", "s", Actor="boss"),
            m("line", "s"),
            m("close", Day=1),
            m("book", Day=1),
        ],
    )
    yield (
        "reserved",
        [
            w("receive", "P:x"),
            w("reserve", "M~x"),
            w("dispatch", "W~x"),
            w("reserve", "R~x"),
            w("cancel", "S~x"),
            m("payout", "P:x"),
            m("fund", "U~x"),
            m("order", "S~x"),
            dict(Service="bank", Op="send", ID="x"),
            dict(Service="carrier", Op="book", ID="x"),
        ],
    )
