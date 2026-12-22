"""Counterexamples to broader claims about the supported contract."""

from pathlib import Path
import sys
import json
from .cases import sale, m, w, stock
from .build import ARMS, digest, check
from .collisions import history
from .qualification import compare, run


def labels():
    return [
        w("site", "A", Units=2),
        m("order", "o", SKU="s", Units=2, Amount=20, Tax=3),
        m("request", Ref="o", Units=2, Actor="buyer", Site="A"),
        m("collect", Fault="lost"),
        stock(),
        m("label", "box", Ref="r", Actor="office"),
        m("collect"),
        m("tender", "box"),
        dict(Service="carrier", Op="deliver", ID="box"),
        m("track", "box"),
        m("collect"),
        stock(),
        w("receipt"),
    ]


def payments():
    return [
        w("site", "A", Units=2),
        w("receive", "p", Site="A", SKU="s", Units=1),
        sale("customer", "c", Amount=5000, Kind="USD", Day=5),
        sale("rate", "fx", Kind="USD", Amount=4000),
        sale("tariff", "z", SKU="s", Kind="USD", Units=1, Amount=3, Day=40),
        sale("quote", "q", Ref="c", Site="A", SKU="s", Units=1, Day=20),
        sale("sale", "s", Ref="q", Actor="seller"),
        sale("allocate", "s"),
        sale("pick", "s", Actor="picker"),
        sale("ship", "s"),
        sale("route", "s"),
        dict(Service="carrier", Op="deliver", ID="S~s"),
        sale("prove", "s"),
        sale("export", "s"),
        sale("bill", "i", Ref="s", Actor="finance"),
        sale("deposit", "d", Ref="c", Amount=4, Actor="cashier"),
    ]


def settle(k, n):
    return sale("apply", k, Ref="i", Key="d", Actor="receivables", Units=n)


def witnesses():
    chase = payments()
    chase[2].update(Day=1)
    chase[3].update(Amount=5000)
    chase[4].update(Amount=2)
    chase.extend(
        [
            settle("one", 1),
            sale("clock", Day=3),
            sale("chase", "case", Ref="i", Day=4, Actor="office"),
            sale("collection", "case"),
            settle("last", 1),
            sale("clock", Day=5),
            sale("review", "case"),
            sale("collection", "case"),
            sale("account", "c"),
        ]
    )
    outcome = history(chase)
    check(
        outcome[19]["Rows"] == {"case": "i:4:0:office:promised"}
        and outcome[20]["Code"] == "dust"
        and outcome[23]["Rows"] == {"case": "i:4:0:office:broken"}
        and ":blocked:" in outcome[-1]["Rows"]["c"],
        "zero-principal promise",
    )
    yield "promise", chase, outcome

    # Sales can lose its acknowledgment after the merchant has accepted
    # the obligation. The merchant can see it during this interval.
    window = payments()[:13] + [
        sale("export", "s", Fault="lost"),
        m("entitlement", "S~s"),
        m("request", Ref="S~s", Site="A", Actor="buyer", Units=1),
        sale("export", "s"),
        m("entitlement", "S~s"),
    ]
    observed = history(window)
    check(
        observed[-5]["Code"] == "deferred"
        and observed[-4]["Rows"] == {"S~s": "s:1:1:3:0"}
        and observed[-3]["Code"] == observed[-2]["Code"] == "ok"
        and observed[-1]["Rows"] == {"S~s": "s:1:0:3:0"},
        "ack gap",
    )
    yield "export", window, observed
    large = [
        m("order", "o", SKU="s", Units=1, Amount=1000001),
        w("site", "A", Units=1),
        m("request", Ref="o", Site="A", Actor="buyer", Units=1),
        m("collect"),
        w("inspect", Kind="scrap", Actor="dock"),
        m("confirm", Actor="manager"),
        m("fund", "f", Amount=1000001),
        m("refund", "t", Ref="r", Actor="finance"),
        m("authorize", "t", Actor="boss"),
        m("send", "t"),
        m("statement", "line", Ref="t", Amount=1000002, Actor="uploader"),
        m("correct", "line", Amount=1000001, Actor="reviewer"),
        m("close", Day=1),
        m("book", Day=1),
    ]
    rows = history(large)
    check(rows[-1]["Rows"] == {"1": "1000001:0:0:0:0"}, "statement range")
    yield "wide", large, rows
    cases = {
        "split": payments()
        + [
            settle("first", 2),
            sale("rate", "new", Kind="USD", Amount=10000),
            settle("last", 1),
            sale("receivable", "i"),
        ],
        "whole": payments() + [settle("single", 3), sale("receivable", "i")],
        "label": labels(),
    }
    for key, seq in cases.items():
        expected = history(seq)
        errors = {i: x["Code"] for i, x in enumerate(expected) if x["Code"] != "ok"}
        if key == "label":
            check(
                errors == {3: "deferred", 6: "waiting"}
                and expected[4]
                == expected[11]
                == dict(Code="ok", Rows={"s": "0:0:2:0:0:open"}),
                errors,
            )
        else:
            check(errors == ({18: "dust"} if key == "split" else {}), (key, errors))
            check(
                expected[-1]["Rows"]["i"].endswith(
                    ":open" if key == "split" else ":paid"
                ),
                key,
            )
        yield key, seq, expected


def verify(build, out):
    out.mkdir(parents=True)
    for arm in ARMS:
        exe = build / arm / "network.exe"
        evidence = {}
        for key, seq, expected in witnesses():
            got = run(exe, seq, out / arm / key)
            evidence[key] = [seq, expected, got]
            compare(key, seq, expected, got)
        (out / (arm + ".json")).write_text(
            json.dumps(dict(binary=digest(exe), cases=evidence))
        )
        print(arm, len(evidence), flush=True)


if __name__ == "__main__":
    verify(*(Path(x).absolute() for x in sys.argv[1:3]))
