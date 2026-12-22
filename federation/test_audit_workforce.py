"""Contract examples with hand-computed weekly, hourly and cash results."""

import unittest

from federation.audit_workforce import Review


class WorkforceReviewTests(unittest.TestCase):
    def setUp(self):
        self.calls = []
        self.signatures = {}
        self.wires = {}
        self.model = Review(self.peer)
        self.roster("office", "O", Ref="U", Actor="B", Amount=1)
        self.worker("W", "I")

    def peer(self, c, origin):
        self.calls.append((origin, c))
        name = c["ID"]
        match c["Service"], c["Op"]:
            case "charter", "unit":
                row = "C:head:1000:active" if name != "X" else "Z:head:1000:active"
            case "charter", "sign":
                self.assertEqual(origin, c["Key"])
                old = self.signatures.setdefault((origin, name), c)
                return {"Code": "ok" if old == c else "disputed", "Rows": None}
            case "treasury", "wire":
                if name not in self.wires:
                    return {"Code": "missing", "Rows": None}
                principal, status = self.wires[name]
                row = f"F:{principal}:8:99:maker:mandate:approver:{status}"
            case _:
                self.fail(c)
        return {"Code": "ok", "Rows": {name: row}}

    def command(self, service, op, name, code="ok", rows=None, **fields):
        c = dict(Service=service, Op=op, ID=name, **fields)
        if isinstance(rows, str):
            rows = {fields["Ref"] if op == "slip" else name: rows}
        self.assertEqual(self.model.execute(c), {"Code": code, "Rows": rows}, c)

    def roster(self, op, name="", **kw):
        self.command("roster", op, name, **kw)

    def pay(self, op, name, **kw):
        self.command("payroll", op, name, **kw)

    def worker(self, name, actor):
        self.roster("person", name, Ref="O", Actor=actor, Amount=101, Units=1)
        self.roster("skill", name, Ref=name, Kind="Job", Day=365000)

    def offer(self, name, start, length, worker="W"):
        self.roster("shift", name, Ref="O", Kind="Job", Day=start, Units=length)
        self.roster("offer", name, Ref=worker)

    def work(self, name, start, length):
        self.offer(name, start, length)
        self.roster("publish", name, Actor="B")
        self.roster("advance", Day=start)
        self.roster("enter", name, Actor="I")
        self.roster("advance", Day=start + length)
        self.roster("exit", name, Actor="I")
        self.roster("approve", name, Actor="B", Ref="M")

    def test_lost_signature_and_frozen_terms(self):
        r = self.roster
        r("holiday", "O", Day=7)
        self.offer("S", 166, 6)
        r("publish", "S", Actor="B")
        r("holiday", "O", Day=8)
        r("revise", "W", Amount=200, Units=40)
        r("duty", "S", Version=1, rows="O:Job:166:172:W:published")
        r("duty", "S", rows="O:Job:166:172:W:published:101:1")
        r("advance", Day=167)
        r("enter", "S", Actor="I")
        r("time", "S", rows="167:0:0:0")
        r("exit", "S", Actor="I", code="early")
        r("suspend", "W")
        r("advance", Day=175)
        r("exit", "S", Actor="I")
        r("time", "S", rows="167:172:5:2")
        r("approve", "S", Actor="B", Ref="M", Fault="offline", code="deferred")
        self.assertFalse(self.signatures)
        r("approve", "S", Actor="B", Ref="M", Fault="lost", code="deferred")
        self.assertEqual(
            self.signatures["roster", "S"],
            dict(
                Service="charter",
                Op="sign",
                ID="S",
                Ref="M",
                Site="U",
                Actor="B",
                Key="roster",
                Kind="employ",
                Amount=5,
            ),
        )
        r("record", "S", code="conflict")
        r("amend", "S", Actor="I", Day=168, Units=4)
        r("approve", "S", Actor="B", Ref="M", code="disputed")
        r("amend", "S", Actor="I", Day=167, Units=5)
        r("approve", "S", Actor="B", Ref="M")
        r("record", "S", Version=1, rows="W:O:U:C:I:167:172:101:1")
        r("record", "S", rows="W:O:U:C:I:167:172:101:1:11000")
        r("week", "W", Day=1, rows={"S": "2:2"})
        r("week", "W", Day=2, rows={"S": "3:0"})
        p = self.pay
        p("enroll", "I", Ref="W")
        for week, expected in [(1, "167:169:101:1:11"), (2, "169:172:101:1:000")]:
            run = str(week)
            p("run", run, Ref="C", Actor="P", Day=week)
            p("verify", run, Ref="I", rows="0:1:0:0")
            p("import", run, Ref=run, Key="S", Version=1)
            p("source", run, rows=f"{run}:S:I:{expected}:included")
            p("verify", run, Ref="I", rows="1:0:0:0")

    def test_publication_boundaries_and_precedence(self):
        r = self.roster
        self.worker("Z", "J")
        r("office", "Other", Ref="X", Amount=1, Actor="B")
        r("shift", "X", Ref="Other", Kind="Job", Day=10, Units=2)
        r("offer", "X", Ref="W", code="mismatch")
        r("request", "L", Ref="W", Day=12, Units=1)
        r("decide", "L", Actor="wrong", Kind="wrong", code="denied")
        r("decide", "L", Actor="B", Kind="grant")
        self.offer("A", 5, 10)
        r("publish", "A", Actor="B", code="absent")
        r("withdraw", "L")
        r("publish", "A", Actor="B")
        self.offer("Overlap", 14, 2)
        r("publish", "Overlap", Actor="B", code="overlap")
        self.offer("Rest", 24, 2)
        r("publish", "Rest", Actor="B", code="rest")
        self.offer("Next", 25, 2)
        r("publish", "Next", Actor="B")
        self.offer("Busy", 14, 2, "Z")
        r("publish", "Busy", Actor="B", code="capacity")
        r("limit", "O", Amount=2)
        r("publish", "Busy", Actor="B")
        r("limit", "O", Amount=1, code="capacity")
        r("load", "O", Day=15, rows={"Busy": "Z:Job:published"})
        r("cancel", "Busy")
        r("limit", "O", Amount=1)
        r("duty", "Busy", rows="O:Job:14:16:Z:cancelled:101:1")
        r("invalidate", "W")
        r("advance", Day=5)
        r("enter", "A", Actor="I", code="credential")
        r("advance", Day=15)
        r("miss", "A")
        r("load", "O", Day=10, rows={})

    def test_weekly_limit_and_last_partial_week(self):
        for i in range(5):
            self.offer(str(i), 1 + 22 * i, 12)
            self.roster("publish", str(i), Actor="B")
        self.offer("cross", 168, 12)
        self.roster("publish", "cross", Actor="B", code="hours")
        self.roster("cancel", "4")
        self.roster("publish", "cross", Actor="B")
        self.roster(
            "shift", "end", Ref="O", Day=1000000, Kind="Job", Units=2, code="invalid"
        )
        self.work("end", 999999, 1)
        self.roster("week", "W", Day=5953, rows={"end": "1:0"})
        self.roster("week", "W", Day=5954, code="invalid")

    def test_calculation_order_rounding_and_recalculation(self):
        self.work("Z", 2, 2)
        self.roster("revise", "W", Amount=103, Units=3)
        self.roster("holiday", "O", Day=2)
        self.work("A", 25, 2)
        p = self.pay
        p("enroll", "I", Ref="W", Tax=5000, Fault="lost", code="deferred")
        p("profile", "I", code="missing")
        p("enroll", "I", Ref="W", Tax=5000)
        p("run", "R", Ref="C", Actor="P", Day=1)
        p("calculate", "R", code="empty")
        p("import", "a", Ref="R", Key="A", Fault="offline", code="deferred")
        p("import", "a", Ref="R", Key="A")
        p("import", "b", Ref="R", Key="A", Fault="lost", code="duplicate")
        p("drop", "a")
        p("import", "b", Ref="R", Key="A")
        p("import", "c", Ref="R", Key="Z")
        p("block", "I")
        p("calculate", "R", code="blocked")
        p("unblock", "I")
        p("calculate", "R")
        # 101 + 152 + 206 + 258. Withholding rounds 358.5 to 359.
        p("slip", "R", Ref="I", rows="4:2:2:717:359:358:0:358")
        p("change", "I", Tax=10000, Amount=2)
        p("slip", "R", Ref="I", Version=1, rows="4:2:2:717:359:358")
        p("reopen", "R")
        p("slip", "R", Ref="I", code="missing")
        p("summary", "R", rows="C:1:P:collecting:0:0:0:0")
        p("calculate", "R")
        p("void", "R")
        p("slip", "R", Ref="I", rows="4:2:2:717:715:2:0:2")
        p("run", "replacement", Ref="C", Actor="P", Day=1)
        p("liability", "C", rows={})

    def test_reservations_and_wire_recovery(self):
        self.work("S", 2, 2)
        p = self.pay
        p("enroll", "I", Ref="W", Tax=10000, Amount=200)
        p("run", "R", Ref="C", Actor="P", Day=1)
        p("import", "a", Ref="R", Key="S")
        p("calculate", "R")
        p("submit", "R")
        p(
            "authorize",
            "R",
            Site="U",
            Ref="M",
            Actor="P",
            Fault="lost",
            code="separation",
        )
        p("authorize", "R", Site="U", Ref="M", Actor="A", Fault="lost", code="deferred")
        p("liability", "C", rows={})
        p("authorize", "R", Site="U", Ref="M", Actor="A")
        self.assertEqual(self.signatures["payroll", "R"]["Amount"], 1)
        p("release", "one", Ref="R", Key="I", Amount=80)
        p("release", "two", Ref="R", Key="I", Amount=121, code="balance")
        p("release", "two", Ref="R", Key="I", Amount=120)
        p("cancel", "two")
        p("payment", "two", rows="R:I:120:cancelled:-")
        p("liability", "C", rows={"R": "1:200:80:53"})
        p("confirm", "one", Ref="w", code="missing")
        self.wires["w"] = (120, "pending")
        p("confirm", "one", Ref="w", code="waiting")
        self.wires["w"] = (120, "final")
        p("confirm", "one", Ref="w", code="mismatch")
        self.wires["x"] = (80, "final")
        p("confirm", "one", Ref="x", Fault="lost", code="deferred")
        p("payment", "one", rows="R:I:80:pending:-")
        p("confirm", "one", Ref="x")
        p("release", "three", Ref="R", Key="I", Amount=120)
        p("confirm", "three", Ref="x", Fault="offline", code="duplicate")
        p("close", "R", code="balance")
        p("liability", "C", rows={"R": "1:120:120:53"})
        p("confirm", "three", Ref="w")
        p("close", "R")
        p("slip", "R", Ref="I", rows="2:1:0:253:53:200:200:0")
        p("summary", "R", rows="C:1:P:closed:1:253:53:200")
        p("liability", "C", rows={"R": "1:0:0:53"})
