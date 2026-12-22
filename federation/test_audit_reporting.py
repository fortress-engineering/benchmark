"""Contract examples for the offline reporting books, using projection-only peers."""

import unittest

from federation.audit_reporting import Review


class ReportingTest(unittest.TestCase):
    def setUp(self):
        self.sources = {
            ("charter", "unit", "A"): "West:boss:1000:active",
            ("charter", "unit", "B"): "East:boss:1000:active",
            ("charter", "unit", "C"): "West:boss:1000:active",
            ("charter", "unit", "D"): "West:boss:1000:inactive",
            ("sales", "receivable", "x"): "s:b:99:7:2:0:0:0:open",
            ("subscription", "invoice", "x"): "c:5:1:90:7:11:90:11:0:0:settled",
            ("treasury", "wire", "w"): "f:3:2:1:m:k:a:final",
        }
        self.calls = []
        self.signed = {}
        self.review = Review(self.peer)
        self.rec("book", "a", Ref="A", Actor="boss")

    def peer(self, c, origin):
        self.calls.append((c, origin))
        service, op, key = c["Service"], c["Op"], c["ID"]
        if (service, op) == ("charter", "sign"):
            self.assertEqual(origin, c["Key"])
            signed = self.signed.setdefault((origin, key), c)
            return {"Code": "ok" if c == signed else "disputed", "Rows": None}
        if (service, op) == ("charter", "receipt"):
            row = "m:A:boss:report:7:1" if (c["Key"], key) in self.signed else None
        else:
            row = self.sources.get((service, op, key))
        if row is None:
            return {"Code": "missing", "Rows": None}
        return {"Code": "ok", "Rows": {key: row}}

    def check(self, service, op, key="", code="ok", rows=None, **fields):
        c = dict(Service=service, Op=op, ID=key, **fields)
        if isinstance(rows, str):
            rows = {key: rows}
        self.assertEqual(self.review.execute(c), {"Code": code, "Rows": rows}, c)

    def rec(self, *args, **kwargs):
        self.check("recognition", *args, **kwargs)

    def group(self, *args, **kwargs):
        self.check("consolidation", *args, **kwargs)

    def acquire(self, agreement="r", kind="trade", source="x", book="a", **options):
        self.rec(
            "acquire",
            agreement,
            Ref=book,
            Kind=kind,
            Key=source,
            Actor="maker",
            **options,
        )

    def split(self, key, agreement="r", price=1, kind="straight", units=1, **options):
        self.rec(
            "split",
            key,
            Ref=agreement,
            Amount=price,
            Day=1,
            Units=units,
            Kind=kind,
            **options,
        )

    def activate(self, key="r"):
        self.rec("submit", key)
        self.rec("authorize", key, Key="m", Actor="boss")

    def test_custody_and_interrupted_authority(self):
        self.rec("book", "d", "conflict", Ref="D", Actor="boss")
        self.rec("lock", "a")
        self.acquire(code="conflict")
        self.rec("unlock", "a")
        self.rec("owner", "a", rows="A:West:boss:open")
        self.acquire("r", "term", Fault="offline", code="deferred")
        self.assertEqual(len(self.calls), 2)
        self.acquire("r", "term", Fault="lost", code="deferred")
        self.assertEqual(len(self.calls), 3)
        self.acquire("r", "term")
        self.acquire("s", "term", code="duplicate")
        self.rec("origin", "r", rows="a:term:x:maker:11:draft")
        self.split("old")
        self.rec("cancel", "r", "denied", Actor="foreign")
        self.rec("cancel", "r", Actor="maker")
        self.rec("line", "old", rows="r:1:1:1:straight:void:0:0")
        self.acquire("s", "term")
        self.acquire("t")
        self.sources.clear()
        self.rec("submit", "t", "empty")
        self.split("l", "t")
        self.rec("submit", "t")
        self.rec("return", "t", "deferred", Fault="lost")
        self.rec("return", "t")
        self.rec("line", "l", Version=1, rows="t:1:1:1:straight:planned:0")
        self.rec("submit", "t")
        self.rec("cut", "p", "pending", Day=1)
        self.rec("authorize", "t", "deferred", Key="m", Actor="boss", Fault="lost")
        self.assertEqual(
            self.signed["recognition", "t"],
            dict(
                Service="charter",
                Op="sign",
                ID="t",
                Ref="m",
                Site="A",
                Actor="boss",
                Key="recognition",
                Kind="report",
                Amount=7,
            ),
        )
        self.rec("return", "t", "signed")
        self.rec("authorize", "t", "disputed", Key="other", Actor="boss")
        self.rec("authorize", "t", Key="m", Actor="boss")
        self.rec("origin", "t", rows="a:trade:x:maker:7:active")

    def test_credit_and_closed_cut(self):
        self.rec("calendar", rows={"schema": "1:1:0:-"})
        for op in ("propose", "apply", "reject", "revision", "offer", "roll"):
            self.rec(op, "absent", "upgrade")
        self.acquire()
        self.split("b", kind="point", units=3)
        self.split("a", units=3)
        self.activate()
        self.rec("advance", Day=3)
        self.rec("deliver", "b", Day=2)
        self.rec("line", "b", Version=1, rows="r:1:1:3:point:delivered:3")
        self.rec("line", "b", rows="r:1:1:3:point:delivered:3:2")
        self.rec("cut", "drop", Day=1)
        self.rec("calculate", "x", Ref="drop", Key="b")
        self.rec("movement", "x", rows="drop:b:0:0:provisional")
        self.rec("seal", "drop", "incomplete")
        self.rec("abandon", "drop")
        self.rec("movement", "x", rows="drop:b:0:0:discarded")
        self.rec("cut", "p", Day=2)
        self.rec("calculate", "ea", Ref="p", Key="a")
        self.rec("calculate", "other", "duplicate", Ref="p", Key="a")
        self.rec("migrate")
        self.rec("migrate", code="conflict")
        self.rec("calendar", rows={"schema": "2:3:0:p"})
        self.rec("roll", "p", "conflict")
        for key, amount in (("tiny", 1), ("credit", 2), ("other", 3)):
            self.rec("propose", key, Ref="r", Actor="maker", Amount=amount)
        self.rec("apply", "credit", "pending", Actor="maker")
        self.rec("calculate", "eb", Ref="p", Key="b")
        self.rec("period", "p", rows="2:open:1:2")
        self.rec("position", "r", rows="7:0:7")
        self.rec("seal", "p")
        self.rec("position", "r", rows="7:5:2")
        self.rec("apply", "tiny", "small", Actor="boss")
        self.rec("revision", "r", rows="1:7:7")
        self.rec("line", "a", rows="r:1:1:3:straight:live:4:0")
        self.rec("apply", "credit", Actor="boss")
        self.rec("apply", "other", "stale", Actor="boss")
        self.rec("reject", "other", Actor="boss")
        self.rec("offer", "other", rows="r:maker:3:1:rejected")
        self.rec("revision", "r", rows="2:2:7")
        self.rec("position", "r", rows="2:5:-3")
        self.rec("cut", "next", Day=3)
        self.rec("calculate", "na", Ref="next", Key="a")
        self.rec("calculate", "nb", Ref="next", Key="b")
        self.rec("seal", "next")
        self.rec("position", "r", rows="2:2:0")
        self.rec("movement", "nb", rows="next:b:-2:1:final")
        self.rec("roll", "p", rows={"ea": "a:r:a:2", "eb": "a:r:b:3"})
        self.rec("roll", "next", rows={"na": "a:r:a:-1", "nb": "a:r:b:-2"})

    def test_limits_and_precedence(self):
        self.sources["treasury", "wire", "w"] = "f:0:2:1:m:k:a:sent"
        self.acquire("r", "transfer", "w", code="waiting")
        self.sources["treasury", "wire", "w"] = "f:1000001:2:1:m:k:a:final"
        self.acquire("r", "transfer", "w", code="invalid")
        self.acquire()
        for i in range(32):
            self.split(str(i))
        self.split("extra", units=366, code="invalid")
        self.split("extra", code="limit")
        self.rec("remove", "3")
        self.split("extra")
        self.rec("submit", "r", "small")
        self.rec("line", "3", rows="r:1:1:1:straight:removed:0:0")
        self.rec("line", "0", rows="r:1:1:1:straight:planned:0:0")
        for i in range(4, 32):
            self.rec("remove", str(i))
        self.rec("cut", "empty", Day=1)
        self.rec("submit", "r")
        self.rec("authorize", "r", "pending", Actor="wrong")
        self.rec("seal", "empty")
        self.rec("authorize", "r", "closed", Actor="boss")

    def test_matching_and_release(self):
        self.rec("migrate")
        self.rec("book", "b", Ref="B", Actor="boss")
        self.rec("book", "c", Ref="C", Actor="boss")
        self.acquire()
        self.acquire("i", "transfer", "w", "c")
        self.rec("revision", "i", rows="1:3:3")
        for key in ("r", "i"):
            self.split(key, key)
            self.activate(key)
        self.group("group", "g", Actor="auditor", Kind="EUR")
        self.group("open", "P", "empty", Ref="g", Key="p", Actor="prep")
        for key, book in (("z", "a"), ("A", "b"), ("m", "c")):
            self.group("member", key, Ref="g", Key=book, Amount=5000)
        self.group("member", "q", "duplicate", Ref="g", Key="a", Amount=0)
        self.group("open", "P", Ref="g", Key="p", Actor="prep")
        self.group("open", "Q", "duplicate", Ref="g", Key="p", Actor="prep")
        self.group("stake", "m", Amount=10000)
        self.group("exclude", "A")
        self.group("affiliation", "A", rows="g:b:B:East:5000:excluded")
        self.group(
            "perimeter",
            "P",
            rows={"z": "a:West:5000:0", "A": "b:East:5000:0", "m": "c:West:5000:0"},
        )
        self.group("gather", "P", "rate", Fault="offline")
        for key in ("A", "z", "m"):
            self.group("rate", "P", Ref=key, Amount=15000)
        self.group("gather", "P", "missing")
        self.rec("cut", "p", Day=1)
        for key in ("i", "r"):
            self.rec("calculate", key, Ref="p", Key=key)
        self.rec("seal", "p")
        self.group("gather", "P", "deferred", Fault="lost")
        self.group("imports", "P", rows={})
        self.group("gather", "P")
        self.group("imports", "P", rows={"i": "m:i:i:3:5:3", "r": "z:r:r:7:11:6"})
        self.group("classify", "P", "deferred", Ref="i", Fault="offline")
        self.group("pair", "P", Ref="i", rows={"i": "pending:-:-:-"})
        for key in ("i", "r"):
            self.group("classify", "P", Ref=key)
            self.group("classify", "P", "duplicate", Ref=key)
        self.group("match", "P", "domestic", Ref="i", Key="z", Actor="prep")
        self.group("match", "P", "separation", Ref="i", Key="A", Actor="prep")
        self.group("match", "P", "mismatch", Ref="i", Key="A", Actor="clerk", Amount=3)
        self.group("match", "P", Ref="i", Key="A", Actor="clerk", Amount=5)
        self.group("contest", "P", Ref="i")
        self.group("pair", "P", Ref="i", rows={"i": "disputed:w:A:clerk"})
        self.group("submit", "P", "incomplete")
        self.group("resolve", "P", "denied", Ref="i", Actor="prep")
        self.group("resolve", "P", Ref="i", Actor="auditor")
        self.group("submit", "P")
        first = {"West": "16:9:3:6", "East": "0:0:0:0"}
        self.group("report", "P", rows=first)
        self.group("certify", "P", "deferred", Ref="M", Actor="auditor", Fault="lost")
        self.assertEqual(
            self.signed["consolidation", "P"],
            dict(
                Service="charter",
                Op="sign",
                ID="P",
                Ref="M",
                Site="B",
                Actor="auditor",
                Key="consolidation",
                Kind="audit",
                Amount=2,
            ),
        )
        self.group("certify", "P", Ref="M", Actor="auditor")
        self.group("release", "P", Day=9)
        self.group("pack", "P", Version=1, rows="g:p:prep:released")
        self.group("pack", "P", rows="g:p:prep:released:9:1")
        self.rec("advance", Day=2)
        self.rec("propose", "credit", Ref="r", Amount=4, Actor="maker")
        self.rec("apply", "credit", Actor="boss")
        self.rec("cut", "q", Day=2)
        self.rec("calculate", "neg", Ref="q", Key="r")
        self.rec("calculate", "zero", Ref="q", Key="i")
        self.rec("seal", "q")
        self.group("exclude", "m")
        self.group("open", "Q", Ref="g", Key="q", Actor="prep")
        self.group("rate", "Q", Ref="z", Amount=15000)
        self.group("gather", "Q")
        self.group("imports", "Q", rows={"neg": "z:r:r:-3:-5:-3"})
        self.group("classify", "Q", Ref="neg")
        self.group("submit", "Q")
        self.group("certify", "Q", Ref="M", Actor="auditor")
        self.group("release", "Q", "invalid", Day=0)
        self.group("release", "Q", "stale", Day=9)
        self.group("release", "Q", Day=10)
        self.group("archive", "g", rows={"1": "P:p:9", "2": "Q:q:10"})
        self.group("variance", "Q", Ref="P", rows={"West": "-9", "East": "0"})
        self.group("variance", "P", "stale", Ref="Q")
        self.group("report", "P", rows=first)

    def test_empty_imports(self):
        self.group("group", "g", Actor="officer", Kind="USD")
        self.group("member", "m", Ref="g", Key="a", Amount=1)
        self.rec("cut", "q", Day=1)
        self.rec("seal", "q")
        self.group("open", "void", Ref="g", Key="q", Actor="prep")
        self.group("void", "void")
        self.group("open", "P", Ref="g", Key="q", Actor="prep")
        self.group("rate", "P", Ref="m", Amount=50000)
        self.group("gather", "P", "upgrade")
        self.rec("migrate")
        self.group("gather", "P")
        self.group("submit", "P")
        self.group("report", "P", rows={"West": "0:0:0:0"})
        self.group("certify", "P", Ref="M", Actor="officer")
        self.assertEqual(self.signed["consolidation", "P"]["Amount"], 1)
