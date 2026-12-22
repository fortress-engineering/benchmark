"""Sales audit. Project credit and utilization from frozen offers and payments."""

from collections import Counter
from typing import NamedTuple

from .audit import Rejected, existing, fresh, require, row


def rounded(amount, denominator=10000):
    """Use exact integers even for the largest partial principal calculation.

    >>> rounded(5000), rounded(4999)
    (1, 0)
    >>> rounded(999999999 * 10000000000, 2000000000)
    4999999995
    >>> [rounded(n * 39, 26) for n in range(4)]
    [0, 2, 3, 5]
    """
    integral, remainder = divmod(amount, denominator)
    return integral + (2 * remainder >= denominator)


class Offer(NamedTuple):
    buyer: str
    sku: str
    site: str
    units: int
    tariff: str
    deal: str
    promotion: str
    subtotal: int
    discount: int
    tax: int
    gross: int
    rate: str
    base: int
    expiry: int


class Invoice(NamedTuple):
    sale: str
    buyer: str
    gross: int
    base: int
    due: int


class Application(NamedTuple):
    invoice: str
    receipt: str
    foreign: int
    principal: int
    cash: int
    rate: str
    actor: str


class Sales:
    def __init__(self):
        self.today = 1
        self.customers = {}
        self.blocked = set()
        self.rates = {}
        self.current = {}
        self.tariffs = {}
        self.retired = set()
        self.deals = {}
        self.promotions = {}
        self.offers = {}
        self.closed = {}
        self.sales = {}
        self.stage = {}
        self.pickers = {}
        self.shipped = {}
        self.delivered = {}
        self.invoices = {}
        self.billed = {}
        self.receipts = {}
        self.applications = {}
        self.cases = {}
        self.reviews = {}
        self.statements = {}

    def active(self, buyer):
        customer = existing(self.customers, buyer)
        require(buyer not in self.blocked, "blocked")
        return customer

    def commitments(self):
        for i, sale in self.sales.items():
            if self.stage[i] != "cancelled":
                yield self.offers[sale.ref]

    def usage(self):
        quota, pool = Counter(), Counter()
        for offer in self.commitments():
            quota[offer.deal] += offer.units
            pool[offer.promotion] += offer.discount
        return quota, pool

    def account(self, buyer):
        exposure = sum(o.base for o in self.commitments() if o.buyer == buyer)
        age = [0] * 4
        fx = 0
        paid = Counter()
        for app in self.applications.values():
            if self.invoices[app.invoice].buyer == buyer:
                paid[app.invoice] += app.principal
                exposure -= app.principal
                fx += app.cash - app.principal
        for i, invoice in self.invoices.items():
            if invoice.buyer == buyer:
                days = self.today - invoice.due
                age[sum(days > d for d in (0, 30, 60))] += invoice.base - paid[i]
        return exposure, sum(age[1:]), fx, age

    def run(self, c, contact):
        op, i, price, day = c.op, c.id, c.amount, c.day
        if op == "clock":
            require(self.today < day <= 365000, "stale")
            self.today = day
        elif op == "customer":
            fresh(self.customers, i)
            require(0 < price <= 10**12 and 1 <= day <= 90)
            self.customers[i] = c.kind, price, day
        elif op in ("block", "release", "limit", "account", "age"):
            currency, limit, terms = existing(self.customers, i)
            if op == "limit":
                require(0 < price <= 10**12)
                require(self.account(i)[0] <= price, "exposure")
                self.customers[i] = currency, price, terms
            elif op in ("block", "release"):
                require((i in self.blocked) == (op == "release"), "conflict")
                self.blocked.symmetric_difference_update({i})
            else:
                exposure, overdue, fx, age = self.account(i)
                if op == "age":
                    return row(i, *age)
                state = "blocked" if i in self.blocked else "active"
                return row(i, currency, limit, terms, state, exposure, overdue, fx)
        elif op == "rate":
            fresh(self.rates, i)
            require(1 <= price <= 50000)
            self.rates[i] = price
            self.current[c.kind] = i
        elif op in ("tariff", "deal"):
            table = self.deals if op == "deal" else self.tariffs
            fresh(table, i)
            if op == "deal":
                self.active(c.ref)
            require(
                1 <= price <= 100000 and 1 <= c.units <= 10000 and day >= self.today
            )
            table[i] = c
        elif op == "retire":
            existing(self.tariffs, i)
            require(i not in self.retired, "conflict")
            self.retired.add(i)
        elif op == "promotion":
            fresh(self.promotions, i)
            require(price > 0 and 0 < c.tax < 10000 and day >= self.today)
            self.promotions[i] = c
        elif op == "quota":
            deal = existing(self.deals, i)
            remaining = deal.units - self.usage()[0][i]
            return row(
                i, deal.ref, deal.sku, deal.amount, deal.units, remaining, deal.day
            )
        elif op == "pool":
            p = existing(self.promotions, i)
            return row(
                i, p.sku, p.kind, p.amount, p.tax, p.amount - self.usage()[1][i], p.day
            )
        elif op == "quote":
            self.quote(c)
        elif op == "offer":
            offer = existing(self.offers, i)
            if c.version == 1:
                return row(i, *offer[:11])
            return row(i, *offer, self.closed.get(i, "open"))
        elif op == "abandon":
            existing(self.offers, i)
            require(i not in self.closed, "conflict")
            self.closed[i] = "withdrawn"
        elif op == "sale":
            self.commit(c)
        elif op in (
            "allocate",
            "recall",
            "cancel",
            "pick",
            "ship",
            "route",
            "prove",
            "export",
            "progress",
        ):
            return self.fulfill(c, contact)
        else:
            return self.billing(c)

    def quote(self, c):
        fresh(self.offers, c.id)
        currency = self.active(c.ref)[0]
        require(1 <= c.units <= 10000 and 0 <= c.tax <= 10000 and c.day >= self.today)
        require(currency in self.current, "unpriced")
        rate = self.current[currency]
        tariffs = [
            (t.amount, i)
            for i, t in self.tariffs.items()
            if i not in self.retired
            and (t.kind, t.sku) == (currency, c.sku)
            and t.units <= c.units
            and t.day >= c.day
        ]
        require(tariffs, "unpriced")
        price, tariff = min(tariffs)
        quota, pool = self.usage()
        deals = [
            (d.amount, i)
            for i, d in self.deals.items()
            if (d.ref, d.sku) == (c.ref, c.sku)
            and d.amount < price
            and d.units - quota[i] >= c.units
            and d.day >= c.day
        ]
        price, deal = min(deals, default=(price, "-"))
        subtotal = price * c.units
        discount = 0
        if c.key:
            p = existing(self.promotions, c.key)
            require((p.sku, p.kind) == (c.sku, currency) and p.day >= c.day, "mismatch")
            discount = min(p.amount - pool[c.key], rounded(p.tax * subtotal))
        net = subtotal - discount
        tax = rounded(c.tax * net)
        gross = net + tax
        base = rounded(gross * self.rates[rate])
        require(gross and base, "dust")
        self.offers[c.id] = Offer(
            c.ref,
            c.sku,
            c.site,
            c.units,
            tariff,
            deal,
            c.key or "-",
            subtotal,
            discount,
            tax,
            gross,
            rate,
            base,
            c.day,
        )

    def commit(self, c):
        fresh(self.sales, c.id)
        offer = existing(self.offers, c.ref)
        require(c.ref not in self.closed, "conflict")
        require(self.today <= offer.expiry, "expired")
        limit = self.active(offer.buyer)[1]
        exposure, overdue, _, _ = self.account(offer.buyer)
        require(not overdue, "overdue")
        quota, pool = self.usage()
        if offer.deal != "-":
            require(
                quota[offer.deal] + offer.units <= self.deals[offer.deal].units, "quota"
            )
        if offer.promotion != "-":
            require(
                pool[offer.promotion] + offer.discount
                <= self.promotions[offer.promotion].amount,
                "budget",
            )
        require(exposure + offer.base <= limit, "credit")
        self.closed[c.ref] = "won"
        self.sales[c.id] = c
        self.stage[c.id] = "committed"

    def fulfill(self, c, contact):
        op, i = c.op, c.id
        sale = existing(self.sales, i)
        state = self.stage[i]
        if op == "progress":
            return row(
                i,
                sale.ref,
                sale.actor,
                state,
                self.pickers.get(i, "-"),
                self.shipped.get(i, 0),
                self.delivered.get(i, 0),
                self.billed.get(i, "-"),
            )
        if op in ("recall", "pick"):
            require(state == "reserved", "conflict")
            require(c.actor != sale.actor, "forbidden")
            if op == "pick":
                self.pickers[i] = c.actor
                self.stage[i] = "picking"
            else:
                self.stage[i] = "recalling"
            return

        offer = self.offers[sale.ref]
        before, after, peer, request, recovery = {
            "allocate": ("committed", "reserved", "warehouse", "reserve", "duplicate"),
            "cancel": ("recalling", "cancelled", "warehouse", "cancel", "conflict"),
            "ship": ("picking", "shipped", "warehouse", "dispatch", "conflict"),
            "route": ("shipped", "moving", "carrier", "book", None),
            "prove": ("moving", "delivered", "carrier", "track", None),
            "export": ("delivered", "exported", "merchant", "order", "duplicate"),
        }[op]
        if state == after:
            return
        require(state == before, "conflict")
        terms = {}
        if op == "allocate":
            terms = dict(site=offer.site, sku=offer.sku, units=offer.units)
        elif op == "route":
            terms = dict(ref=offer.buyer, site=offer.site, units=offer.units)
        elif op == "export":
            terms = dict(
                sku=offer.sku, units=offer.units, amount=offer.gross, tax=offer.tax
            )
        contact(c, peer, request, id="S~" + i, recovery=recovery, **terms)
        self.stage[i] = after
        if op == "ship":
            self.shipped[i] = self.today
        elif op == "prove":
            self.delivered[i] = self.today

    def totals(self, invoice):
        foreign = principal = cash = 0
        for app in self.applications.values():
            if app.invoice == invoice:
                foreign += app.foreign
                principal += app.principal
                cash += app.cash
        return foreign, principal, cash

    def available(self, receipt):
        return self.receipts[receipt].amount - sum(
            app.cash for app in self.applications.values() if app.receipt == receipt
        )

    def billing(self, c):
        op, i, ref = c.op, c.id, c.ref
        if op == "bill":
            fresh(self.invoices, i)
            sale = existing(self.sales, ref)
            require(self.stage[ref] == "exported", "conflict")
            fresh(self.billed, ref)
            require(c.actor not in (sale.actor, self.pickers[ref]), "forbidden")
            o = self.offers[sale.ref]
            due = self.today + self.customers[o.buyer][2]
            self.invoices[i] = Invoice(ref, o.buyer, o.gross, o.base, due)
            self.billed[ref] = i
        elif op == "receivable":
            invoice = existing(self.invoices, i)
            totals = self.totals(i)
            return row(
                i, *invoice, *totals, "paid" if totals[0] == invoice.gross else "open"
            )
        elif op == "deposit":
            fresh(self.receipts, i)
            existing(self.customers, ref)
            require(c.amount > 0)
            self.receipts[i] = c
        elif op == "receipt":
            receipt = existing(self.receipts, i)
            return row(i, receipt.ref, receipt.actor, receipt.amount, self.available(i))
        elif op == "apply":
            fresh(self.applications, i)
            invoice = existing(self.invoices, ref)
            foreign, relieved, _ = self.totals(ref)
            require(foreign < invoice.gross, "conflict")
            receipt = existing(self.receipts, c.key)
            require(receipt.ref == invoice.buyer, "mismatch")
            require(receipt.actor != c.actor, "forbidden")
            require(0 < c.units <= min(10**9, invoice.gross - foreign))
            rate = self.current[self.customers[invoice.buyer][0]]
            cash = rounded(c.units * self.rates[rate])
            principal = (
                rounded((foreign + c.units) * invoice.base, invoice.gross) - relieved
            )
            require(cash > 0 and principal > 0, "dust")
            require(cash <= self.available(c.key), "funds")
            self.applications[i] = Application(
                ref, c.key, c.units, principal, cash, rate, c.actor
            )
        elif op == "allocation":
            return row(i, *existing(self.applications, i))
        elif op == "chase":
            fresh(self.cases, i)
            invoice = existing(self.invoices, ref)
            foreign, relieved, _ = self.totals(ref)
            require(foreign < invoice.gross and self.today > invoice.due, "notdue")
            require(c.day > self.today)
            require(
                all(
                    k in self.reviews or case[0] != ref
                    for k, case in self.cases.items()
                ),
                "duplicate",
            )
            self.cases[i] = ref, c.day, invoice.base - relieved, c.actor
        elif op == "review":
            ref, promise, _, _ = existing(self.cases, i)
            require(i not in self.reviews, "conflict")
            invoice = self.invoices[ref]
            if self.totals(ref)[0] == invoice.gross:
                self.reviews[i] = "resolved"
            else:
                require(self.today > promise, "early")
                self.reviews[i] = "broken"
                self.blocked.add(invoice.buyer)
        elif op == "collection":
            return row(i, *existing(self.cases, i), self.reviews.get(i, "promised"))
        elif op == "statement":
            fresh(self.statements, i)
            existing(self.customers, ref)
            cash = sum(r.amount for r in self.receipts.values() if r.ref == ref)
            applied = sum(
                a.cash
                for a in self.applications.values()
                if self.receipts[a.receipt].ref == ref
            )
            self.statements[i] = ref, self.today, *self.account(ref)[:3], cash - applied
        elif op == "history":
            return row(i, *existing(self.statements, i))
        else:
            raise Rejected("unknown")
