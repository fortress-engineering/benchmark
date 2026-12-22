"""Direct examples for the independent energy model, with scripted peer replies."""

from unittest import TestCase
from unittest.mock import Mock, call

from federation.audit_energy import Review


def projection(key, value):
    return {"Code": "ok", "Rows": {key: value}}


class EnergyTests(TestCase):
    def setUp(self):
        self.peer = Mock()
        self.review = Review(self.peer)

    def check(self, service, op, key, code="ok", rows=None, **terms):
        c = dict(Service=service, Op=op, ID=key, **terms)
        expected = {key: rows} if isinstance(rows, str) else rows
        self.assertEqual(self.review.execute(c), {"Code": code, "Rows": expected}, c)

    def m(self, *args, **terms):
        self.check("metering", *args, **terms)

    def g(self, *args, **terms):
        self.check("grid", *args, **terms)

    def install(self, meter="M", facility="F", unit="U", directional=False):
        self.peer.return_value = projection(facility, f"A:{unit}:C:30:K:operating:0")
        self.m("install", meter, Ref=facility, Actor="O", Amount=100)
        if directional:
            self.m("isolate", meter)
            self.m("upgrade", meter, Actor="O")
            self.m("reconnect", meter)

    def invite(self, volume, round_id="R", price=10):
        self.peer.return_value = projection("U", "C:S:1000000:active")
        self.g(
            "invite", round_id, Actor="B", Site="U", Units=volume, Day=1, Amount=price
        )

    def committed(self, volume=5, price=10):
        self.invite(volume, price=price)
        self.g("bid", "P", Actor="S", Ref="R", Amount=price, Units=volume)
        self.g("clear", "R", Actor="A")
        self.peer.return_value = {"Code": "ok", "Rows": None}
        self.g("confirm", "R", Actor="D", Ref="G")

    def seal(self, key):
        self.m("propose", key, Actor="O")
        self.m("seal", key, Actor="I")

    def test_install_and_peer_failure_precedence(self):
        terms = dict(Ref="F", Actor="O", Amount=5)
        self.m("install", "M", "invalid", Ref="F", Actor="O", Fault="offline")
        self.m("install", "M", "deferred", Fault="offline", **terms)
        self.peer.assert_not_called()
        self.peer.return_value = {"Code": "missing", "Rows": None}
        self.m("install", "M", "missing", **terms)
        self.peer.return_value = projection("F", "A:U:C:30:K:retired:0")
        self.m("install", "M", "conflict", **terms)
        self.m("install", "M", "deferred", Fault="lost", **terms)
        self.peer.assert_called_with(
            {"Service": "outage", "Op": "facility", "ID": "F"}, "metering"
        )
        self.m("instrument", "M", "missing")
        self.install()
        self.m("install", "X", "duplicate", Ref="F", Amount=0, Actor="O")
        self.m("instrument", "M", rows="F:U:O:online:100:1:0")
        self.m("packet", "X", "invalid", Ref="M", Day=0, Version=2)
        self.m("packet", "X", "upgrade", Ref="M", Day=1, Version=2, Tax=-1)
        self.m("packet", "X", "invalid", Ref="M", Day=1, Version=3)
        self.m("packet", "X", "invalid", Ref="M", Day=1, Version=1, Tax=1)
        self.m("packet", "X", Ref="M", Day=1_000_000, Amount=0)
        self.m("packet", "Y", "duplicate", Ref="M", Day=1_000_000, Version=3)

    def test_migration_retains_trace_and_closed_series(self):
        self.install()
        self.m("packet", "old", Ref="M", Day=1, Amount=81, Version=1)
        self.m("adjust", "new", "invalid", Ref="old", Actor="O", Tax=1)
        self.m("adjust", "new", Ref="old", Actor="O", Amount=80)
        self.m("window", "W", Ref="M", Day=1, Units=1)
        self.seal("W")
        self.m("series", "W", rows={"1": "80:0:valid"})
        self.m("isolate", "M")
        self.m("packet", "dir", "conflict", Ref="M", Day=2)
        self.m("upgrade", "M", "denied", Actor="I")
        self.m("upgrade", "M", Actor="O")
        self.m("upgrade", "M", "conflict", Actor="O")
        self.m("instrument", "M", rows="F:U:O:isolated:100:2:1")
        self.m("trace", "new", rows={"old": "-:replaced", "new": "old:valid"})
        self.m("series", "W", rows={"1": "80:0:valid"})
        self.m("consumption", "W", Version=1, rows="U:F:1:1:80")
        self.m("consumption", "W", rows="U:F:1:1:80:0:80:0")
        self.m("adjust", "x", "sealed", Ref="new", Actor="O")
        self.m("reconnect", "M")
        self.m("packet", "x", "sealed", Ref="M", Day=1, Version=2)
        self.m("packet", "dir", Ref="M", Day=3, Amount=10, Tax=91, Version=2)
        self.m("packet", "legacy", Ref="M", Day=2, Amount=2, Version=1)
        self.m("reading", "dir", rows="M:3:-81:suspect", Version=1)
        self.m("reading", "dir", rows="M:3:-81:suspect:10:91")
        self.m("validate", "dir", "separation", Actor="O")
        self.m("validate", "dir", Actor="I")
        self.m("window", "N", Ref="M", Day=2, Units=2)
        self.seal("N")
        self.m("consumption", "N", rows="U:F:2:3:12:91:2:0")
        self.m("consumption", "N", rows="U:F:2:3:-79", Version=1)

    def test_quota_cancellation_and_window_integrity(self):
        self.install(directional=True)
        self.m("window", "W", "invalid", Ref="M", Day=96, Units=2)
        self.m("window", "W", "gap", Ref="M", Day=2, Units=1)
        self.m("window", "W", Ref="M", Day=1, Units=4)
        self.m("window", "X", "pending", Ref="M", Day=1, Units=2)
        self.m("estimate", "E", "outside", Ref="W", Actor="B", Day=5)
        self.m("estimate", "E", Ref="W", Actor="O", Amount=99, Day=1)
        self.m("estimate", "Q", "quota", Ref="W", Actor="O", Day=2)
        self.m("packet", "S", Ref="M", Day=2, Amount=99, Tax=3, Version=2)
        self.m("gaps", "W", rows={"2": "suspect", "3": "missing", "4": "missing"})
        self.m("adjust", "Q", "frozen", Ref="E", Actor="O")
        self.m("propose", "W", "incomplete", Actor="O")
        self.m("validate", "S", Actor="I")
        self.m("packet", "C", Ref="M", Day=3)
        self.m("packet", "D", Ref="M", Day=4)
        self.m("period", "W", rows="M:1:4:open:0:0")
        self.m("propose", "W", Actor="O")
        self.m("seal", "W", "separation", Actor="O")
        self.m("cancel", "W")
        self.m("period", "W", rows="M:1:4:cancelled:1:99")
        self.m("consumption", "W", "conflict")
        self.m("window", "X", Ref="M", Day=1, Units=1)
        self.m("propose", "X", "quota", Actor="O")
        self.m("cancel", "X")
        self.m("adjust", "Q", Ref="E", Actor="O", Amount=20, Tax=100)
        self.m("reading", "Q", rows="M:1:-80:valid:20:100")
        self.m("window", "Y", Ref="M", Day=1, Units=1)
        self.seal("Y")
        self.m("consumption", "Y", rows="U:F:1:1:20:100:0:0")

    def test_clear_marginal_price_and_lost_signature(self):
        self.invite(6)
        self.g("bid", "W", Ref="R", Units=6, Amount=1, Actor="A")
        self.g("withdraw", "W", Actor="A")
        self.g("clear", "R", "short", Actor="A")
        for name, size, price in [
            ("z", 2, 1),
            ("a", 2, 4),
            ("Z", 2, 4),
            ("M", 3, 4),
            ("T", 1, 5),
        ]:
            self.g("bid", name, Ref="R", Actor=name, Amount=price, Units=size)
        self.g("clear", "R", "separation", Actor="T")
        self.g("clear", "R", Actor="A")
        self.g(
            "book",
            "R",
            rows={
                "z": "z:2:1:2",
                "a": "a:2:4:1",
                "Z": "Z:2:4:1",
                "M": "M:3:4:2",
                "T": "T:1:5:0",
            },
        )
        self.g("award", "W", rows="R:A:6:1:withdrawn:0")
        self.g("award", "T", rows="R:T:1:5:rejected:0")
        self.peer.reset_mock()
        self.peer.side_effect = [
            {"Code": "ok", "Rows": None},
            {"Code": "disputed", "Rows": None},
            {"Code": "ok", "Rows": None},
        ]
        self.g("confirm", "R", "deferred", Fault="offline", Actor="D", Ref="G")
        self.peer.assert_not_called()
        self.g("confirm", "R", "deferred", Fault="lost", Actor="D", Ref="G")
        self.g("round", "R", rows="U:1:B:6:10:allocated:A:4")
        self.g("confirm", "R", "disputed", Actor="D", Ref="Other")
        self.g("confirm", "R", Actor="D", Ref="G")
        signature = dict(
            Service="charter",
            Op="sign",
            ID="R",
            Actor="D",
            Ref="G",
            Site="U",
            Key="grid",
            Kind="procure",
            Amount=6,
        )
        self.assertEqual(
            self.peer.call_args_list,
            [
                call(signature, "grid"),
                call({**signature, "Ref": "Other"}, "grid"),
                call(signature, "grid"),
            ],
        )
        self.g("round", "R", rows="U:1:B:6:10:committed:A:4")

    def test_ascii_remainder_tie_and_void(self):
        self.invite(1)
        for name in ("a", "Z"):
            self.g("bid", name, Ref="R", Actor=name, Amount=5, Units=1_000_000)
        self.g("clear", "R", Actor="A")
        self.g("award", "Z", rows="R:Z:1000000:5:awarded:1")
        self.g("award", "a", rows="R:a:1000000:5:rejected:0")
        self.invite(1, "Q")
        self.g("bid", "Y", Ref="Q", Actor="a", Amount=5, Units=1)
        self.g("void", "Q", "denied", Actor="a")
        self.g("void", "Q", Actor="B")
        self.g("award", "Y", rows="Q:a:1:5:rejected:0")
        self.g("round", "Q", rows="U:1:B:1:10:cancelled:-:0")

    def test_export_surplus_provisional_balance_and_recovery(self):
        self.install(directional=True)
        self.m("window", "W", Day=1, Units=4, Ref="M")
        self.m("estimate", "E", Ref="W", Day=4, Actor="O", Amount=10)
        for slot in range(1, 4):
            self.m("packet", str(slot), Ref="M", Day=slot, Amount=1, Tax=31, Version=2)
        self.seal("W")
        self.committed()
        self.peer.reset_mock()
        self.g("allocate", "L", "deferred", Fault="lost", Ref="R", Key="W")
        self.g("line", "L", "missing")
        self.g("allocate", "L", Ref="R", Key="W", Version=1)
        self.g("allocate", "X", "duplicate", Ref="R", Key="W", Fault="offline")
        self.g("remove", "L")
        self.g("reconcile", "R", "empty", Actor="A", Amount=10)
        self.g("allocate", "X", Ref="R", Key="W")
        self.g("reconcile", "R", "invalid", Actor="A", Amount=9)
        self.g("reconcile", "R", Actor="A", Amount=12, Tax=8)
        self.g("line", "X", rows="R:W:F:4:13:93:1:settled")
        self.g("balance", "R", rows="-80:5:0:85:-630:1")
        self.g("invoice", "I", "conflict", Ref="P", Actor="S", Amount=50)
        self.g("countersign", "R", "separation", Actor="B")
        self.g("countersign", "R", Actor="D")
        self.g("invoice", "I", Ref="P", Actor="S", Amount=50)
        self.peer.assert_not_called()

    def test_partial_payment_recovery_and_closure(self):
        self.install()
        self.m("packet", "D", Day=1, Amount=8, Ref="M")
        self.m("window", "W", Day=1, Units=1, Ref="M")
        self.seal("W")
        self.committed()
        self.g("allocate", "L", Ref="R", Key="W")
        self.g("reconcile", "R", Actor="A", Amount=12, Tax=1)
        self.g("balance", "R", rows="8:5:3:0:86:0")
        self.g("invoice", "I", Ref="P", Actor="S", Amount=50)
        self.g("reject", "I", Actor="B")
        self.g("invoice", "J", Ref="P", Actor="S", Amount=50)
        self.g("invoice", "K", "mismatch", Ref="P", Actor="S", Amount=51)
        self.g("invoice", "K", "duplicate", Ref="P", Actor="S", Amount=50)
        self.g("approve", "J", "separation", Actor="S")
        self.g("approve", "J", Actor="D")
        self.peer.return_value = projection("X", "F:20:2:4:P:M:A:posted")
        self.g("settle", "J", "waiting", Ref="X")
        self.peer.return_value = projection("X", "F:20:2:4:P:M:A:final")
        self.g("settle", "J", "deferred", Ref="X", Fault="lost")
        self.g("evidence", "J", rows={})
        self.g("settle", "J", Ref="X")
        self.peer.assert_called_with(
            {"Service": "treasury", "Op": "wire", "ID": "X"}, "grid"
        )
        self.g("settle", "J", "duplicate", Ref="X", Fault="offline")
        self.g("payable", "J", rows="P:50:partial:20")
        self.g("close", "R", "incomplete")
        self.peer.return_value = projection("Y", "F:31:2:4:P:M:A:final")
        self.g("settle", "J", "excess", Ref="Y")
        self.peer.return_value = projection("Z", "F:30:2:4:P:M:A:final")
        self.g("settle", "J", Ref="Z")
        self.g("evidence", "J", rows={"X": "20", "Z": "30"})
        self.g("close", "R")
        self.g("report", "R", rows={"S": "5:50"})
        self.g("payable", "J", rows="P:50:paid:50")

    def test_large_invoice_and_line_mismatch(self):
        self.committed(volume=1_000_000, price=1_000_000)
        for key, unit, length in [("P", "U", 1), ("Q", "U", 2), ("T", "V", 1)]:
            self.install(key, key, unit)
            self.m("window", key, Ref=key, Day=1, Units=length)
            for slot in range(1, length + 1):
                self.m("packet", key + str(slot), Ref=key, Day=slot, Amount=1)
            self.seal(key)
        self.g("allocate", "L", Ref="R", Key="P")
        self.g("allocate", "K", "mismatch", Ref="R", Key="Q")
        self.g("allocate", "K", "mismatch", Ref="R", Key="T")
        self.g("reconcile", "R", Actor="A", Amount=1_000_000)
        self.g("invoice", "I", Ref="P", Actor="S", Amount=10**12)
        self.g("payable", "I", rows="P:1000000000000:pending:0")
