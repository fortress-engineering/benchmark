"""Adverse and concurrent physical corrections."""

from .cases import w, stock


def c(op, ID="s", **kw):
    return dict(Service="count", Op=op, ID=ID, **kw)


def countable():
    return [
        w("site", "A", Units=100),
        w("receive", "i", Site="A", SKU="s", Units=20),
        c("policy", "rule", SKU="s", Units=1, Amount=300, Day=5, Tax=1000, Format=1),
        c("register", "x", Ref="rule", Site="A"),
        c("due", Site="A"),
        c("open", Ref="x", Actor="planner", Fault="lost"),
        c("open", Ref="x", Actor="planner"),
        c("zone", "north", Ref="s", Key="n"),
        c("zone", "south", Ref="s", Key="s"),
        c("observe", "north", Actor="a", Units=8),
        c("check", "north", Actor="a", Units=8),
        c("check", "north", Actor="b", Units=8),
        c("observe", "south", Actor="a", Units=11),
        c("check", "south", Actor="b", Units=9),
        c("exposure"),
        c("submit", Actor="planner"),
        c("resolve", "south", Actor="lead", Units=9),
        c("tally", "south"),
        c("exposure"),
        c("submit", Actor="planner"),
        c("sheet"),
        c("investigate", Actor="lead", Kind="loss"),
        c("investigate", Actor="finance", Kind="surplus"),
        c("investigate", Actor="finance", Kind="loss"),
        c("approve", Actor="finance"),
        c("approve", Actor="boss"),
        c("sheet", Version=1),
    ]


def checks():
    return countable() + [
        c("post", Fault="lost"),
        stock(),
        w("adjustment", "s"),
        w("receive", "next", SKU="s", Site="A", Units=2),
        c("post"),
        stock(),
        c("classify", "x"),
        c("sheet"),
        c("advance", Day=7),
        c("due", Site="A"),
        c("seal", "original", Site="A"),
        c("report", "original"),
        c("open", "next", Ref="x", Actor="planner"),
        c("zone", "z", Ref="next", Key="bin"),
        c("observe", "z", Actor="a", Units=20),
        c("check", "z", Actor="b", Units=20),
        c("submit", "next", Actor="planner"),
        c("approve", "next", Actor="boss"),
        w("reserve", "busy", Site="A", SKU="s", Units=12),
        c("post", "next"),
        c("sheet", "next"),
        c("abandon", "next", Actor="planner"),
        c("classify", "x"),
        c("due", Site="A"),
        c("seal", "latest", Site="A"),
        c("report", "latest"),
        c("report", "original", Version=1),
        w("adjust", "s"),
        stock(),
    ]
