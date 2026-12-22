"""Contract examples for the independent outage and cover review."""

import unittest

from federation.audit_continuity import Review


class ContinuityTests(unittest.TestCase):
    def setUp(self):
        self.calls = []
        self.signatures = {}
        self.signing = True
        self.assets = {k: "P:C:U:9:Boss:active:1" for k in "ABCDE"}
        self.certificates = {
            "K": "W:power:80:current",
            "Short": "W:power:1:current",
            "Data": "W:data:80:current",
            "Old": "W:power:80:revoked",
        }
        self.wires = {}
        self.review = Review(self.peer)

    def peer(self, request, origin):
        self.calls.append((origin, request.copy()))
        operation = request["Service"], request["Op"]
        key = request["ID"]
        if operation == ("charter", "sign"):
            if key in self.signatures:
                code = "ok" if self.signatures[key] == request else "disputed"
            elif self.signing:
                self.signatures[key] = request.copy()
                code = "ok"
            else:
                code = "denied"
            return {"Code": code, "Rows": None}
        sources = {
            ("assets", "register"): self.assets,
            ("roster", "credential"): self.certificates,
            ("charter", "unit"): {"U": "C:S:300:active", "V": "C:S:200:active"},
            ("treasury", "wire"): self.wires,
        }
        value = sources[operation].get(key)
        if value is None:
            return {"Code": "missing", "Rows": None}
        return {"Code": "ok", "Rows": {key: value}}

    def check(self, service, op, key="", code="ok", rows=None, **fields):
        result = self.review.execute(dict(Service=service, Op=op, ID=key, **fields))
        if isinstance(rows, str):
            rows = {key: rows}
        self.assertEqual(result, {"Code": code, "Rows": rows}, (op, key, fields))

    def outage(self, *args, **kwargs):
        self.check("outage", *args, **kwargs)

    def cover(self, *args, **kwargs):
        self.check("cover", *args, **kwargs)

    def commission(self, site="A", rate=10, **fields):
        self.outage(
            "commission", site, Ref=site, Actor="C", Kind="power", Amount=rate, **fields
        )

    def incident(self, key="I", site="A"):
        self.outage("report", key, Ref=site, Kind="fire", Actor="R")
        self.outage("triage", key, Actor="C", Units=2)

    def repair(self, key="I", cost=5):
        self.outage("dispatch", key, Ref="W", Key="K")
        self.outage("begin", key, Ref="W")
        self.outage("restore", key, Ref="W", Amount=cost)
        self.outage("verify", key, Actor="V", Kind="pass")

    def policy(self, key="P", unit="U", end=1):
        self.cover("quote", key, Site=unit, Actor="U", Amount=20, Tax=5000, Units=2)
        self.cover("bind", key, Ref="M", Actor="B", Day=end)

    def test_graph_with_overlapping_causes_and_live_isolation(self):
        for key in "ABCDE":
            self.commission(key)
        for consumer, supplier in ("BA", "CA", "DB", "DC", "DA"):
            self.outage("depend", consumer, Ref=supplier)
        self.outage("critical", "A", rows={"B": "1", "C": "1", "D": "1"})
        self.outage("depend", "A", "cycle", Ref="D")
        self.outage("depend", "A", "cycle", Ref="A")
        self.outage("suspend", "D", "linked")
        self.outage("suspend", "A", "linked")
        self.incident("Z")
        self.outage("advance", Day=3)
        self.outage("overdue", rows={})
        self.incident("F", "B")
        self.outage("depend", "D", "duplicate", Ref="A")
        self.outage("depend", "E", "busy", Ref="D")
        self.outage("suspend", "B", "busy")
        self.outage("impact", rows={"A": "Z", "B": "F,Z", "C": "Z", "D": "F,Z"})
        self.outage("isolate", "D", Ref="A")
        self.outage("critical", "A", rows={"B": "1", "C": "1", "D": "2"})
        self.outage("advance", Day=5)
        self.outage("overdue", rows={"Z": "2"})
        self.outage("ledger", rows={"loss": "5:5:4:160"})
        self.outage("isolate", "D", Ref="B")
        self.outage("isolate", "D", Ref="C")
        self.outage("isolate", "D", "missing", Ref="C")
        self.outage("suspend", "D")
        self.outage("advance", Day=7)
        self.outage("ledger", rows={"loss": "7:4:3:220"})
        self.outage("facility", "D", rows="D:U:C:10:power:suspended:4")
        self.outage("critical", "D", "conflict")
        self.outage("reopen", "D")
        self.outage("critical", "D", rows={})

    def test_field_failures_and_worker_release(self):
        self.commission(Fault="offline", code="deferred")
        self.assertEqual(self.calls, [])
        self.commission(Fault="lost", code="deferred")
        self.assertEqual(
            self.calls, [("outage", {"Service": "assets", "Op": "register", "ID": "A"})]
        )
        self.outage("facility", "A", "missing")
        self.commission()
        self.commission("B")
        self.outage(
            "commission", "C", "duplicate", Ref="A", Actor="C", Amount=0, Kind="data"
        )
        self.incident()
        self.incident("J", "B")
        self.outage("advance", Day=24)
        self.outage("dispatch", "I", "mismatch", Ref="W", Key="Data")
        self.outage("dispatch", "I", "conflict", Ref="W", Key="Old")
        self.outage("dispatch", "I", Ref="W", Key="Short")
        self.outage("dispatch", "J", "busy", Ref="W", Key="K")
        self.outage("recall", "I", "denied", Actor="R")
        self.outage("recall", "I", Actor="C")
        self.outage("event", "I", rows="A:R:1:assessed:2:-:0:0")
        self.outage("advance", Day=25)
        self.outage("dispatch", "I", "expired", Ref="W", Key="Short")
        self.outage("dispatch", "I", Ref="W", Key="K")
        self.outage("begin", "I", Ref="W")
        self.outage("restore", "I", Ref="W", Amount=999999)
        self.outage("verify", "I", "separation", Actor="R", Kind="invalid")
        self.outage("verify", "I", Actor="V", Kind="retry")
        self.outage("restore", "I", "invalid", Ref="W", Amount=2)
        self.outage("restore", "I", Ref="W", Amount=1)
        self.outage("dispatch", "J", "busy", Ref="W", Key="K")
        self.outage("verify", "I", Actor="V", Kind="pass")
        self.repair("J")
        self.outage("advance", Day=1000000)
        self.outage("finding", "I", rows="A:U:1:25:22:1000000", Version=1)
        self.outage("finding", "I", rows="A:U:1:25:22:1000000:240")
        self.outage("impact", rows={})

    def test_signatures_survive_loss_and_access_changes(self):
        self.cover("quote", "P", Site="U", Actor="U", Amount=20, Tax=10000)
        terms = dict(Actor="B", Ref="M", Day=1)
        self.cover("bind", "P", "deferred", Fault="offline", **terms)
        self.assertFalse(self.signatures)
        self.cover("bind", "P", "deferred", Fault="lost", **terms)
        self.assertEqual(
            self.signatures["P"],
            dict(
                Service="charter",
                Op="sign",
                ID="P",
                Actor="B",
                Ref="M",
                Site="U",
                Key="cover",
                Kind="procure",
                Amount=20,
            ),
        )
        self.cover("policy", "P", rows="U:U:20:10000:0:quoted:0:0")
        self.signing = False
        self.cover("bind", "P", "disputed", Actor="Other", Ref="M", Day=1)
        self.cover("bind", "P", **terms)
        self.commission()
        self.incident()
        self.repair()
        self.cover("notify", "P", Ref="P", Actor="R", Key="I")
        self.cover("adjust", "P", Actor="A")
        self.cover("respond", "P", Actor="R", Kind="agree")
        self.cover("authorize", "P", "denied", Actor="B", Ref="M")
        self.signing = True
        self.cover("authorize", "P", "deferred", Actor="B", Ref="M", Fault="lost")
        self.assertEqual(
            self.calls[-1],
            (
                "cover",
                dict(
                    Service="charter",
                    Op="sign",
                    ID="p/P",
                    Actor="B",
                    Ref="M",
                    Site="U",
                    Key="cover",
                    Kind="receive",
                    Amount=5,
                ),
            ),
        )
        self.cover("claim", "P", rows="P:I:R:agreed:A:5:0:1")
        self.signing = False
        self.cover("authorize", "P", Actor="B", Ref="M")
        self.cover("claim", "P", rows="P:I:R:authorized:A:5:0:1")

    def test_calendar_boundaries_and_late_notification(self):
        self.policy()
        self.policy("Q", unit="V")
        self.commission()
        self.outage("advance", Day=24)
        self.incident()
        self.cover("notify", "N", "conflict", Actor="R", Key="I", Ref="P")
        self.outage("advance", Day=25)
        self.repair()
        self.cover("notify", "N", "mismatch", Actor="R", Key="I", Ref="Q")
        self.cover("notify", "N", "early", Actor="R", Key="I", Ref="P")
        self.cover("advance", Day=32)
        self.cover("lapse", "P")
        self.incident("J")
        self.repair("J")
        self.cover("notify", "N", "uncovered", Actor="R", Key="J", Ref="P")
        self.cover("notify", "N", "deferred", Actor="R", Key="I", Ref="P", Fault="lost")
        self.cover("claim", "N", "missing")
        self.cover("notify", "N", Actor="R", Key="I", Ref="P", Version=1)
        self.cover("loss", "N", rows="A:24:25:5:10")
        self.cover("withdraw", "N", Actor="R")
        self.cover("notify", "X", "duplicate", Actor="U", Key="I", Ref="Q")
        self.cover("close", "P")
        self.cover("statement", "P", rows="1:0:0:20:15")

    def test_revision_cap_and_partial_settlement(self):
        self.policy()
        self.commission()
        for hour, key in enumerate("IJKL", 1):
            self.incident(key)
            self.outage("advance", Day=hour * 4 + 1)
            self.repair(key)
            self.cover("notify", key, Ref="P", Key=key, Actor="R")
        self.cover("adjust", "I", Actor="A", Amount=10)
        self.cover("respond", "I", Actor="R", Kind="object")
        self.cover("exposure", "P", rows="7:0:13")
        self.cover("adjust", "J", Actor="B", Amount=40)
        self.cover("history", "J", rows={"1": "B:40:22:13"})
        self.cover("arbitrate", "I", "separation", Actor="A", Kind="revise")
        self.cover("arbitrate", "I", Actor="M", Kind="revise")
        self.cover("claim", "I", rows="P:I:R:reopened:A:0:0:1")
        self.cover("adjust", "I", Actor="B", Amount=41, code="invalid")
        self.cover("adjust", "I", Actor="B", Amount=16)
        self.cover("history", "I", rows={"1": "A:10:7:7", "2": "B:16:10:7"})
        for key in "KL":
            self.cover("adjust", key, Actor="A", Amount=10)
            self.cover("respond", key, Actor="R", Kind="object")
        self.cover("arbitrate", "K", Actor="M", Kind="deny")
        self.cover("arbitrate", "L", Actor="M", Kind="uphold")
        self.cover("authorize", "L", "empty", Actor="M", Ref="M")
        self.cover("clear", "L")
        self.cover("advance", Day=31)
        self.cover("lapse", "P")
        self.cover("close", "P", "early")
        self.cover("advance", Day=32)
        self.cover("close", "P", "pending")
        for key in "IJ":
            self.cover("respond", key, Actor="R", Kind="agree")
            self.cover("authorize", key, Actor="M", Ref="M")
        self.wires.update(
            X="F:4:3:5:A:M:B:posted", Y="F:3:0:5:A:M:B:final", Z="F:13:0:5:A:M:B:final"
        )
        self.cover("apply", "I", "waiting", Ref="X")
        self.wires["X"] = "F:4:3:5:A:M:B:final"
        self.cover("apply", "I", "deferred", Ref="X", Fault="lost")
        self.cover("payments", "I", rows={})
        self.cover("apply", "I", Ref="X")
        self.cover("apply", "J", "duplicate", Ref="X")
        self.cover("apply", "I", "excess", Ref="Z")
        self.cover("claim", "I", rows="P:I:R:partial:B:3:4:2")
        self.cover("exposure", "P", rows="16:4:0")
        self.cover("apply", "I", Ref="Y")
        self.cover("payments", "I", rows={"X": "4", "Y": "3"})
        self.cover("apply", "J", Ref="Z")
        self.cover("close", "P")
        self.cover("statement", "P", rows="4:1:20:0:180")
        self.cover("exposure", "P", rows="0:20:0")
