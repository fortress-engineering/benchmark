"""Lost downstream acknowledgment, stale leases and dependency recovery."""

from .cases import m


def z(op, ID="run", **kw):
    return dict(Service="scheduler", Op=op, ID=ID, **kw)


def queue():
    return [
        m("fund", "cash", Amount=1000),
        m("payout", "p", Actor="maker", Amount=250),
        m("authorize", "p", Actor="checker"),
        m("payout", "q", Actor="maker", Amount=50),
        m("authorize", "q", Actor="checker"),
        z("lane", "fast", Units=1, Day=2, Amount=2, Tax=5, Format=1),
        z("register", "a", Ref="fast", Kind="payment", Day=12),
        z("register", "b", Ref="fast", Kind="all", Day=25),
        z("run", Ref="fast", Actor="manager"),
        z("task", "one", Ref="run", Kind="payment", Key="p", Day=1, Amount=3),
        z("task", "two", Ref="run", Kind="payment", Key="q", Day=1, Amount=10),
        z("task", "three", Ref="run", Kind="sale", Key="pending", Day=1, Amount=1),
        z("depend", "two", Ref="one"),
        z("depend", "three", Ref="two"),
        z("depend", "one", Ref="three"),
        z("depend", "three", Ref="one"),
        z("plan"),
        z("detach", "three", Ref="one"),
        z("plan"),
        z("publish", Actor="manager"),
        z("pause", "fast"),
        z("next", "a"),
        z("resume", "fast"),
        z("next", "a"),
        z("claim", "l1", Ref="two", Actor="a"),
        z("claim", "l1", Ref="one", Actor="a"),
        z("renew", "l1", Actor="a"),
        z("lease", "l1"),
        z("next", "b"),
        z("deliver", "l1", Actor="a", Fault="lost"),
        m("balance"),
        dict(Service="bank", Op="audit"),
        z("advance", Day=5),
        z("deliver", "l1", Actor="a"),
        z("next", "a"),
        z("reap", "l1"),
        z("job", "one"),
        z("next", "b"),
        z("advance", Day=6),
        z("claim", "l2", Ref="one", Actor="b"),
        z("deliver", "l1", Actor="a"),
        z("deliver", "l2", Actor="b"),
        m("balance"),
        dict(Service="bank", Op="audit"),
        z("job", "one", Version=1),
        z("impact", "one"),
        z("claim", "l3", Ref="two", Actor="a"),
        z("suspend", "a"),
        z("fail", "l3", Kind="transient", Actor="a"),
        z("reinstate", "a"),
        z("fail", "l3", Kind="transient", Actor="a"),
        z("advance", Day=7),
        z("claim", "l4", Ref="two", Actor="a"),
        z("fail", "l4", Kind="transient", Actor="a"),
        z("progress"),
        z("snapshot", "old", Ref="fast"),
        z("redrive", "two", Actor="manager", Day=7),
        z("redrive", "two", Actor="ops", Day=7),
        z("claim", "l5", Ref="two", Actor="a"),
        z("deliver", "l5", Actor="a"),
        z("claim", "l6", Ref="three", Actor="b"),
        z("deliver", "l6", Actor="b"),
        z("cancel", Actor="manager"),
        z("fail", "l6", Actor="b", Kind="permanent"),
        z("cancel", Actor="manager"),
        z("progress"),
        z("history", "old"),
        z("history", "old", Version=1),
        z("snapshot", "current", Ref="fast"),
        z("history", "current"),
        m("balance"),
    ]


def deliveries():
    from .cases import fulfillment, payables, finance
    from .factory import manufacture
    from .freight import freight
    from .metering import metering
    from .remedy import remedy
    from .repairs import repairs
    from .hire import hire

    cases = [
        ("payment", "merchant", "send", finance()),
        ("dock", "merchant", "collect", finance()),
        ("label", "merchant", "tender", finance()),
        ("restock", "supply", "putaway", payables()),
        ("payVendor", "supply", "remit", payables()),
        ("sale", "sales", "export", fulfillment()),
        ("repair", "service", "release", repairs()),
        ("produce", "plant", "store", manufacture()),
        ("freight", "fleet", "receive", freight()),
        ("receipt", "subscription", "export", metering()),
        ("relief", "assurance", "issue", remedy()),
        ("hire", "rental", "settle", hire()),
    ]
    for kind, svc, op, seq in cases:
        i = next(
            i
            for i, c in enumerate(seq)
            if c["Service"] == svc and c["Op"] == op and c.get("Fault") == "lost"
        )
        yield (
            "worker-" + kind,
            seq[:i]
            + [
                z("lane", "lane", Day=1, Amount=3, Units=1, Tax=1),
                z("register", "user", Ref="lane", Kind=kind, Day=2),
                z("run", Ref="lane", Actor="boss"),
                z(
                    "task",
                    "job",
                    Ref="run",
                    Kind=kind,
                    Key=seq[i]["ID"],
                    Day=1,
                    Amount=1,
                ),
                z("publish", Actor="boss"),
                z("claim", "token", Ref="job", Actor="user"),
                z("deliver", "token", Actor="user", Fault="lost"),
                z("deliver", "token", Actor="user"),
                z("progress"),
                z("job", "job"),
                z("deliver", "token", Actor="user"),
                *seq[i + 1 :],
            ],
        )
