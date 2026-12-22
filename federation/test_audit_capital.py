"""Contract-derived checks with local, independently committing peer doubles."""

import unittest

from federation.audit_capital import Review


class AuditCapital(unittest.TestCase):
    def setUp(self):
        self.model = Review(self.peer)
        self.calls = []
        self.signatures = {}
        self.rows = {
            ("charter", "unit", "U"): "C:S:10000:active",
            ("payroll", "payment", "P"): "Run:I:150:paid:W",
            ("customs", "payment", "P"): "D:W:50:A",
        }
        self.invoice(10)
        self.wire("W", 150)
        self.wire("V", 200)

    def invoice(self, paid, buyer="B", base=410, due=4, status="open", key="I"):
        self.rows["sales", "receivable", key] = (
            f"Sale:{buyer}:900:{base}:{due}:0:{paid}:0:{status}"
        )

    def wire(self, key, principal, state="final"):
        self.rows["treasury", "wire", key] = f"F:{principal}:7:40:M:N:A:{state}"

    def peer(self, request, origin):
        self.calls.append((request, origin))
        service, op, key = (request[k] for k in ("Service", "Op", "ID"))
        if (service, op) == ("charter", "sign"):
            self.assertEqual(request["Key"], origin)
            prior = self.signatures.setdefault((origin, key), request.copy())
            return {"Code": "ok" if prior == request else "disputed", "Rows": None}
        row = self.rows.get((service, op, key))
        if row is None:
            return {"Code": "missing", "Rows": None}
        return {"Code": "ok", "Rows": {key: row}}

    def check(self, service, op, identifier="", code="ok", rows=None, **kwargs):
        command = dict(Service=service, Op=op, ID=identifier, **kwargs)
        before = len(self.calls)
        expected = {identifier: rows} if isinstance(rows, str) else rows
        self.assertEqual(
            self.model.execute(command), {"Code": code, "Rows": expected}, command
        )
        self.assertLessEqual(len(self.calls) - before, 1)

    def f(self, *args, **kwargs):
        self.check("factor", *args, **kwargs)

    def c(self, *args, **kwargs):
        self.check("control", *args, **kwargs)

    def setup_line(self):
        self.f("line", "F", Site="U", Actor="A", Amount=250, Units=5000, Tax=100)
        self.f("cap", "D", Ref="F", Key="B", Amount=200)

    def apply(self, name="L", code="ok", key="I", **kwargs):
        self.f("application", name, code, Ref="D", Key=key, Actor="R", **kwargs)

    def approve(self, name="L", code="ok", amount=150, **kwargs):
        self.f("approve", name, code, Actor="A", Ref="N", Amount=amount, **kwargs)

    def fund(self):
        self.setup_line()
        self.apply()
        self.approve()
        self.f("fund", "L", Ref="W")

    def test_limits_reservations_and_signature_uncertainty(self):
        self.setup_line()
        self.f("portfolio", "F", rows={})
        self.f("cap", "E", "duplicate", Ref="F", Key="B", Amount=0)
        self.apply()
        self.f("revise", "F", Amount=250, Units=9000, Tax=0)
        self.f("freeze", "F")
        self.apply("X", "conflict")
        self.f("approve", "L", "denied", Actor="B", Ref="N")
        self.approve(code="conflict")
        self.f("thaw", "F")
        self.approve(code="invalid", amount=201)
        self.approve(code="deferred", Fault="offline")
        self.assertFalse(self.signatures)
        self.approve(code="deferred", Fault="lost")
        self.assertEqual(
            self.signatures["factor", "L"],
            dict(
                Service="charter",
                Op="sign",
                ID="L",
                Key="factor",
                Kind="release",
                Site="U",
                Ref="N",
                Actor="A",
                Amount=150,
            ),
        )
        self.f("facility", "F", rows="U:C:A:250:9000:0:available:0")
        self.approve(code="disputed", amount=100)
        self.approve()
        self.f("loan", "L", rows="D:I:R:410:10:4:5000:100:200:approved", Version=1)
        self.f("debtor", "D", rows="F:B:200:150")
        self.f("adjust", "D", "exposure", Amount=149)
        self.f("revise", "F", "limit", Amount=149, Units=200)
        self.apply("X", "duplicate")
        self.invoice(0, key="J")
        self.apply("X", key="J")
        self.approve("X", "limit")
        self.approve("X", "exposure", 100)
        self.f("withdraw", "L", Actor="R")
        self.apply("Y")
        self.f("decline", "Y", Actor="A")
        self.apply("Z")
        self.approve("X")
        self.f("adjust", "D", Amount=150)
        self.f("debtor", "D", rows="F:B:150:150")
        self.f("exposure", "X", "conflict")

    def test_receivable_validation_and_wire_proof(self):
        self.setup_line()
        self.f("application", "L", "separation", Ref="D", Key="I", Actor="A")
        self.invoice(410, buyer="C")
        self.apply(code="mismatch")
        self.invoice(410)
        self.apply(code="settled")
        self.invoice(0, due=1)
        self.apply(code="late")
        self.invoice(0, base=1_000_001)
        self.apply(code="invalid")
        self.invoice(0, base=1)
        self.apply(code="small")
        self.invoice(10, base=411)
        self.apply()
        self.approve()
        self.f("fund", "L", "missing", Ref="Z")
        self.wire("W", 151, "ready")
        self.f("fund", "L", "waiting", Ref="W")
        self.f("fund", "L", "mismatch", Ref="V")
        self.wire("W", 150)
        self.f("freeze", "F")
        self.f("fund", "L", Ref="W")
        self.f("loan", "L", rows="D:I:R:411:10:4:5000:100:200:live:150:W:1")

    def test_fee_priority_replay_recourse_and_surplus(self):
        self.fund()
        self.f("collect", "R", "unchanged", Ref="L")
        self.f("advance", Day=4)
        self.f("age", "L", "early")
        self.invoice(13, base=400)
        self.f("collect", "R", "mismatch", Ref="L")
        self.invoice(13)
        self.f("collect", "R", "deferred", Ref="L", Fault="lost")
        self.f("exposure", "L", rows="150:6:10:0:0")
        self.f("collect", "R", Ref="L")
        self.f("recovery", "R", rows="L:4:-:3:3:0:0")
        self.f("recourse", "R", "duplicate", Ref="L", Key="W")
        self.f("advance", Day=5)
        self.f("age", "L")
        self.f("recourse", "Q", "duplicate", Ref="L", Key="W")
        self.invoice(19)
        self.f("collect", "S", Ref="L")
        self.f("recovery", "S", rows="L:5:-:6:5:1:0")
        self.f("facility", "F", rows="U:C:A:250:5000:100:available:149")
        self.f("advance", Day=8)
        self.f("recourse", "Q", Ref="L", Key="V")
        self.f("recovery", "Q", rows="L:8:V:200:3:149:48")
        self.f("release", "L")
        self.f("advance", Day=60)
        self.f("exposure", "L", rows="0:0:19:48:0")
        self.f("portfolio", "F", rows={"L": "B:released:0:0:0"})
        self.f("debtor", "D", rows="F:B:200:0")
        self.apply("Y", "duplicate")

    def test_dispute_accrues_until_loss(self):
        self.fund()
        self.f("advance", Day=34)
        self.f("age", "L")
        self.f("contest", "L", Actor="R")
        self.f("collect", "Q", "conflict", Ref="L")
        self.f("uphold", "L", Actor="A")
        self.f("contest", "L", Actor="R")
        self.f("writeoff", "L", "separation", Actor="A")
        self.f("writeoff", "L", "early", Actor="X")
        self.f("advance", Day=35)
        self.f("writeoff", "L", Actor="X")
        self.f("advance", Day=365000)
        self.f("portfolio", "F", rows={"L": "B:writtenoff:0:0:218"})
        self.f("debtor", "D", rows="F:B:200:0")

    def evidence(self, name, kind, key, code="ok", ref="W", **kwargs):
        self.c("evidence", name, code, Actor="B", Ref=ref, Kind=kind, Key=key, **kwargs)

    def test_factor_evidence_and_local_faults(self):
        self.c("import", "W", Actor="B")
        self.c("import", "V", Actor="B")
        self.setup_line()
        self.apply()
        self.evidence("P", "advance", "L", "waiting")
        self.approve()
        self.f("fund", "L", Ref="W")
        self.evidence("P", "advance", "L", "deferred", Fault="offline")
        self.evidence("P", "advance", "L", "deferred", Fault="lost")
        self.evidence("P", "advance", "L", "mismatch", ref="V")
        self.evidence("P", "advance", "L", Version=1)
        self.invoice(12)
        self.f("collect", "R", Ref="L")
        self.evidence("K", "recourse", "R", "mismatch")
        self.f("advance", Day=5)
        self.f("age", "L")
        self.f("recourse", "K", Ref="L", Key="V")
        self.evidence("K", "recourse", "K", ref="V")
        self.c("statement", "W", rows="1:F:150:M:B:matched:1:150:0")
        self.c("statement", "V", rows="1:F:200:M:B:matched:1:200:0")
        self.c("period", rows={"current": "1:1:-"})

    def test_investigators_remediation_and_attestation(self):
        self.c("propose", "C", "empty", Actor="A")
        self.c("import", "W", Actor="B")
        self.c("propose", "C", "incomplete", Actor="A")
        self.c("statement", "W", rows="1:F:150:M:B:unmatched:0:0:-150")
        self.c("open", "I", Ref="W", Actor="J", Day=2)
        self.evidence("P", "payroll", "P")
        self.c("resolve", "I", Actor="J")
        self.evidence("D", "duty", "P")
        self.c("statement", "W", rows="1:F:150:M:B:flagged:2:200:50")
        self.c("open", "Q", Ref="W", Actor="K", Day=2)
        self.c("advance", Day=3)
        self.c("escalate", "Q", "early", Actor="T")
        self.c("advance", Day=5)
        self.c("escalate", "Q", "separation", Actor="K")
        self.c("escalate", "Q", Actor="T")
        self.c("case", "Q", rows="W:T:3:escalated")
        self.c("queue", rows={"Q": "W:3:2"})
        self.c("resolve", "Q", "variance", Actor="T")
        self.c("reject", "Q", "denied", Actor="K", Ref="D")
        self.c("reject", "Q", Actor="T", Ref="D")
        self.c("statement", "W", rows="1:F:150:M:B:investigating:1:150:0")
        self.c("resolve", "Q", Actor="T")
        self.c("queue", rows={})
        self.evidence("Z", "duty", "P", "duplicate")
        self.c("approve", "W", "remedy", Actor="O")
        self.c("action", "D", "separation", Ref="X", Actor="T")
        self.c("action", "D", Ref="X", Actor="A")
        self.c("ticket", "X", rows="D:A:1")
        self.c("proof", "D", rows="W:duty:P:50:referred:T")
        for actor in ("J", "K", "T", "M", "B"):
            self.c("approve", "W", "separation", Actor=actor)
        self.c("approve", "W", Actor="O")
        self.c("propose", "C", Actor="A")
        self.c("history", "C", "conflict")
        self.c("import", "V", "pending", Actor="B")
        self.c("abandon", "C", Actor="A")
        self.c("register", "C", rows="1:A:1:1:150:abandoned")
        self.c("propose", "S", Actor="A")
        self.c("seal", "S", "separation", Actor="B", Ref="N", Site="U")
        self.c("seal", "S", "deferred", Actor="E", Ref="N", Site="U", Fault="lost")
        self.c("period", rows={"current": "1:5:S"})
        self.assertEqual(
            self.signatures["control", "S"],
            dict(
                Service="charter",
                Op="sign",
                ID="S",
                Actor="E",
                Ref="N",
                Site="U",
                Key="control",
                Kind="audit",
                Amount=1,
            ),
        )
        self.c("seal", "S", Actor="E", Ref="N", Site="U")
        self.c("period", rows={"current": "2:5:-"})
        self.c("import", "W", "duplicate", Actor="B")
        self.c("import", "V", Actor="B")
        self.c(
            "history",
            "S",
            rows={"P": "W:payroll:150:accepted", "D": "W:duty:50:referred"},
        )
        self.c("register", "S", rows="1:A:1:1:150:sealed")

    def test_clock_boundaries_and_unknowns(self):
        for service in ("factor", "control"):
            self.check(service, "advance", code="stale")
            self.check(service, "advance", code="invalid", Day=365001)
            self.check(service, "advance", Day=365000)
            self.check(service, "Unknown", code="unknown")
