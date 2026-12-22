"""Corporate accounting examples. Confirm value lineage and immutable trial balances."""

from .cases import fulfillment
from .factory import manufacture
from .repairs import repairs


def g(op, ID="j", **args):
    return dict(Service="ledger", Op=op, ID=ID, **args)


def chart():
    return [
        g("group", "asset", Kind="asset", Format=1),
        g("group", "bank", Ref="asset", Kind="asset"),
        g("account", "cash", Ref="bank"),
        g("group", "ops", Kind="expense"),
        g("account", "labor", Ref="ops"),
        g("account", "parts", Ref="ops"),
        g("group", "revenue", Kind="income"),
        g("account", "fees", Ref="revenue"),
        g("center", "branch", Actor="manager"),
        g("grant", "p", Ref="staff", Kind="prepare", Day=3),
        g("grant", "a", Ref="finance", Kind="approve", Day=2),
        g("grant", "c", Ref="chief", Kind="audit", Day=3),
        g("weights", "l", Ref="cost", Key="labor", Units=1),
        g("weights", "p", Ref="cost", Key="parts", Units=1),
        g("journal", Ref="branch", Actor="staff", Day=1),
    ]


def journals():
    return (
        manufacture()
        + chart()
        + [
            g("distribute", "d", Ref="j", Key="cost", Amount=1),
            g("distribute", "d", Ref="j", Key="cost", Amount=14567),
            g("split", "d"),
            g("detail", "D~d~labor"),
            g("line", "l", Ref="j", Key="cash", Amount=-14566),
            g("submit", Actor="staff"),
            g("redact", "l"),
            g("line", "m", Ref="j", Key="cash", Amount=-14567),
            g("preview"),
            g("submit", Actor="staff"),
            g("close", Day=1, Actor="chief"),
            g("attach", Ref="j", Kind="build", Fault="lost"),
            g("source"),
            g("attach", Ref="j", Kind="build"),
            g("source"),
            g("status", Version=1),
            g("approve", Actor="finance"),
            g("budget", "branch", Day=1, Actor="manager", Amount=14567),
            g("freeze", "labor"),
            g("approve", Actor="finance"),
            g("restore", "labor"),
            g("approve", Actor="finance"),
            g("allowance", "branch"),
            g("budget", "branch", Actor="manager", Day=1, Amount=14566),
            g("status"),
            g("trial", "asset"),
            g("trial", "ops"),
            g("close", Day=1, Actor="chief"),
            g("income", Day=1),
            g("reverse", "v", Ref="j", Actor="staff"),
            g("detail", "V~v~1"),
            g("approve", "v", Actor="finance"),
            g("reverse", "v2", Ref="j", Actor="staff"),
            g("allowance", "branch"),
            g("correction", "fix", Ref="j", Actor="staff"),
            g("line", "r", Ref="fix", Key="fees", Amount=-120),
            g("line", "s", Ref="fix", Key="cash", Amount=120),
            g("submit", "fix", Actor="staff"),
            g("approve", "fix", Actor="finance"),
            g("chain"),
            g("trial", "cash"),
            g("historical", "cash", Day=1),
            g("historical", "ops", Day=1, Version=1),
            g("close", Day=2, Actor="chief"),
            g("income", Day=2),
            g("historical", "cash", Day=1),
            g("revoke", "p"),
            g("journal", "next", Ref="branch", Day=3, Actor="staff"),
        ]
    )


def linked():
    for seq, kind, ref, n in [
        (fulfillment(), "sale", "i", 396),
        (fulfillment(), "payout", "P:a", 334),
        (repairs(), "service", "t", 210),
    ]:
        yield (
            "link-" + kind,
            seq
            + chart()
            + [
                g("line", "a", Ref="j", Key="cash", Amount=n),
                g("line", "b", Ref="j", Key="fees", Amount=-n),
                g("submit", Actor="staff"),
                g("attach", Kind=kind, Ref=ref, Fault="offline"),
                g("attach", Kind=kind, Ref=ref),
                g("source"),
                g("void", Actor="staff"),
                g("status"),
            ],
        )
