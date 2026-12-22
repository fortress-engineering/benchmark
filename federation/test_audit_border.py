"""Contract examples and interruption histories for the border review."""

import unittest

from .audit_border import Review


class BorderTest(unittest.TestCase):
    def setUp(self):
        self.expected = []
        self.model = Review(self.contact)

    def contact(self, command, origin):
        self.assertTrue(self.expected, (origin, command))
        caller, message, code, value = self.expected.pop(0)
        self.assertEqual((origin, command), (caller, message))
        return {"Code": code, "Rows": None if value is None else {message["ID"]: value}}

    def tearDown(self):
        self.assertEqual(self.expected, [])

    def expect(self, caller, service, op, name, code="ok", value=None, **terms):
        self.expected.append(
            (caller, dict(Service=service, Op=op, ID=name, **terms), code, value)
        )

    def command(self, service, op, name="", code="ok", rows=None, **fields):
        if isinstance(rows, str):
            rows = {name: rows}
        message = dict(Service=service, Op=op, ID=name, **fields)
        self.assertEqual(
            self.model.execute(message), {"Code": code, "Rows": rows}, message
        )

    def customs(self, *args, **kwargs):
        self.command("customs", *args, **kwargs)

    def transit(self, *args, **kwargs):
        self.command("transit", *args, **kwargs)

    def account(self):
        self.expect("customs", "charter", "unit", "U", value="Corp:Boss:10:active")
        self.customs("importer", "I", Ref="U", Actor="B")
        self.customs("bond", "Z", Ref="I", Amount=100, Day=2)

    def manifest(self, name="M", item="G"):
        self.customs("manifest", name, Ref="I", Site="S", Kind="FR", Actor="B")
        self.customs("goods", item, Ref=name, SKU="X", Units=10, Amount=5)

    def cleared(self):
        self.account()
        self.manifest()
        self.customs("tariff", "A", SKU="X", Kind="FR", Day=1)
        self.customs("file", "M", Key="Z")
        self.customs("inspect", "M", Actor="N", Kind="clear")
        self.expect(
            "customs",
            "charter",
            "sign",
            "M",
            Key="customs",
            Site="U",
            Ref="K",
            Kind="inspect",
            Actor="V",
            Amount=1,
        )
        self.customs("authorize", "M", Key="K", Actor="V")

    def inbound(self, qty=10):
        self.cleared()
        self.customs("permit", "D", Ref="G", Units=qty)
        self.customs("consign", "D")
        self.expect(
            "customs", "warehouse", "receive", "B~D", Site="S", SKU="X", Units=qty
        )
        self.customs("unload", "D")

    def ready(self):
        self.inbound()
        self.transit("register", "B", Ref="D", SKU="X", Site="S", Units=10)
        self.transit("validate", "B")
        self.transit("admit", "B")
        self.transit("license", "L", Kind="DE", SKU="X", Day=2, Units=8)
        self.transit("carrier", "C", Actor="Disp", Amount=8)

    def test_precedence_and_peer_faults(self):
        for send in (self.customs, self.transit):
            send("Advance", code="unknown")
            send("advance", Day=-9, code="stale")
            send("advance", Day=365001, code="invalid")
            send("advance", Day=365000)
        self.customs("identity", "I", "missing")
        for fault, reply, expected in (
            ("offline", "", "deferred"),
            ("lost", "missing", "deferred"),
            ("", "missing", "missing"),
            ("", "ok", "conflict"),
        ):
            if reply:
                self.expect(
                    "customs",
                    "charter",
                    "unit",
                    "U",
                    reply,
                    "Corp:Boss:10:halted" if reply == "ok" else None,
                )
            self.customs("importer", "I", expected, Actor="B", Ref="U", Fault=fault)
            self.customs("identity", "I", "missing")
        self.expect("customs", "charter", "unit", "U", value="Corp:Boss:10:active")
        self.customs("importer", "I", Ref="U", Actor="B")
        self.customs("importer", "I", "duplicate", Ref="U", Actor="B", Fault="offline")
        self.customs("identity", "I", rows="U:Corp:B:licensed")
        self.customs("summary", "I", rows={})
        self.customs("suspend", "I")
        self.customs("identity", "I", rows="U:Corp:B:suspended")
        self.customs("bond", "Z", "conflict", Ref="I", Day=1, Amount=0)
        self.customs(
            "manifest", "M", "conflict", Ref="I", Actor="X", Kind="FR", Site="S"
        )
        self.customs("license", "I")
        self.customs("manifest", "M", "denied", Ref="I", Actor="X", Kind="FR", Site="S")

    def test_filing_rollback_and_surety(self):
        self.account()
        self.manifest()
        self.customs("tariff", "A", SKU="X", Kind="FR", Amount=1000, Tax=2500, Day=1)
        self.customs("tariff", "B", "duplicate", SKU="X", Kind="FR", Day=1)
        self.customs("tariff", "B", SKU="X", Kind="FR", Amount=10000, Tax=10000, Day=2)
        self.customs("quote", "Q", SKU="X", Kind="FR", Amount=5, rows="A:1:2:3")
        self.customs("goods", "Y", Ref="M", SKU="Y", Units=1, Amount=40)
        self.customs("file", "M", "missing", Key="Z")
        self.customs("item", "G", rows="M:X:10:5:listed:-:0:0:0:0")
        self.customs("coverage", "Z", rows="I:100:2:0")
        self.customs("tariff", "Y", SKU="Y", Kind="FR", Amount=10000, Tax=10000, Day=1)
        self.customs("file", "M", "limit", Key="Z")
        self.customs("remove", "Y")
        self.customs("ban", "FR")
        self.customs("ban", "FR", "conflict")
        self.customs("quote", "Q", "embargo", SKU="X", Kind="FR", Amount=0)
        self.customs("file", "M", "embargo", Key="Z")
        self.customs("lift", "FR")
        self.customs("file", "M", Key="Z")
        self.customs("coverage", "Z", rows="I:100:2:3")
        self.customs("advance", Day=2)
        self.customs("quote", "Q", SKU="X", Kind="FR", Amount=5, rows="B:5:10:15")
        self.manifest("M2", "G2")
        self.customs("file", "M2", Key="Z")
        self.customs("coverage", "Z", rows="I:100:2:18")
        self.customs("summary", "I", rows={"S": "6:12:0:0:18:0"})
        self.customs("withdraw", "M")
        self.customs("coverage", "Z", rows="I:100:2:15")
        self.customs("declaration", "M", rows="I:S:FR:withdrawn:Z:1:2:0:0")
        self.customs("item", "G", Version=1, rows="M:X:10:5:cancelled:A:1:2")
        self.customs("item", "Y", Version=1, rows="M:Y:1:40:removed:-:0:0")
        self.customs("summary", "I", rows={"S": "5:10:0:0:15:0"})
        self.manifest("M3", "G3")
        self.customs("remove", "G3")
        self.customs("file", "M3", "empty", Key="Z")
        self.customs("advance", Day=3)
        self.customs("file", "M3", "expired", Key="Z")
        self.customs("withdraw", "M3")
        self.customs("inspect", "M2", Actor="P", Kind="hold", Amount=5)
        self.customs("concede", "M2")
        self.customs("declaration", "M2", rows="I:S:FR:examined:Z:5:10:0:5")

    def test_appeal_payment_and_authorization(self):
        self.account()
        self.manifest()
        self.customs("tariff", "A", SKU="X", Kind="FR", Amount=10000, Day=1)
        self.customs("goods", "Y", Ref="M", SKU="Y", Units=1, Amount=8)
        self.customs("remove", "Y")
        self.customs("file", "M", Key="Z")
        self.customs("suspend", "I")
        self.customs("ban", "FR")
        self.customs("inspect", "M", "separation", Actor="B", Kind="bad")
        self.customs("inspect", "M", "invalid", Actor="N", Kind="hold")
        self.customs("inspect", "M", Actor="N", Kind="hold", Amount=20)
        self.customs("appeal", "M", "denied", Actor="N")
        self.customs("appeal", "M", Actor="B")
        self.customs("decide", "M", "separation", Actor="N", Amount=21)
        self.customs("decide", "M", "invalid", Actor="V", Amount=21)
        self.customs("decide", "M", Actor="V", Amount=10)
        self.customs("authorize", "M", "balance", Actor="N", Key="K")
        for status, result in (("posted", "waiting"), ("final", "mismatch")):
            self.expect(
                "customs", "treasury", "wire", "W", value=f"F:11:0:1:P:R:Q:{status}"
            )
            self.customs("remit", "A", result, Ref="M", Actor="P", Key="W", Amount=10)
        self.expect("customs", "treasury", "wire", "W", value="F:10:0:1:P:R:Q:final")
        self.customs("remit", "A", Ref="M", Actor="P", Key="W", Amount=10)
        self.customs("payment", "A", rows="M:W:10:P")
        self.customs("remit", "B", "invalid", Ref="M", Actor="P", Key="W", Amount=6)
        self.customs("remit", "B", "duplicate", Ref="M", Actor="P", Key="W", Amount=5)
        self.expect("customs", "treasury", "wire", "W2", value="F:5:0:1:P:R:Q:final")
        self.customs("remit", "B", Ref="M", Actor="P", Key="W2", Amount=5)
        self.customs("authorize", "M", "separation", Actor="N", Key="K")
        for actor, fault, code, result in (
            ("V", "lost", "ok", "deferred"),
            ("X", "", "disputed", "disputed"),
            ("V", "", "ok", "ok"),
        ):
            self.customs("coverage", "Z", rows="I:100:2:5")
            self.expect(
                "customs",
                "charter",
                "sign",
                "M",
                code,
                Ref="K",
                Site="U",
                Actor=actor,
                Key="customs",
                Kind="inspect",
                Amount=1,
            )
            self.customs("authorize", "M", result, Key="K", Actor=actor, Fault=fault)
        self.customs("coverage", "Z", rows="I:100:2:0")
        self.customs("summary", "I", rows={"S": "5:0:10:15:0:0"})

    def test_partial_stock_and_registration(self):
        self.cleared()
        self.customs("permit", "R", Ref="G", Units=6)
        self.customs("permit", "D", "shortage", Ref="G", Units=5)
        self.customs("retract", "R")
        self.customs("delivery", "R", rows="G:6:cancelled")
        self.customs("permit", "D", Ref="G", Units=5)
        self.customs("consign", "D")
        terms = dict(Ref="D", Site="S", SKU="X", Units=5)
        self.transit("register", "B", "waiting", **terms)
        for code, fault, expected in (
            ("frozen", "", "frozen"),
            ("ok", "lost", "deferred"),
            ("duplicate", "", "ok"),
        ):
            self.customs("item", "G", rows="M:X:10:5:free:A:0:0:0:5")
            self.expect(
                "customs",
                "warehouse",
                "receive",
                "B~D",
                code,
                Site="S",
                SKU="X",
                Units=5,
            )
            self.customs("unload", "D", expected, Fault=fault)
        self.customs("item", "G", rows="M:X:10:5:free:A:0:0:5:0")
        self.customs("finish", "M", "incomplete")
        self.transit("register", "B", "deferred", **terms, Fault="lost")
        self.transit("register", "B", "mismatch", **(terms | {"Units": 4}))
        self.transit("register", "B", **(terms | {"SKU": "Y"}))
        self.transit("register", "B2", "duplicate", **(terms | {"Units": 0}))
        self.transit("validate", "B", "mismatch")
        self.transit("void", "B")
        self.transit("batch", "B", rows="D:G:Y:S:5:void:-:-:-:0:0")
        self.transit("register", "B2", **(terms | {"Site": "N"}))
        self.transit("validate", "B2", "deferred", Fault="offline")
        self.transit("validate", "B2", Version=1)
        self.transit("admit", "B2", "mismatch")
        self.transit("void", "B2")
        self.transit("register", "B3", **terms)
        self.transit("validate", "B3")
        self.transit("admit", "B3", "deferred", Fault="lost")
        self.transit("batch", "B3", rows="D:G:X:S:5:checked:M:-:-:0:0")
        self.transit("admit", "B3")
        self.customs("permit", "E", Ref="G", Units=5)
        self.customs("consign", "E")
        self.expect(
            "customs", "warehouse", "receive", "B~E", Site="S", SKU="X", Units=5
        )
        self.customs("unload", "E")
        self.customs("finish", "M")
        self.customs("item", "G", rows="M:X:10:5:stocked:A:0:0:10:0")
        self.customs("summary", "I", rows={"S": "0:0:0:0:0:10"})

    def test_booking_and_carrier_guards(self):
        self.ready()
        self.transit("license", "Home", SKU="X", Kind="FR", Units=5, Day=1)
        self.transit("license", "Wrong", SKU="Y", Kind="FR", Units=5, Day=1)
        self.transit("book", "A", "mismatch", Ref="B", Key="Wrong", Actor="P")
        self.transit("book", "A", "domestic", Ref="B", Key="Home", Actor="P")
        self.transit("book", "A", Ref="B", Key="L", Units=6, Actor="P")
        self.transit("book", "J", "shortage", Ref="B", Key="L", Units=5, Actor="P")
        self.transit("book", "J", "quota", Ref="B", Key="L", Units=3, Actor="P")
        self.transit("book", "J", Ref="B", Key="L", Units=2, Actor="P")
        self.transit("carrier", "Small", Actor="Y", Amount=1)
        self.transit("carrier", "Self", Actor="P", Amount=1)
        self.transit("assign", "A", "separation", Ref="Self", Day=4)
        self.transit("assign", "A", "capacity", Ref="Small", Day=4)
        self.transit("assign", "A", "invalid", Ref="C", Day=4)
        self.transit("assign", "A", Ref="C", Day=2)
        self.transit("assign", "J", "busy", Ref="C", Day=2)
        self.transit("ground", "C")
        self.transit("assign", "J", "conflict", Ref="C", Day=1)
        self.transit("restore", "C")
        self.transit("assign", "J", Ref="C", Day=1)
        self.transit("revoke", "L")
        self.transit("approve", "A", "stale", Actor="P", Site="U", Ref="K")
        self.transit("approve", "J", "conflict", Actor="P", Site="U", Ref="K")
        self.transit("unassign", "J")
        self.transit("shipment", "J", rows="B:L:2:P:-:0:planned:0:0")
        self.transit("cancel", "J")
        self.transit("cancel", "A")
        self.transit("authority", "L", rows="DE:X:2:8:revoked:0:0")
        self.transit("batch", "B", rows="D:G:X:S:10:available:M:I:FR:0:0")

    def loaded(self):
        self.ready()
        self.transit("book", "A", Ref="B", Key="L", Units=8, Actor="P")
        self.transit("assign", "A", Ref="C", Day=1)
        self.transit("ground", "C")
        self.transit("approve", "A", "separation", Actor="Disp", Site="U", Ref="K")
        for fault, result in (("lost", "deferred"), ("", "ok")):
            self.expect(
                "transit",
                "charter",
                "sign",
                "A",
                Actor="V",
                Site="U",
                Ref="K",
                Key="transit",
                Kind="ship",
                Amount=8,
            )
            self.transit(
                "approve", "A", result, Actor="V", Site="U", Ref="K", Fault=fault
            )
        self.transit("revoke", "L")
        self.transit("advance", Day=4)
        for code, fault, expected in (
            ("shortage", "", "shortage"),
            ("ok", "lost", "deferred"),
            ("duplicate", "", "ok"),
        ):
            self.transit("shipment", "A", Version=1, rows="B:L:8:P:C:1:securing")
            self.expect(
                "transit",
                "warehouse",
                "reserve",
                "T~A",
                code,
                Site="S",
                SKU="X",
                Units=8,
            )
            self.transit("reserve", "A", expected, Fault=fault)

    def test_recall_recovery(self):
        self.loaded()
        self.transit("recall", "A")
        self.transit("depart", "A", "conflict")
        self.expect("transit", "warehouse", "cancel", "T~A")
        self.transit("release", "A", "deferred", Fault="lost")
        self.transit("authority", "L", rows="DE:X:2:8:revoked:8:0")
        self.expect("transit", "warehouse", "cancel", "T~A", "conflict")
        self.transit("release", "A")
        self.transit("shipment", "A", rows="B:L:8:P:C:1:cancelled:0:0")
        self.transit("authority", "L", rows="DE:X:2:8:revoked:0:0")

    def enroute(self):
        self.loaded()
        self.transit("depart", "A")
        self.transit("dispatch", "A", "deferred", Fault="offline")
        self.expect("transit", "warehouse", "dispatch", "T~A")
        self.transit("dispatch", "A", "deferred", Fault="lost")
        self.transit("batch", "B", rows="D:G:X:S:10:available:M:I:FR:8:0")
        self.expect("transit", "warehouse", "dispatch", "T~A", "conflict")
        self.transit("dispatch", "A")
        self.transit("authority", "L", rows="DE:X:2:8:revoked:0:8")
        self.transit("batch", "B", rows="D:G:X:S:10:available:M:I:FR:0:8")
        self.transit("arrivals", "C", rows={})
        self.transit("loss", "A", rows="-:0:0:0:0")

    def test_loss_and_partial_recovery(self):
        self.enroute()
        self.transit("receive", "A", "separation", Actor="P", Units=9)
        self.transit("receive", "A", "invalid", Actor="Y", Units=9)
        self.transit("receive", "A", Actor="Y", Units=0)
        self.transit("survey", "A", "separation", Actor="Y", Amount=0)
        self.transit("survey", "A", Actor="P", Amount=1000000)
        self.transit("loss", "A", rows="Y:8:1000000:8000000:0")
        self.transit("recover", "A", "invalid", Units=9)
        self.transit("recover", "A", Units=2)
        self.transit("advance", Day=7)
        self.transit("settle", "A", Amount=50)
        self.transit("recover", "A", "conflict", Units=1)
        self.transit("loss", "A", rows="Y:6:1000000:6000000:50")
        self.transit("shipment", "A", rows="B:L:8:P:C:1:settled:4:2")
        self.transit("arrivals", "C", rows={"A": "4:3:2:6"})

    def test_full_recovery(self):
        self.enroute()
        self.transit("receive", "A", Actor="Y", Units=6)
        self.transit("survey", "A", Actor="W", Amount=8)
        self.transit("settle", "A", "invalid", Amount=17)
        self.transit("recover", "A", Units=2)
        self.transit("loss", "A", rows="Y:0:8:0:0")
        self.transit("shipment", "A", rows="B:L:8:P:C:1:delivered:4:8")
        self.transit("settle", "A", "conflict", Amount=0)
