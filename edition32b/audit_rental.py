"""Rental audit from asset diaries, custody records and escrow movements."""

from typing import NamedTuple

from .audit import Rejected, existing, fields, fresh, require, row


class Bill(NamedTuple):
    hire: int
    late: int
    usage: int
    damage: int
    total: int
    applied: int


class Rental:
    def __init__(self):
        self.today = 1
        self.classes = {}
        self.assets = {}
        self.diaries = {}
        self.disposals = {}
        self.snapshots = {}
        self.tariffs = {}
        self.renters = {}
        self.insurance = {}
        self.deposits = {}
        self.bookings = {}
        self.extensions = {}
        self.calendar = {}
        self.cancelled = set()
        self.pickups = {}
        self.returns = {}
        self.bills = {}
        self.payments = {}
        self.receipts = {}
        self.transfers = set()
        self.jobs = {}
        self.parts = set()
        self.fitted = set()
        self.certificates = {}

    def record(self, serial, state, meter=None):
        # Availability begins only at commission or successful inspection.
        self.diaries[serial].append((state, self.today, meter))

    def condition(self, serial):
        return self.diaries[serial][-1][0]

    def commission(self, serial):
        return next((d for s, d, _ in self.diaries[serial] if s == "available"), 0)

    def inspection(self, serial):
        return next(
            (d for s, d, _ in reversed(self.diaries[serial]) if s == "available"), 0
        )

    def meter(self, serial):
        return next(
            (m for _, _, m in reversed(self.diaries[serial]) if m is not None), 0
        )

    def valid(self, serial, end):
        return (
            self.inspection(serial) + self.classes[self.assets[serial].ref].day >= end
        )

    def value(self, serial, day):
        spec = self.classes[self.assets[serial].ref]
        retired, proceeds = self.disposals.get(serial, (None, 0))
        disposed = retired is not None and retired <= day
        age = (retired if disposed else day) - self.commission(serial)
        expense = (spec.amount - spec.tax) * min(age, spec.units) // spec.units
        book = spec.amount - expense
        if disposed:
            return spec.amount, expense, book, proceeds, proceeds - book
        return spec.amount, expense, book, 0, 0

    def capital(self, site):
        count = cost = expense = gain = 0
        for i, asset in self.assets.items():
            if asset.site == site and self.commission(i):
                price, dep, _, _, profit = self.value(i, self.today)
                if i in self.disposals:
                    gain += profit
                else:
                    count += 1
                    cost += price
                    expense += dep
        return site, self.today, count, cost, expense, cost - expense, gain

    def performance(self, serial):
        billed = collected = transferred = 0
        for i in self.calendar[serial]:
            if i in self.bills:
                bill = self.bills[i]
                billed += bill.total
                collected += bill.applied + self.paid(i)
                if i in self.transfers:
                    transferred += bill.total
        labor = sum(
            self.jobs[j].amount for j in self.certificates if self.jobs[j].ref == serial
        )
        depreciation = self.value(serial, self.today)[1]
        return (
            billed,
            collected,
            transferred,
            labor,
            depreciation,
            billed - labor - depreciation,
        )

    def run(self, c, contact):
        op, i, ref = c.op, c.id, c.ref
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "class":
            fresh(self.classes, i)
            require(1 <= c.units <= 36500 and 1 <= c.amount <= 10**6)
            require(1 <= c.day <= 3650 and 0 <= c.tax < c.amount)
            self.classes[i] = c
        elif op == "acquire":
            fresh(self.assets, i)
            existing(self.classes, ref)
            self.assets[i] = c._replace(day=self.today)
            self.diaries[i] = []
            self.calendar[i] = []
            self.record(i, "requested")
        elif op == "snapshot":
            fresh(self.snapshots, i)
            self.snapshots[i] = self.capital(c.site)
        elif op == "capital":
            return row(i, *existing(self.snapshots, i))
        elif op in (
            "reserve",
            "commission",
            "asset",
            "value",
            "retire",
            "inspect",
            "calendar",
            "performance",
        ):
            return self.asset(c, contact)
        elif op == "rate":
            fresh(self.tariffs, i)
            existing(self.classes, ref)
            require(
                1 <= c.amount <= 100000
                and 0 <= c.units <= 10000
                and 1 <= c.tax <= 10000
            )
            self.tariffs[i] = c
        elif op in ("renter", "insure", "deposit", "withdraw", "wallet", "lien"):
            return self.account(c, contact)
        elif op in ("book", "find", "extend"):
            return self.schedule(c)
        elif op in ("booking", "cancel", "pickup", "return", "assess"):
            return self.custody(c, contact)
        elif op in ("invoice", "pay", "settle"):
            return self.billing(c, contact)
        elif op in ("work", "secure", "install", "certify", "maintenance"):
            return self.repair(c, contact)
        else:
            raise Rejected("unknown")

    def asset(self, c, contact):
        op, i = c.op, c.id
        asset = existing(self.assets, i)
        state = self.condition(i)
        start = self.commission(i)
        if op == "asset":
            core = asset.ref, asset.site, asset.actor, state, start
            if c.version == 1:
                return row(i, *core)
            return row(
                i,
                *core,
                self.inspection(i),
                self.meter(i),
                self.disposals.get(i, (0,))[0],
            )
        if op == "calendar":
            return {
                j: fields(self.bookings[j].day, self.end(j), self.status(j))
                for j in self.calendar[i]
                if self.status(j) in ("reserved", "out")
            }
        if op == "reserve":
            if state == "held":
                return
            require(state == "requested", "conflict")
            contact(
                c,
                "warehouse",
                "reserve",
                id="L~" + i,
                site=asset.site,
                sku=self.classes[asset.ref].sku,
                units=1,
                recovery="duplicate",
            )
            self.record(i, "held")
        elif op == "commission":
            if state == "available":
                return
            require(state == "held", "conflict")
            contact(c, "warehouse", "dispatch", id="L~" + i, recovery="conflict")
            self.record(i, "available")
        elif op in ("value", "performance"):
            require(start, "conflict")
            if op == "performance":
                return row(i, *self.performance(i))
            require(start <= c.day <= self.today)
            return row(i, *self.value(i, c.day))
        elif op == "retire":
            require(state in ("available", "damaged"), "conflict")
            require(c.actor != asset.actor, "forbidden")
            require(all(self.status(j) != "reserved" for j in self.calendar[i]), "busy")
            require(0 <= c.amount <= 10**6)
            self.disposals[i] = self.today, c.amount
            self.record(i, "disposed")
        elif op == "inspect":
            require(state == "available", "conflict")
            require(c.actor != asset.actor, "forbidden")
            require(c.kind in ("clear", "fail"))
            self.record(i, "available" if c.kind == "clear" else "damaged")

    def credit(self, c, contact, buyer):
        account = contact(c, "sales", "account", id=buyer)[buyer].split(":")
        require(account[3] == "active" and int(account[5]) == 0, "credit")

    def wallet(self, renter):
        escrow = sum(n for owner, n in self.deposits.values() if owner == renter)
        held = debt = 0
        for i, booking in self.bookings.items():
            if booking.actor != renter or i in self.cancelled:
                continue
            if i in self.bills:
                escrow -= self.bills[i].applied
                debt += self.owed(i)
            else:
                held += self.security(i)
        return escrow, held, escrow - held, debt

    def account(self, c, contact):
        op, i, ref = c.op, c.id, c.ref
        if op == "renter":
            fresh(self.renters, i)
            require(all(b.ref != ref for b in self.renters.values()), "duplicate")
            require(0 < c.amount <= 10**10 and self.today <= c.day <= 365000)
            self.credit(c, contact, ref)
            self.renters[i] = c
            self.insurance[i] = c.day
        elif op in ("deposit", "withdraw"):
            fresh(self.deposits, i)
            renter = existing(self.renters, ref)
            require(0 < c.amount <= 10**10)
            escrow, _, free, _ = self.wallet(ref)
            if op == "deposit":
                require(escrow + c.amount <= renter.amount, "limit")
                self.deposits[i] = ref, c.amount
            else:
                require(c.amount <= free, "funds")
                self.deposits[i] = ref, -c.amount
        else:
            renter = existing(self.renters, i)
            if op == "insure":
                require(self.insurance[i] < c.day <= 365000)
                self.insurance[i] = c.day
            elif op == "wallet":
                return row(
                    i, renter.ref, self.insurance[i], renter.amount, *self.wallet(i)
                )
            else:
                return {
                    j: fields(self.owed(j), self.today - self.returns[j][0])
                    for j in self.bills
                    if self.bookings[j].actor == i and self.owed(j)
                }

    def status(self, i):
        if i in self.cancelled:
            return "cancelled"
        if i in self.bills:
            return "assessed"
        if i in self.returns:
            return "returned"
        return "out" if i in self.pickups else "reserved"

    def duration(self, i):
        return self.bookings[i].units + sum(self.extensions[i])

    def end(self, i):
        return self.bookings[i].day + self.duration(i) - 1

    def security(self, i):
        return self.tariffs[self.bookings[i].key].amount * self.duration(i)

    def vacant(self, serial, start, end, exclude=None):
        return all(
            j == exclude
            or self.status(j) != "reserved"
            or self.bookings[j].day > end
            or self.end(j) < start
            for j in self.calendar[serial]
        )

    def schedule(self, c):
        i, ref = c.id, c.ref
        if c.op == "find":
            tariff = existing(self.tariffs, ref)
            end = c.day + c.units - 1
            require(self.today <= c.day and 1 <= c.units <= 365 and end <= 365000)
            choices = [
                (self.meter(j), self.commission(j), j)
                for j, asset in self.assets.items()
                if asset.site == c.site
                and asset.ref == tariff.ref
                and self.condition(j) == "available"
                and self.valid(j, end)
                and self.vacant(j, c.day, end)
            ]
            require(choices, "empty")
            meter, _, serial = min(choices)
            return row(ref, serial, meter, end, c.units * tariff.amount)
        if c.op == "book":
            fresh(self.bookings, i)
            asset = existing(self.assets, ref)
            tariff = existing(self.tariffs, c.key)
            existing(self.renters, c.actor)
            booking = c
            end = c.day + c.units - 1
            require(self.today <= c.day and 1 <= c.units <= 365 and end <= 365000)
            require(self.condition(ref) == "available", "conflict")
            require(asset.ref == tariff.ref, "mismatch")
        else:
            booking = existing(self.bookings, i)
            require(self.status(i) in ("reserved", "out"), "conflict")
            require(self.today <= self.end(i), "late")
            end = self.end(i) + c.units
            require(c.units > 0 and self.duration(i) + c.units <= 365 and end <= 365000)
            tariff = self.tariffs[booking.key]
        require(self.valid(booking.ref, end), "inspection")
        require(self.vacant(booking.ref, booking.day, end, i), "busy")
        require(self.insurance[booking.actor] >= end, "insurance")
        _, _, free, debt = self.wallet(booking.actor)
        require(not debt, "debt")
        require(free >= tariff.amount * c.units, "funds")
        if c.op == "book":
            self.bookings[i] = c
            self.calendar[ref].append(i)
            self.extensions[i] = []
        else:
            self.extensions[i].append(c.units)

    def custody(self, c, contact):
        op, i = c.op, c.id
        booking = existing(self.bookings, i)
        serial, renter = booking.ref, booking.actor
        asset = self.assets[serial]
        state = self.status(i)
        if op == "booking":
            return row(
                i,
                serial,
                booking.key,
                renter,
                booking.day,
                self.end(i),
                self.security(i),
                state,
                self.pickups.get(i, (0,))[0],
                self.returns.get(i, (0,))[0],
            )
        if op in ("cancel", "pickup"):
            require(state == "reserved", "conflict")
            require(c.actor == renter, "forbidden")
            if op == "cancel":
                self.cancelled.add(i)
                return
            require(booking.day <= self.today <= self.end(i), "window")
            require(self.condition(serial) == "available", "busy")
            require(self.valid(serial, self.end(i)), "inspection")
            require(not self.wallet(renter)[3], "debt")
            self.credit(c, contact, self.renters[renter].ref)
            self.pickups[i] = self.today, self.meter(serial)
            self.record(serial, "out")
        elif op == "return":
            require(state == "out", "conflict")
            require(c.actor == asset.actor, "forbidden")
            require(0 <= c.units - self.pickups[i][1] <= 10**6)
            self.returns[i] = self.today, c.units
            self.record(serial, "awaiting", c.units)
        elif op == "assess":
            require(state == "returned", "conflict")
            require(c.actor not in (asset.actor, renter), "forbidden")
            require(
                (c.kind == "clear" and c.amount == 0)
                or (
                    c.kind == "damage"
                    and 0 < c.amount <= self.classes[asset.ref].amount
                )
            )
            tariff = self.tariffs[booking.key]
            day, meter = self.returns[i]
            hire = self.security(i)
            late = max(0, day - self.end(i)) * 2 * tariff.amount
            excess = meter - self.pickups[i][1] - self.duration(i) * tariff.units
            usage = max(0, excess) * tariff.tax
            total = hire + late + usage + c.amount
            self.bills[i] = Bill(hire, late, usage, c.amount, total, min(hire, total))
            self.receipts[i] = []
            self.record(serial, "damaged" if c.amount else "available")

    def paid(self, i):
        return sum(self.payments[p].amount for p in self.receipts[i])

    def owed(self, i):
        bill = self.bills[i]
        return bill.total - bill.applied - self.paid(i)

    def billing(self, c, contact):
        if c.op == "pay":
            fresh(self.payments, c.id)
        i = c.ref if c.op == "pay" else c.id
        booking = existing(self.bookings, i)
        require(i in self.bills, "conflict")
        bill = self.bills[i]
        if c.op == "invoice":
            if c.version == 1:
                return row(i, *bill)
            return row(i, *bill, self.paid(i), self.owed(i))
        if c.op == "pay":
            require(c.actor == booking.actor, "forbidden")
            require(0 < c.amount <= min(2 * 10**11, self.owed(i)))
            self.payments[c.id] = c
            self.receipts[i].append(c.id)
        elif i not in self.transfers:
            require(not self.owed(i), "balance")
            contact(
                c,
                "merchant",
                "fund",
                id="L~" + i,
                amount=bill.total,
                recovery="duplicate",
            )
            self.transfers.add(i)

    def repair(self, c, contact):
        op, i = c.op, c.id
        if op == "work":
            fresh(self.jobs, i)
            asset = existing(self.assets, c.ref)
            require(self.condition(c.ref) == "damaged", "conflict")
            require(c.actor != asset.actor, "forbidden")
            require(0 < c.units <= 10**6 and 0 < c.amount <= 10**6)
            self.jobs[i] = c
            self.record(c.ref, "repairing")
            return
        job = existing(self.jobs, i)
        asset = self.assets[job.ref]
        state, inspector = self.certificates.get(i, ("planned", "-"))
        if i not in self.certificates:
            if i in self.fitted:
                state = "fitted"
            elif i in self.parts:
                state = "held"
        if op == "maintenance":
            return row(
                i, job.ref, job.sku, job.units, job.amount, job.actor, state, inspector
            )
        if op == "secure":
            if state == "held":
                return
            require(state == "planned", "conflict")
            contact(
                c,
                "warehouse",
                "reserve",
                id="L~P~" + i,
                site=asset.site,
                sku=job.sku,
                units=job.units,
                recovery="duplicate",
            )
            self.parts.add(i)
        elif op == "install":
            if state == "fitted":
                return
            require(state == "held", "conflict")
            require(c.actor == job.actor, "forbidden")
            contact(c, "warehouse", "dispatch", id="L~P~" + i, recovery="conflict")
            self.fitted.add(i)
        elif op == "certify":
            require(state == "fitted", "conflict")
            require(c.actor not in (asset.actor, job.actor), "forbidden")
            require(c.kind in ("pass", "fail"))
            passed = c.kind == "pass"
            self.certificates[i] = ("certified" if passed else "failed"), c.actor
            self.record(job.ref, "available" if passed else "damaged")
