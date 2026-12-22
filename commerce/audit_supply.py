"""Purchasing audit. Derive balances and fulfillment from the original awards,
consignments, and accepted payment confirmations. Dates are office-local.
"""

from typing import NamedTuple

from .audit import existing, fresh, require, row


class Bid(NamedTuple):
    tender: str
    terms: str
    price: int
    vendor: str
    gross: int
    tax: int
    arrival: int


class Award(NamedTuple):
    bid: str
    actor: str
    days: int


class Lot(NamedTuple):
    purchase: str
    slot: str
    units: int
    gross: int
    tax: int


class Invoice(NamedTuple):
    lot: str
    gross: int
    tax: int
    due: int
    actor: str


class Supply:
    def __init__(self):
        self.today = 1
        self.vendors = {}
        self.suspended = set()
        self.terms = {}
        self.rescinded = set()
        self.plans = {}
        self.targets = set()
        self.observations = {}
        self.tenders = {}
        self.withdrawn = set()
        self.bids = {}
        self.winners = {}
        self.awards = {}
        self.terminated = set()
        self.slots = {}
        self.dates = set()
        self.lots = {}
        self.arrivals = {}
        self.checkers = {}
        self.stocked = set()
        self.invoices = {}
        self.by_lot = {}
        self.resolvers = {}
        self.approvers = {}
        self.sent = set()
        self.paid = {}

    def run(self, c, contact):
        op, i, amount, day = c.op, c.id, c.amount, c.day
        if op == "advance":
            require(self.today < day <= 365000, "stale")
            self.today = day
        elif op == "supplier":
            fresh(self.vendors, i)
            require(amount > 0 and 1 <= day <= 120 and c.kind in ("domestic", "import"))
            self.vendors[i] = c.kind, amount, day
        elif op in ("suspend", "reinstate", "revise", "partner", "quality", "aging"):
            kind, limit, days = existing(self.vendors, i)
            if op == "partner":
                status = "suspended" if i in self.suspended else "active"
                return row(i, kind, status, limit, days, *self.balances()[i])
            if op == "quality":
                return row(i, *self.quality(i))
            if op == "aging":
                return row(i, *self.aging(i))
            if op == "revise":
                require(amount > 0 and 1 <= day <= 120)
                require(amount >= self.balances()[i][0], "exposure")
                self.vendors[i] = kind, amount, day
            else:
                require((i in self.suspended) == (op == "reinstate"), "conflict")
                self.suspended.symmetric_difference_update({i})
        elif op == "terms":
            fresh(self.terms, i)
            existing(self.vendors, c.ref)
            require(c.ref not in self.suspended, "suspended")
            require(
                1 <= amount <= 100000
                and c.units > 0
                and 0 <= c.tax <= 5000
                and day >= self.today
            )
            self.terms[i] = c
        elif op in ("agreement", "rescind"):
            t = existing(self.terms, i)
            if op == "agreement":
                state = "rescinded" if i in self.rescinded else "active"
                return row(i, t.ref, t.sku, t.amount, t.units, t.tax, t.day, state)
            require(i not in self.rescinded, "conflict")
            self.rescinded.add(i)
        elif op in (
            "plan",
            "survey",
            "forecast",
            "solicit",
            "bid",
            "rank",
            "award",
            "withdraw",
            "tender",
            "terminate",
            "purchase",
        ):
            return self.planning(c, contact)
        elif op in ("slot", "window", "book", "arrive", "accept", "putaway", "inbound"):
            return self.custody(c, contact)
        else:
            return self.settlement(c, contact)

    def bid_for(self, purchase):
        return self.bids[self.awards[purchase].bid]

    def balances(self):
        # A partially paid award still consumes its entire limit.
        totals = {v: [0, 0] for v in self.vendors}
        unpaid_units = {}
        for i, award in self.awards.items():
            if i not in self.terminated:
                bid = self.bids[award.bid]
                unpaid_units[i] = self.tenders[bid.tender].units
        for i, invoice in self.invoices.items():
            lot = self.lots[invoice.lot]
            if i in self.paid:
                unpaid_units[lot.purchase] -= lot.units
            elif invoice.due < self.today:
                totals[self.bid_for(lot.purchase).vendor][1] += lot.gross
        for i, units in unpaid_units.items():
            if units:
                bid = self.bid_for(i)
                totals[bid.vendor][0] += bid.gross
        return totals

    def bidding(self, i):
        tender = existing(self.tenders, i)
        require(i not in self.withdrawn and i not in self.winners, "conflict")
        return tender

    def winner(self, tender):
        balances = self.balances()
        eligible = []
        for i, bid in self.bids.items():
            if bid.tender != tender or bid.vendor in self.suspended:
                continue
            if bid.terms in self.rescinded or self.terms[bid.terms].day < self.today:
                continue
            exposure, arrears = balances[bid.vendor]
            if not arrears and exposure + bid.gross <= self.vendors[bid.vendor][1]:
                eligible.append((bid.gross, bid.arrival, i))
        require(eligible, "empty")
        return min(eligible)[2]

    def planning(self, c, contact):
        op, i, ref, n = c.op, c.id, c.ref, c.units
        if op == "plan":
            fresh(self.plans, i)
            require(0 <= n < c.amount)
            fresh(self.targets, (c.site, c.sku))
            self.targets.add((c.site, c.sku))
            self.plans[i] = c
        elif op in ("survey", "forecast"):
            plan = existing(self.plans, i)
            if op == "forecast":
                return row(
                    i,
                    plan.site,
                    plan.sku,
                    plan.units,
                    plan.amount,
                    *self.observations.get(i, (0, 0, 0)),
                )
            result = contact(
                c, "warehouse", "stock", id="", site=plan.site, sku=plan.sku
            )
            stock, reserved, _, _, capacity, status = result[plan.sku].split(":")
            require(status == "open", "frozen")
            free = int(stock) - int(reserved)
            suggest = (
                min(plan.amount - free, int(capacity)) if free <= plan.units else 0
            )
            self.observations[i] = free, suggest, self.today
        elif op == "solicit":
            fresh(self.tenders, i)
            existing(self.plans, ref)
            free, available, day = self.observations.get(ref, (0, 0, 0))
            require(day == self.today, "stale")
            require(0 < n <= available and c.day > self.today)
            self.observations[ref] = free, available - n, day
            self.tenders[i] = c
        elif op == "tender":
            t = existing(self.tenders, i)
            status = "awarded" if i in self.winners else "bidding"
            if i in self.withdrawn:
                status = "withdrawn"
            return row(
                i, t.ref, t.units, t.day, t.actor, status, self.winners.get(i, "-")
            )
        elif op == "withdraw":
            t = self.bidding(i)
            require(t.actor == c.actor, "forbidden")
            self.withdrawn.add(i)
            self.observations.pop(t.ref, None)
        elif op == "bid":
            fresh(self.bids, i)
            t = self.bidding(ref)
            a = existing(self.terms, c.key)
            require(a.sku == self.plans[t.ref].sku, "mismatch")
            require(c.key not in self.rescinded and a.day >= self.today, "expired")
            require(a.ref not in self.suspended, "suspended")
            require(self.today <= t.day, "late")
            require(
                t.units % a.units == 0 and 0 < c.amount <= a.amount and c.day > t.day
            )
            require(
                all((b.tender, b.vendor) != (ref, a.ref) for b in self.bids.values()),
                "duplicate",
            )
            net = c.amount * t.units
            tax = (net * a.tax + 5000) // 10000
            self.bids[i] = Bid(ref, c.key, c.amount, a.ref, net + tax, tax, c.day)
        elif op == "rank":
            self.bidding(i)
            key = self.winner(i)
            bid = self.bids[key]
            return row(i, key, bid.vendor, bid.gross, bid.tax, bid.arrival)
        elif op == "award":
            fresh(self.awards, i)
            t = self.bidding(ref)
            require(self.today > t.day, "early")
            require(c.actor != t.actor, "forbidden")
            key = self.winner(ref)
            days = self.vendors[self.bids[key].vendor][2]
            self.awards[i] = Award(key, c.actor, days)
            self.winners[ref] = key
        else:
            award = existing(self.awards, i)
            bid = self.bids[award.bid]
            total = self.tenders[bid.tender].units
            planned, received, billed, paid = self.progress(i)
            if op == "terminate":
                require(i not in self.terminated and not planned, "conflict")
                require(c.actor == award.actor, "forbidden")
                self.terminated.add(i)
                return
            status = "terminated" if i in self.terminated else "ordered"
            if received == total:
                status = "complete" if paid == total else "delivered"
            return row(
                i,
                bid.vendor,
                award.bid,
                total,
                bid.gross,
                bid.tax,
                bid.arrival,
                status,
                planned,
                received,
                billed,
                paid,
            )

    def progress(self, purchase):
        planned = received = billed = paid = 0
        for i, lot in self.lots.items():
            if lot.purchase == purchase:
                planned += lot.units
                if i in self.stocked:
                    received += lot.units
                if i in self.by_lot:
                    billed += lot.units
                    if self.by_lot[i] in self.paid:
                        paid += lot.units
        return planned, received, billed, paid

    def available(self, slot):
        return self.slots[slot].units - sum(
            lot.units for lot in self.lots.values() if lot.slot == slot
        )

    def custody(self, c, contact):
        op, i, ref, n = c.op, c.id, c.ref, c.units
        if op == "slot":
            fresh(self.slots, i)
            require(c.day >= self.today and n > 0)
            fresh(self.dates, (c.site, c.day))
            self.dates.add((c.site, c.day))
            self.slots[i] = c
        elif op == "window":
            s = existing(self.slots, i)
            return row(i, s.site, s.day, s.units, self.available(i))
        elif op == "book":
            fresh(self.lots, i)
            existing(self.awards, ref)
            bid = self.bid_for(ref)
            tender = self.tenders[bid.tender]
            planned, stocked, _, _ = self.progress(ref)
            require(ref not in self.terminated and stocked < tender.units, "conflict")
            slot = existing(self.slots, c.key)
            require(slot.site == self.plans[tender.ref].site, "mismatch")
            require(slot.day >= self.today, "late")
            require(n > 0)
            require(planned + n <= tender.units, "shortage")
            require(n <= self.available(c.key), "capacity")
            tax = (
                planned + n
            ) * bid.tax // tender.units - planned * bid.tax // tender.units
            self.lots[i] = Lot(ref, c.key, n, n * bid.price + tax, tax)
        else:
            lot = existing(self.lots, i)
            bid = self.bid_for(lot.purchase)
            if op == "inbound":
                day, clerk = self.arrivals.get(i, (0, "-"))
                status = "received" if day else "scheduled"
                if i in self.checkers:
                    status = "stocked" if i in self.stocked else "cleared"
                return row(
                    i,
                    *lot,
                    status,
                    day,
                    max(day - bid.arrival, 0),
                    clerk,
                    self.checkers.get(i, "-"),
                )
            if op == "arrive":
                require(i not in self.arrivals, "conflict")
                require(self.today >= self.slots[lot.slot].day, "early")
                require(c.actor != self.awards[lot.purchase].actor, "forbidden")
                self.arrivals[i] = self.today, c.actor
            elif op == "accept":
                require(i in self.arrivals and i not in self.checkers, "conflict")
                require(c.actor != self.arrivals[i][1], "forbidden")
                self.checkers[i] = c.actor
            elif i not in self.stocked:
                require(i in self.checkers, "conflict")
                plan = self.plans[self.tenders[bid.tender].ref]
                contact(
                    c,
                    "warehouse",
                    "receive",
                    id="P:" + i,
                    site=plan.site,
                    sku=plan.sku,
                    units=lot.units,
                    recovery="duplicate",
                )
                self.stocked.add(i)

    def quality(self, vendor):
        total = sum(
            self.tenders[self.bid_for(i).tender].units
            for i in self.awards
            if i not in self.terminated and self.bid_for(i).vendor == vendor
        )
        stocked = late = days = 0
        for i in self.stocked:
            lot = self.lots[i]
            bid = self.bid_for(lot.purchase)
            if bid.vendor == vendor:
                stocked += lot.units
                delay = self.arrivals[i][0] - bid.arrival
                if delay > 0:
                    late += lot.units
                    days += lot.units * delay
        return stocked, late, days, total - stocked

    def status(self, i):
        if i in self.paid:
            return "paid"
        if i in self.sent:
            return "sent"
        if i in self.approvers:
            return "approved"
        inv = self.invoices[i]
        if i in self.resolvers or inv[1:3] == self.lots[inv.lot][3:]:
            return "pending"
        return "disputed"

    def settlement(self, c, contact):
        op, i, ref = c.op, c.id, c.ref
        if op == "invoice":
            fresh(self.invoices, i)
            lot = existing(self.lots, ref)
            require(ref in self.stocked, "conflict")
            fresh(self.by_lot, ref)
            require(0 < c.amount <= 10**12 and 0 <= c.tax <= c.amount)
            due = self.today + self.awards[lot.purchase].days
            self.invoices[i] = Invoice(ref, c.amount, c.tax, due, c.actor)
            self.by_lot[ref] = i
            return
        require(op in ("resolve", "approve", "remit", "clear", "bill"), "unknown")
        inv = existing(self.invoices, i)
        lot = self.lots[inv.lot]
        state = self.status(i)
        if op == "bill":
            return row(
                i,
                *inv[:4],
                state,
                inv.actor,
                self.resolvers.get(i, "-"),
                self.approvers.get(i, "-"),
                self.paid.get(i, 0),
            )
        if op == "resolve":
            require(state == "disputed", "conflict")
            require(c.actor != inv.actor, "forbidden")
            require((c.amount, c.tax) == (lot.gross, lot.tax), "mismatch")
            self.resolvers[i] = c.actor
        elif op == "approve":
            require(state == "pending", "conflict")
            require(
                c.actor
                not in (
                    inv.actor,
                    self.resolvers.get(i),
                    self.arrivals[inv.lot][1],
                    self.awards[lot.purchase].actor,
                ),
                "forbidden",
            )
            self.approvers[i] = c.actor
        elif op == "remit":
            if state in ("sent", "paid"):
                return
            require(state == "approved", "conflict")
            contact(
                c,
                "merchant",
                "payout",
                id="P:" + i,
                actor=self.approvers[i],
                amount=lot.gross,
                recovery="duplicate",
            )
            self.sent.add(i)
        elif state != "paid":
            require(state == "sent", "conflict")
            key = "P:" + i
            payment = contact(c, "merchant", "payment", id=key)[key].split(":")
            require(payment[4] == "settled", "waiting")
            require(
                (payment[0], int(payment[2]), payment[5])
                == ("payout", lot.gross, self.approvers[i]),
                "disputed",
            )
            self.paid[i] = self.today

    def aging(self, vendor):
        result = [0] * 5
        for i, inv in self.invoices.items():
            lot = self.lots[inv.lot]
            if i not in self.paid and self.bid_for(lot.purchase).vendor == vendor:
                age = self.today - inv.due
                result[sum(age > d for d in (0, 30, 60))] += lot.gross
                if self.status(i) == "disputed":
                    result[4] += lot.gross
        return result
