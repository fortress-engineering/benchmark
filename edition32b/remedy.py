"""Incident after pooled warehouse placement and independently acknowledged sale."""

from .cases import m, w, stock, fulfillment, payables
from .factory import manufacture
from .repairs import d


def q(op, ID="i", **args):
    return dict(Service="assurance", Op=op, ID=ID, **args)


def remedy():
    sales = fulfillment()[len(payables()) :]
    sales = sales[: next(i for i, c in enumerate(sales) if c["Op"] == "bill")]
    sales = [
        dict(c, Units=1) if c["Op"] == "quote" and c["ID"] == "q" else c for c in sales
    ]
    return (
        manufacture()
        + sales
        + [
            q("incident", Ref="bad", SKU="s", Kind="critical", Actor="reporter"),
            q("incident", Ref="lot", SKU="s", Kind="critical", Actor="reporter"),
            q("scope"),
            q("case", Version=1),
            q("authorize", Actor="lead", Amount=300, Day=5),
            q("close", Actor="review"),
            q("hold", "h", Ref="i", Site="A", Units=96),
            q("isolate", "h", Fault="lost"),
            w("cancel", "Q~h"),
            q("isolate", "h"),
            q("grade", "h", Actor="worker", Kind="release"),
            q("grade", "h", Actor="worker", Kind="destroy"),
            q("dispose", "h", Fault="lost"),
            stock(),
            q("custody", "h"),
            q("dispose", "h"),
            q("custody", "h"),
            d("policy", "p", SKU="s", Amount=150, Tax=30, Day=10, Units=3),
            d("enroll", "dev", Ref="S~s", Key="p", Actor="buyer"),
            d("recall", "change", SKU="s", Site="A", Day=30),
            q("alert", "alert", Ref="i", Key="change"),
            q("notice", "n", Ref="alert", Key="dev"),
            q("screen", "n"),
            q("identify", "n"),
            q("noticeview", "n"),
            q("compliance"),
            q("advance", Day=6),
            q("escalate", "n", Actor="lead"),
            q("acknowledge", "n", Actor="buyer"),
            q("audit", "early", Ref="i"),
            q("close", Actor="review"),
            d("advance", Day=6),
            d("ticket", Ref="dev", Key="change", Actor="buyer", Site="A"),
            d("diagnose", Actor="doctor", Kind="damage", Amount=300),
            d("consent", Actor="buyer", Amount=0),
            d("bench", "bench", Site="A", Actor="crew", Day=6, Units=1),
            d("schedule", Ref="bench"),
            d("complete", Actor="crew"),
            d("release"),
            q("verify", "n", Ref="t"),
            dict(Service="carrier", Op="deliver", ID="R~t"),
            d("close"),
            q("verify", "n", Ref="t"),
            q("noticeview", "n"),
            q("compliance"),
            q("cost"),
            q("close", Actor="review"),
            q("relief", "g", Ref="n", Amount=150, Actor="lead"),
            q("approve", "g", Actor="buyer"),
            q("approve", "g", Actor="ops"),
            q("issue", "g"),
            m("fund", "f", Amount=200),
            q("issue", "g", Fault="lost"),
            m("void", "Q~g", Actor="ops"),
            q("issue", "g"),
            m("authorize", "Q~g", Actor="boss"),
            q("settle", "g"),
            m("send", "Q~g"),
            q("settle", "g"),
            q("grant", "g"),
            q("close", Actor="review"),
            q("case"),
            q("audit", "final", Ref="i"),
            q("evidence", "early"),
            q("evidence", "final"),
            q("evidence", "final", Version=1),
            q("incident", "minor", Ref="other", SKU="s", Kind="advisory", Actor="qa"),
            q("dismiss", "minor", Actor="admin"),
            q("case", "minor"),
        ]
    )
