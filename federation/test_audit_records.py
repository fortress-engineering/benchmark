"""Offline contract examples for the independent records oracle."""

import unittest

from federation.audit_records import Review


class RecordsTest(unittest.TestCase):
    def setUp(self):
        self.calls = []
        self.signatures = {}
        self.sources = {
            ("charter", "unit"): "Co:boss:100:active",
            ("payroll", "summary"): "Co:8:staff:closed:4:100:19:81",
            ("customs", "declaration"): "I:S:O:closed:10:2:6:7:1",
            ("control", "register"): "8:staff:5:3:120:sealed",
            ("factor", "exposure"): "0:0:90:5:10",
        }
        self.oracle = Review(self.peer)

    def peer(self, command, origin):
        self.calls.append((origin, command))
        key = command["ID"]
        if command["Op"] == "sign":
            self.assertEqual(command["Service"], "charter")
            self.assertEqual(origin, command["Key"])
            signed = self.signatures.setdefault((origin, key), command)
            return {"Code": "ok" if signed == command else "disputed", "Rows": None}
        row = self.sources[command["Service"], command["Op"]]
        if row is None:
            return {"Code": "missing", "Rows": None}
        return {"Code": "ok", "Rows": {key: row}}

    def check(self, operation, key="", code="ok", rows=None, **fields):
        service, op = operation.split(".")
        command = dict(Service=service, Op=op, ID=key, **fields)
        if isinstance(rows, str):
            rows = {key: rows}
        self.assertEqual(
            self.oracle.execute(command), {"Code": code, "Rows": rows}, command
        )

    def draft(self, modern=False):
        self.check("filing.enroll", "S", Ref="U", Actor="O")
        if modern:
            self.check("filing.modernize", "S")
        self.check("filing.open", "R", Ref="S", Day=8, Actor="P")

    def include(self, item, kind="wages", source="W", filing="R", code="ok", **fields):
        self.check(
            "filing.include", item, code, Ref=filing, Key=source, Kind=kind, **fields
        )

    def accept(self, filing="R"):
        self.check("filing.submit", filing)
        self.check("filing.sign", filing, Actor="O", Ref="M")
        self.check("filing.send", filing)
        self.check("bureau.accept", filing)
        self.check("filing.poll", filing)

    def test_lost_receipt_before_rejection_and_retry(self):
        self.check("bureau.receive", "R", "forbidden")
        self.draft()
        self.include("I")
        self.check("filing.submit", "R")
        self.check("filing.sign", "R", "denied", Actor="P", Ref="M", Fault="lost")
        self.check("filing.sign", "R", "deferred", Actor="O", Ref="M", Fault="offline")
        self.assertFalse(self.signatures)
        self.check("filing.sign", "R", "deferred", Actor="O", Ref="M", Fault="lost")
        self.assertEqual(
            self.signatures[("filing", "R")],
            dict(
                Service="charter",
                Op="sign",
                ID="R",
                Ref="M",
                Actor="O",
                Site="U",
                Key="filing",
                Kind="report",
                Amount=1,
            ),
        )
        self.check("filing.sign", "R", "disputed", Actor="O", Ref="N")
        self.check("filing.sign", "R", Actor="O", Ref="M")
        self.check("filing.send", "R", "deferred", Fault="offline")
        self.check("bureau.inspect", "R", "missing")
        self.check("filing.send", "R", "deferred", Fault="lost")
        self.check("bureau.inspect", "R", rows="S:1:1:1,S,1,8,-,1;wages,W,100,19")
        self.check("filing.filing", "R", rows="S:8:P:-:signed", Version=1)
        self.check("bureau.refuse", "R", Kind="bad")
        self.check("bureau.accept", "R", "conflict")
        self.check("filing.send", "R")
        self.check("filing.poll", "R", "deferred", Fault="lost")
        self.check("filing.filing", "R", rows="S:8:P:-:pending:1:1:-")
        self.check("filing.poll", "R")
        self.check("filing.filing", "R", rows="S:8:P:-:rejected:1:1:bad")
        self.check("filing.open", "T", "duplicate", Ref="S", Actor="P", Day=8)
        self.check("filing.void", "R")
        self.check("filing.payload", "R", rows="1,S,1,8,-,1;wages,W,100,19")
        self.check("filing.open", "T", Ref="S", Actor="P", Day=8)
        self.check("filing.chain", "R", rows={"T": "-:0:draft"})
        self.check("filing.sender", "S", rows="U:Co:O:enabled:1:1")

    def test_revision_history_and_protocol_freeze(self):
        self.draft()
        self.check("filing.modernize", "S")
        self.check("filing.suspend", "S")
        self.include("A", "credit", code="upgrade")
        self.include("A")
        self.include("B", "imports", "X")
        self.accept()
        self.check("filing.amend", "N", "conflict", Ref="R", Actor="P")
        self.check("filing.restore", "S")
        self.check("filing.amend", "N", "separation", Ref="R", Actor="O")
        self.check("filing.amend", "N", Ref="R", Actor="P")
        self.check("filing.amend", "D", "duplicate", Ref="R", Actor="P")
        self.check("filing.effective", "S", Day=8, rows="R:1:1")
        self.include("C", "credit", "L", "N")
        self.include("D", "clearing", "Q", "N")
        self.include("F", "wages", "W", "N")
        self.include("E", "wages", "Z", "N")
        self.accept("N")
        self.check("filing.effective", "S", Day=8, rows="N:2:2")
        self.check(
            "filing.payload", "R", rows="1,S,1,8,-,2;imports,X,8,1;wages,W,100,19"
        )
        self.check(
            "filing.payload",
            "N",
            rows="2,S,2,8,R,4;clearing,Q,120,3,D;"
            "credit,L,90,10,C;wages,W,100,19,F;wages,Z,100,19,E",
        )
        self.check("filing.delta", "R", "conflict")
        self.check("filing.amend", "T", Ref="N", Actor="P")
        self.include("G", filing="T")
        self.accept("T")
        self.check(
            "filing.delta",
            "N",
            rows={
                "clearing": "120:3",
                "credit": "90:10",
                "wages": "100:19",
                "imports": "-8:-1",
            },
        )
        self.check(
            "filing.chain",
            "T",
            rows={"R": "-:1:superseded", "N": "R:2:superseded", "T": "N:3:accepted"},
        )

    def test_sources_and_validation_precedence(self):
        self.sources["charter", "unit"] = "Co:boss:100:halted"
        self.check("filing.enroll", "S", "conflict", Ref="U", Actor="O")
        self.sources["charter", "unit"] = "Co:boss:100:active"
        self.draft()
        self.check("filing.totals", "R", rows={})
        self.check("filing.submit", "R", "empty")
        self.check("filing.effective", "S", "missing", Day=8)
        self.include("I", "other", code="invalid", Fault="offline")
        self.sources["payroll", "summary"] = None
        self.include("I", code="missing")
        self.sources["payroll", "summary"] = "Other:8:P:draft:0:0:0:0"
        self.include("I", code="waiting")
        self.sources["payroll", "summary"] = "Co:1:P:closed:0:0:0:0"
        self.include("I", code="mismatch")
        self.sources["control", "register"] = "7:P:1:0:1:sealed"
        self.include("I", "clearing", code="mismatch")
        self.sources["factor", "exposure"] = "0:1:5:6:7"
        self.include("I", "credit", code="waiting")
        self.sources["customs", "declaration"] = "I:S:O:closed:10:1000000000000:1:0:1"
        self.include("I", "imports", code="invalid")
        self.sources["customs", "declaration"] = "I:S:O:closed:10:999999999:1:0:1"
        self.include("I", "imports", code="upgrade")
        self.sources["customs", "declaration"] = "I:S:O:closed:10:999999999:0:0:1"
        self.include("I", "imports")
        self.include("J", "imports", code="duplicate", Fault="lost")
        self.check("filing.remove", "I")
        self.include("J", "imports")
        self.check("filing.item", "I", rows="R:imports:W:999999999:1:removed")
        self.check("filing.totals", "R", rows={"imports": "1:999999999:1"})

    def test_size_limit_and_large_totals(self):
        self.draft(True)
        self.sources["payroll", "summary"] = "Co:8:P:closed:1:1000000000000:0:0"
        for i in range(65):
            self.include(str(i), source=str(i))
        self.check("filing.submit", "R", "limit")
        self.check("filing.payload", "R", "conflict")
        self.check("filing.remove", "0")
        self.check("filing.submit", "R")
        self.check("filing.totals", "R", rows={"wages": "64:64000000000000:0"})
        self.check("filing.remove", "1", "conflict")
        self.check("filing.sign", "R", Ref="M", Actor="O")
        self.check("filing.send", "R")
        self.check("filing.poll", "R", "waiting")
        self.check("bureau.status", "R", rows="pending:-")

    def vault(self, modern=True):
        self.draft(modern)
        self.include("B", source="b")
        self.include("A", source="a")
        self.include("C", "imports", "T")
        self.check("disclosure.collection", "V", Site="U", Actor="K", Day=3)
        self.check("disclosure.capture", "D", "waiting", Ref="V", Key="R")
        self.accept()
        self.check("disclosure.capture", "D", Ref="V", Key="R")
        self.check("disclosure.lock", "V")
        self.check("disclosure.fetch", "D", "deferred", Fault="lost")
        self.check("disclosure.document", "D", rows=f"V:R:S:8:{1 + modern}:indexed:0:0")
        self.check("disclosure.fetch", "D")
        self.check("disclosure.unlock", "V")
        self.check("disclosure.capture", "E", "duplicate", Ref="V", Key="R")

    def request(self, key, kind="full", views=1):
        self.check(
            "disclosure.request", key, Actor="A", Ref="D", Day=4, Units=views, Kind=kind
        )

    def activate(self, key, kind="full", views=1):
        self.request(key, kind, views)
        self.check("disclosure.review", key, Actor="K")
        self.check("disclosure.sign", key, Actor="B", Ref="M")

    def test_summary_and_full_tickets(self):
        self.vault()
        self.activate("Q", "summary", 2)
        self.assertEqual(
            self.signatures["disclosure", "Q"],
            dict(
                Service="charter",
                Op="sign",
                ID="Q",
                Ref="M",
                Site="U",
                Actor="B",
                Key="disclosure",
                Kind="audit",
                Amount=2,
            ),
        )
        self.check("disclosure.view", "T", "denied", Ref="Q", Actor="K")
        self.check("disclosure.view", "T", Ref="Q", Actor="A")
        self.check("disclosure.view", "T", "duplicate", Ref="Q", Actor="A")
        self.check("disclosure.view", "U", Ref="Q", Actor="A")
        self.check("disclosure.view", "X", "conflict", Ref="Q", Actor="A")
        self.check("disclosure.read", "T", "denied", Actor="K")
        for _ in range(2):
            self.check(
                "disclosure.read",
                "T",
                Actor="A",
                rows={"wages": "2:200:38", "imports": "1:8:1"},
            )
        self.check("disclosure.access", "Q", rows="D:A:summary:4:2:2:spent")
        self.activate("F", views=2)
        self.check("disclosure.view", "X", Ref="F", Actor="A")
        self.check(
            "disclosure.read",
            "X",
            Actor="A",
            rows="2,S,1,8,-,3;imports,T,8,1,C;wages,a,100,19,A;wages,b,100,19,B",
        )
        self.check("disclosure.revoke", "F", Actor="K")
        self.check("disclosure.read", "X", "conflict", Actor="A")
        self.check("disclosure.advance", Day=2)
        self.check("disclosure.read", "X", "expired", Actor="A")

    def test_holds_pending_requests_and_erase(self):
        self.vault(False)
        self.check("disclosure.extend", "D", "invalid", Day=0)
        self.check("disclosure.extend", "D", "stale", Day=4)
        self.check("disclosure.extend", "D", Day=6)
        self.check("disclosure.hold", "H", "separation", Ref="D", Actor="K")
        self.check("disclosure.hold", "H", Ref="D", Actor="X")
        self.check("disclosure.hold", "J", Ref="D", Actor="Y")
        self.check("disclosure.release", "H", "denied", Actor="Y")
        self.check("disclosure.release", "H", Actor="X")
        self.check("disclosure.restriction", "H", rows="D:X:released")
        self.check("disclosure.document", "D", rows="V:R:S:8:1:stored:6:1")
        self.activate("F", views=2)
        self.check("disclosure.view", "T", Ref="F", Actor="A")
        self.request("Q")
        self.request("R")
        self.check("disclosure.review", "Q", Actor="K")
        self.check("disclosure.sign", "Q", "separation", Actor="A", Ref="M")
        self.check("disclosure.advance", Day=6)
        self.check("disclosure.nominate", "D", "early", Actor="K")
        self.check("disclosure.advance", Day=7)
        self.check("disclosure.nominate", "D", "held", Actor="K")
        self.check("disclosure.release", "J", Actor="Y")
        self.check("disclosure.view", "U", "expired", Actor="A", Ref="F")
        self.check("disclosure.sign", "Q", "expired", Actor="A", Ref="M")
        self.check("disclosure.review", "R", "expired", Actor="K")
        for key in ("Q", "F", "R"):
            self.check("disclosure.nominate", "D", "pending", Actor="K")
            self.check("disclosure.expire", key)
        self.check("disclosure.nominate", "D", Actor="K")
        self.check("disclosure.inventory", "V", rows="U:K:3:open:1:0")
        self.check("disclosure.hold", "Z", "conflict", Ref="D", Actor="X")
        self.check("disclosure.rescue", "D", Actor="X")
        self.check("disclosure.nominate", "D", Actor="K")
        self.check("disclosure.erase", "D", "separation", Actor="K")
        self.check("disclosure.erase", "D", Actor="X")
        self.check("disclosure.inventory", "V", rows="U:K:3:open:0:1")
        self.check("disclosure.audit", "D", rows={"T": "F:A:full:1"})
        self.check("disclosure.document", "D", rows="V:R:S:8:1:erased:6:0")
        self.check(
            "filing.payload",
            "R",
            rows="1,S,1,8,-,3;imports,T,8,1;wages,a,100,19;wages,b,100,19",
        )

    def test_missing_unknown_and_reject(self):
        self.check("filing.sign", "X", "missing", Fault="lost")
        self.check("disclosure.read", "X", "missing")
        self.check("bureau.Receive", "X", "unknown")
        self.check("disclosure.advance", code="stale", Day=0)
        self.check("disclosure.advance", code="invalid", Day=365001)
        self.vault()
        self.request("Q")
        self.check("disclosure.expire", "Q", "early")
        self.check("disclosure.reject", "Q", "denied", Actor="A")
        self.check("disclosure.reject", "Q", Actor="K")
        self.check("disclosure.access", "Q", rows="D:A:full:4:1:0:rejected")

    def test_internal_receipt_validation(self):
        receipt = dict(
            Service="bureau",
            Op="receive",
            ID="R",
            Ref="S",
            Amount=1,
            Version=1,
            SKU="1,S,1,8,-,1;wages,W,100,19",
        )

        def receive(code, **changes):
            result = self.oracle._route(receipt | changes, "filing")
            self.assertEqual(result, {"Code": code, "Rows": None})

        receive("ok")
        receive("disputed", Version=0)
        receive("disputed", SKU="changed")
        receive("invalid", ID="B", Version=3)
        receive("duplicate", ID="B")
        self.check("bureau.inspect", "B", "missing")
        self.check("bureau.accept", "R")
        receive("ok")
        self.check("bureau.status", "R", rows="accepted:-")

    def test_bad_payload_does_not_start_retention(self):
        self.draft()
        self.include("I")
        self.accept()
        self.check("disclosure.collection", "V", Site="U", Actor="K", Day=3)
        self.check("disclosure.capture", "D", Ref="V", Key="R")
        # Inject malformed source evidence unreachable through public commands.
        source = self.oracle.returns["R"]
        valid = source.payload
        for header in (
            "1,S",
            "1,S,1,8,-,0",
            "2,S,1,8,-,1",
            "1,Z,1,8,-,1",
            "1,S,1,9,-,1",
            "1,S,1,8,-,2",
        ):
            source.payload = header + ";wages,W,100,19"
            self.check("disclosure.fetch", "D", "corrupt")
            self.check("disclosure.document", "D", rows="V:R:S:8:1:indexed:0:0")
        source.payload = valid
        self.check("disclosure.advance", Day=3)
        self.check("disclosure.fetch", "D")
        self.check("disclosure.document", "D", rows="V:R:S:8:1:stored:6:0")
