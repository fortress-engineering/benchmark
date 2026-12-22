"""Cold chain, multi-day capacity and liability."""

from .cases import w, stock


def h(op, ID="j", **args):
    return dict(Service="fleet", Op=op, ID=ID, **args)


def route():
    return [
        w("site", "A", Units=100),
        w("site", "B", Units=100),
        w("receive", "lot", SKU="s", Site="A", Units=30),
        h("terminal", "A", Kind="cold", Units=50, Format=1),
        h("terminal", "B", Kind="cold", Units=10),
        h("terminal", "C", Kind="dry", Units=10),
        h("lane", "z", Site="A", Ref="B", Day=2, Amount=301, Tax=300),
        h("lane", "b", Site="A", Ref="C", Day=1, Amount=1, Tax=10),
        h("lane", "a", Site="C", Ref="B", Day=1, Amount=1, Tax=100),
        h("path", Site="A", Ref="B", Kind="dry"),
        h("path", Site="A", Ref="B", Kind="cold"),
        h("embargo", "z"),
        h("path", Site="A", Ref="B", Kind="cold"),
        h("reopen", "z"),
        h("vehicle", "van", Kind="cold", Units=300, Amount=5),
        h("license", "driver", Kind="local", Day=50, Units=500),
        h("run", "later", Ref="z", Key="van", Actor="driver", Day=6),
        h("run", Ref="z", Key="van", Actor="driver", Day=1),
        h("withdraw", "later"),
        h("ground", "van"),
        h("run", Ref="z", Key="van", Actor="driver", Day=1),
        h("restore", "van"),
        h("run", Ref="z", Key="van", Actor="driver", Day=1),
        h("schedule", "driver"),
        h(
            "freight",
            "c",
            Ref="j",
            SKU="s",
            Kind="cold",
            Units=8,
            Amount=10,
            Tax=100,
            Day=3,
        ),
        h(
            "freight",
            "d",
            Ref="j",
            SKU="s",
            Kind="dry",
            Units=5,
            Amount=11,
            Tax=200,
            Day=3,
        ),
        h(
            "freight",
            "x",
            Ref="j",
            SKU="s",
            Kind="cold",
            Units=2,
            Amount=10,
            Tax=100,
            Day=3,
        ),
        h("withdraw"),
        h("cancel", "x"),
        h("trip"),
        h("depart", Actor="driver"),
    ]


def freight():
    seq = route()
    for k in ("c", "d"):
        seq.extend(
            [
                h("commit", k),
                h("reserve", k, Fault="lost"),
                w("cancel", "W~" + k),
                h("reserve", k),
                h("load", k, Fault="lost"),
                stock(),
                h("load", k),
                h("cargo", k),
            ]
        )
    return seq + [
        h("depart", Actor="driver"),
        h("trip", Version=1),
        h("reading", "r", Ref="j", Day=1, Amount=80),
        h("advance", Day=3),
        h("reading", "s", Ref="j", Day=3, Amount=20),
        h("arrive", Actor="dock"),
        h("reading", "t", Ref="j", Day=2, Amount=81),
        h("climate"),
        h("arrive", Actor="dock"),
        h("unload", "c", Actor="clerk", Units=1),
        h("cargo", "c"),
        h("handling", "B", Day=3),
        h("unload", "d", Actor="clerk", Units=0),
        h("test", "c", Actor="clerk", Kind="destroy"),
        h("test", "c", Actor="auditor", Kind="salvage"),
        h("receive", "c", Fault="lost"),
        stock("B"),
        h("receive", "c"),
        h("finish"),
        h("advance", Day=4),
        h("unload", "d", Actor="clerk", Units=0),
        h("receive", "d"),
        h("finish"),
        h("trip"),
        h("cost", "c"),
        h("cost", "d"),
        h("claim", "ins", Ref="c", Actor="admin", Amount=20),
        h("seal", "first", Ref="B"),
        h("settle", "ins", Actor="insurer", Amount=75),
        h("economics"),
        h("statement", "first"),
        h("statement", "first", Version=1),
        stock("B"),
    ]
