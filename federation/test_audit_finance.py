"""Contract examples with explicit projections and independent custody checks."""

from copy import deepcopy
from unittest import TestCase

from federation.audit_finance import Review


class FinanceReviewTest(TestCase):
    def setUp(self):
        self.model = Review()
        for company, unit, role, holder in (
            ("A", "U", "release", "pay"),
            ("B", "V", "receive", "take"),
        ):
            self.ask("charter.company", company, Actor="boss", Kind="USD")
            self.ask("charter.branch", unit, Ref=company, Actor="lead", Amount=500)
            self.ask(
                "charter.grant",
                role,
                Ref=unit,
                Actor=holder,
                Key="lead",
                Kind=role,
                Amount=900,
                Day=7,
            )

    def ask(self, action, key="", *, code="ok", rows=None, origin="", **values):
        service, operation = action.split(".")
        query = dict(Service=service, Op=operation, ID=key, **values)
        before = deepcopy(vars(self.model))
        actual = self.model.execute(query, origin)
        self.assertEqual(actual, {"Code": code, "Rows": rows}, query)
        if code != "ok" and values.get("Fault") != "lost":
            self.assertEqual(vars(self.model), before, query)
        self.model.check()

    def sign(
        self,
        key,
        *,
        mandate="release",
        holder="pay",
        amount=40,
        consumer="sales",
        **options,
    ):
        self.ask(
            "charter.sign",
            key,
            origin=consumer,
            Key=consumer,
            Ref=mandate,
            Kind="release",
            Site="U",
            Actor=holder,
            Amount=amount,
            **options,
        )

    def test_upgrade_preserves_signatures_and_counts_children_once(self):
        self.ask("charter.sponsor", "release", code="upgrade")
        self.ask("charter.terms", "missing", code="upgrade")
        self.ask("charter.generation", rows={"schema": "1:1"})
        self.sign("x")
        self.sign("x", consumer="other")
        self.sign("x")
        self.ask("charter.advance", Day=2)
        legacy = {"release": "U:pay:release:900:7:active:80"}
        self.ask("charter.permit", "release", rows=legacy)
        self.ask("charter.upgrade")
        self.ask("charter.upgrade", code="conflict")
        self.ask("charter.generation", rows={"schema": "2:2"})
        self.ask("charter.permit", "release", rows=legacy)
        self.ask("charter.terms", "release", rows={"release": "-:0:2:820"})
        self.ask(
            "charter.grant",
            "late",
            Ref="U",
            Actor="fresh",
            Key="lead",
            Kind="audit",
            Amount=7,
            Day=2,
        )
        self.ask("charter.terms", "late", rows={"late": "-:0:0:7"})
        self.ask(
            "charter.sponsor",
            "child",
            Ref="release",
            Key="pay",
            Actor="junior",
            Amount=1000,
            Units=2,
            Day=5,
        )
        self.ask("charter.sponsor", "nested", Ref="child", code="conflict")
        child = dict(mandate="child", holder="junior")
        self.sign("y", amount=500, **child)
        self.sign("z", amount=321, code="budget", **child)
        self.sign("z", amount=320, **child)
        self.sign("t", code="quota", **child)
        self.sign("t", amount=501, code="ceiling", **child)
        self.ask("charter.terms", "release", rows={"release": "-:0:4:0"})
        self.ask("charter.terms", "child", rows={"child": "release:2:2:180"})
        self.ask("charter.usage", "U", rows={"U": "2:900:4"})
        self.ask(
            "charter.audit",
            "release",
            rows={
                "sales/x": "release:40:1",
                "other/x": "release:40:1",
                "sales/y": "child:500:2",
                "sales/z": "child:320:2",
            },
        )
        self.ask("charter.advance", Day=8)
        self.sign("t", code="expired", **child)
        self.ask("charter.revoke", "release", Actor="boss")
        self.sign("t", code="conflict", **child)
        self.sign("y", amount=500, **child)
        self.sign("y", code="disputed", **child)
        self.ask(
            "charter.permit",
            "child",
            rows={"child": "U:junior:release:1000:5:active:820"},
        )

    def test_transport_and_authority_precedence(self):
        self.ask("charter.sign", Key="sales", code="forbidden")
        self.ask("charter.sign", Key="sales", origin="merchant", code="forbidden")
        for op in ("commit", "reverse", "find"):
            self.ask("switchboard." + op, code="forbidden")
            self.ask("switchboard." + op, origin="sales", code="forbidden")
        self.ask("charter.appoint", "U", Actor="pay")
        self.sign("x", code="separation")
        self.ask("charter.freeze", "A")
        self.sign("x", code="conflict")
        self.sign("x", holder="other", code="denied")
        self.ask("charter.cap", "U", Amount=25)
        self.ask("charter.appoint", "U", Actor="new", code="conflict")
        self.ask("charter.thaw", "A")
        self.ask("charter.appoint", "U", Actor="new")
        self.sign("x", code="ceiling")
        self.sign("x", amount=25)
        self.ask("charter.revoke", "release", Actor="lead", code="denied")
        self.ask("charter.revoke", "release", Actor="new")
        self.sign("x", amount=25)
        self.ask("charter.advance", Day=1, code="stale")
        self.ask("charter.advance", Day=365001, code="invalid")
        self.ask("treasury.Wire", code="unknown")

    def prepare(self):
        self.ask("treasury.pocket", "p", Ref="U", Kind="rail")
        self.ask("treasury.pocket", "q", Ref="V", Kind="rail")
        self.ask("treasury.deposit", "x", Ref="p", Amount=1000)
        self.ask("treasury.corridor", "r", Ref="p", Key="q", Amount=550, Tax=50)

    def hold(self, key="x"):
        self.ask("treasury.draft", key, Ref="r", Amount=300, Day=1, Actor="maker")
        self.ask("treasury.reserve", key, Key="release", Actor="pay")

    def pending(self, key="x"):
        self.hold(key)
        self.ask("treasury.approve", key)
        self.ask("treasury.submit", key)

    def test_lost_authorization_payment_and_receipt(self):
        self.prepare()
        self.hold()
        self.ask("treasury.advance", Day=8)
        self.ask("treasury.stop", "r")
        self.ask("treasury.suspend", "q")
        self.ask("treasury.amend", "r", Amount=299, Tax=0, code="exposure")
        self.ask("treasury.amend", "r", Amount=300, Tax=0)
        self.ask("treasury.approve", "x", Fault="offline", code="deferred")
        self.ask("charter.receipt", "x", Key="treasury", code="missing")
        self.ask("treasury.approve", "x", Fault="lost", code="deferred")
        self.ask(
            "charter.receipt",
            "x",
            Key="treasury",
            rows={"x": "release:U:pay:release:300:1"},
        )
        self.ask("treasury.wire", "x", rows={"x": "r:300:2:1:maker:release:pay:held"})
        self.ask("charter.revoke", "release", Actor="lead")
        self.ask("charter.upgrade")
        self.ask("treasury.approve", "x")
        self.ask("treasury.submit", "x")
        self.ask("treasury.locate", "x", code="unmatched")
        self.ask("treasury.reconcile", "x", rows={"x": "absent"})
        self.ask("treasury.transmit", "x", Fault="lost", code="deferred")
        self.ask("treasury.reconcile", "x", rows={"x": "committed"})
        self.ask("treasury.locate", "x")
        self.ask("treasury.balance", rows={"A": "1000:302:0:0", "B": "0:0:300:0"})
        self.ask("treasury.settle", "x")
        self.ask(
            "treasury.position", "q", rows={"q": "V:B:rail:suspended:300:0:0:300:0"}
        )
        self.ask(
            "treasury.accept",
            "x",
            Actor="take",
            Key="receive",
            Fault="lost",
            code="deferred",
        )
        self.ask("treasury.accept", "x", Actor="take", Key="different", code="disputed")
        self.ask("treasury.accept", "x", Actor="take", Key="receive")
        self.ask("charter.audit", "receive", rows={"treasury/a/x": "receive:300:1"})
        self.ask("treasury.balance", rows={"A": "698:0:0:0", "B": "300:0:0:0"})
        self.ask("treasury.route", "r", rows={"r": "p:q:300:0:stopped:0:2"})

    def test_reversal_recovery_and_payload_binding(self):
        self.prepare()
        self.pending()
        self.ask("treasury.transmit", "x")
        self.ask("treasury.settle", "x")
        self.ask("treasury.dispute", "x", Actor="pay", code="separation")
        self.ask("treasury.dispute", "x", Actor="third")
        self.ask("treasury.uphold", "x")
        self.ask("treasury.dispute", "x", Actor="third")
        self.ask("treasury.recall", "x")
        self.ask("treasury.compensate", "x", Fault="lost", code="deferred")
        self.ask("treasury.balance", rows={"A": "698:0:0:0", "B": "300:0:0:300"})
        self.ask("treasury.reconcile", "x", rows={"x": "reversed"})
        self.ask("treasury.compensate", "x")
        self.ask("treasury.balance", rows={"A": "998:0:0:0", "B": "0:0:0:0"})
        self.ask("switchboard.statement", rows={"x": "p:q:rail:300:2:reversed"})
        for op in ("commit", "find", "reverse"):
            self.ask("switchboard." + op, "x", origin="treasury", code="disputed")
        self.ask(
            "switchboard.find",
            "x",
            Ref="p",
            Key="q",
            Kind="rail",
            Amount=300,
            Tax=2,
            origin="treasury",
            code="conflict",
        )

    def test_rejection_outlives_embargo_and_cancellation_keeps_signature(self):
        self.prepare()
        self.pending()
        self.ask("switchboard.embargo", "rail")
        self.ask("treasury.transmit", "x", Fault="lost", code="deferred")
        self.ask("switchboard.lift", "rail")
        self.ask("treasury.reconcile", "x", rows={"x": "rejected"})
        self.ask("treasury.transmit", "x")
        self.ask(
            "treasury.wire", "x", rows={"x": "r:300:2:1:maker:release:pay:rejected"}
        )
        self.hold("y")
        self.ask("treasury.approve", "y", Fault="lost", code="deferred")
        self.ask("treasury.cancel", "y")
        self.ask("treasury.reconcile", "y", rows={"y": "absent"})
        self.ask("charter.usage", "U", rows={"U": "1:600:2"})
        self.ask("treasury.balance", rows={"A": "1000:0:0:0", "B": "0:0:0:0"})
