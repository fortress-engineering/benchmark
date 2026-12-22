"""Metered service audit. Reconstruct each cycle from the grants, readings
and signed corrections. Derive receivables from cash and dispute facts.
"""

from collections import Counter
from typing import NamedTuple

from .audit import Rejected, existing, fresh, require, row


MAX_RECEIPT = 2 * 10**11


class Application(NamedTuple):
    device: str
    order: str
    owner: str
    plan: str


class Cycle(NamedTuple):
    contract: str
    number: int
    plan: str
    start: int
    end: int


class Invoice(NamedTuple):
    cycle: Cycle
    units: int
    total: int
    due: int


def quote(plan, bands, units):
    """Intersect metered excess with the half-open marginal intervals.

    >>> from .audit import Command
    >>> p = Command(amount=101, units=3, tax=875)
    >>> quote(p, [(4, 10), (8, 3)], 9)
    (101, 3, 6, 46, 12, 159)
    >>> quote(p, [(4, 10), (8, 3)], 1)
    (101, 1, 0, 0, 8, 109)
    """
    require(0 <= units <= 10**7)
    used = min(plan.units, units)
    excess = units - used
    require(excess <= bands[-1][0], "ceiling")
    variable = lower = 0
    for upper, rate in bands:
        variable += max(0, min(excess, upper) - lower) * rate
        lower = upper
    base = plan.amount + variable
    tax = base * plan.tax // 10000
    return plan.amount, used, excess, variable, tax, base + tax


class Subscription:
    def __init__(self):
        self.today = 1
        self.plans = {}
        self.bands = {}
        self.band_ids = set()
        self.sealed = set()
        self.retired = set()
        self.applications = {}
        self.cycles = {}
        self.cancelled = set()
        self.stops = set()
        self.ended = set()
        self.changes = {}
        self.events = {}
        self.event_cycle = {}
        self.by_cycle = {}
        self.adjustments = {}
        self.by_event = {}
        self.invoices = {}
        self.billed = {}
        self.deposits = {}
        self.allocations = {}
        self.disputes = {}
        self.by_invoice = {}
        self.resolutions = {}
        self.exported = set()
        self.reports = {}

    def available(self, i):
        plan = existing(self.plans, i)
        require(i in self.sealed and i not in self.retired, "conflict")
        return plan

    def price(self, i, units):
        p = existing(self.plans, i)
        require(i in self.sealed, "conflict")
        return quote(p, self.bands[i], units)

    def status(self, i):
        if i in self.cancelled:
            return "cancelled"
        if i in self.ended:
            return "ended"
        if not self.cycles[i]:
            return "pending"
        return "paused" if self.cycles[i][-1] in self.billed else "active"

    def open_cycle(self, i):
        existing(self.applications, i)
        require(self.status(i) == "active", "conflict")
        return self.cycles[i][-1]

    def start(self, i, plan):
        end = self.today + self.plans[plan].day - 1
        require(end < 365000, "horizon")
        cycle = Cycle(i, len(self.cycles[i]) + 1, plan, self.today, end)
        self.cycles[i].append(cycle)
        self.by_cycle[cycle] = []
        self.changes.pop(i, None)

    def reading(self, i):
        return self.events[i].units + sum(
            self.adjustments[k].units for k in self.by_event[i]
        )

    def usage(self, cycle, through=None):
        return sum(
            self.reading(k)
            for k in self.by_cycle[cycle]
            if through is None or self.events[k].day <= through
        )

    def check_usage(self, cycle, delta):
        n = self.usage(cycle) + delta
        require(n <= 10**7, "ceiling")
        self.price(cycle.plan, n)

    def owner(self, i):
        return self.applications[self.invoices[i].cycle.contract].owner

    def payments(self):
        paid, spent = Counter(), Counter()
        for a in self.allocations.values():
            paid[a.ref] += a.amount
            spent[a.key] += a.amount
        return paid, spent

    def account(self, i, paid):
        dispute = self.by_invoice.get(i)
        credit = self.resolutions.get(dispute, (0, "-"))[0]
        balance = self.invoices[i].total - paid[i] - credit
        status = "open" if balance else "settled"
        if dispute is not None and dispute not in self.resolutions:
            status = "disputed"
        return paid[i], credit, balance, status

    def run(self, c, contact):
        op, i, ref, n = c.op, c.id, c.ref, c.units
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "plan":
            fresh(self.plans, i)
            require(2 <= c.day <= 90 and 1 <= c.amount <= 10**6)
            require(0 <= n <= 100000 and 0 <= c.tax <= 10000)
            self.plans[i] = c
            self.bands[i] = []
        elif op == "band":
            fresh(self.band_ids, i)
            bands = existing(self.bands, ref)
            require(ref not in self.sealed, "conflict")
            require((bands[-1][0] if bands else 0) < n <= 10**7)
            require(1 <= c.amount <= 10000)
            require(len(bands) < 12, "limit")
            bands.append((n, c.amount))
            self.band_ids.add(i)
        elif op == "seal":
            bands = existing(self.bands, i)
            require(i not in self.sealed, "conflict")
            require(bands, "empty")
            self.sealed.add(i)
        elif op == "withdraw":
            self.available(i)
            self.retired.add(i)
        elif op == "price":
            return row(i, *self.price(i, n))
        elif op == "apply":
            fresh(self.applications, i)
            self.available(c.key)
            d = contact(c, "service", "device", id=ref, version=2)[ref].split(":")
            require(d[2] == c.actor, "forbidden")
            require(d[5] == "active", "inactive")
            require(
                all(
                    a.device != ref or self.status(k) in ("cancelled", "ended")
                    for k, a in self.applications.items()
                ),
                "duplicate",
            )
            self.applications[i] = Application(ref, d[0], c.actor, c.key)
            self.cycles[i] = []
        elif op in {
            "contract",
            "activate",
            "cancel",
            "change",
            "stop",
            "renew",
            "terminate",
            "estimate",
        }:
            return self.contract(c, contact)
        elif op == "event":
            if i in self.events:
                prior = self.events[i]
                require(
                    (ref, c.day, n) == (prior.ref, prior.day, prior.units), "conflict"
                )
                return
            cycle = self.open_cycle(ref)
            require(cycle.start <= c.day <= min(cycle.end, self.today), "window")
            require(1 <= n <= 10**6)
            self.check_usage(cycle, n)
            self.events[i] = c
            self.event_cycle[i] = cycle
            self.by_cycle[cycle].append(i)
            self.by_event[i] = []
        elif op in ("adjust", "reading"):
            if op == "adjust":
                fresh(self.adjustments, i)
            key = ref if op == "adjust" else i
            event = existing(self.events, key)
            cycle = self.event_cycle[key]
            if op == "reading":
                return row(
                    i, event.ref, cycle.number, event.day, event.units, self.reading(i)
                )
            require(cycle not in self.billed, "conflict")
            require(c.actor != self.applications[event.ref].owner, "forbidden")
            require(0 < abs(n) <= 10**6 and self.reading(key) + n >= 0)
            self.check_usage(cycle, n)
            self.adjustments[i] = c
            self.by_event[key].append(i)
        elif op == "bill":
            fresh(self.invoices, i)
            cycle = self.open_cycle(ref)
            require(self.today > cycle.end, "early")
            units = self.usage(cycle)
            total = self.price(cycle.plan, units)[-1]
            self.invoices[i] = Invoice(cycle, units, total, self.today + 7)
            self.billed[cycle] = i
            if ref in self.stops:
                self.ended.add(ref)
        else:
            return self.finance(c, contact)

    def contract(self, c, contact):
        op, i = c.op, c.id
        app = existing(self.applications, i)
        state = self.status(i)
        if op == "contract":
            cycles = self.cycles[i]
            cycle = cycles[-1] if cycles else Cycle(i, 0, app.plan, 0, 0)
            core = (
                *app[:3],
                state,
                cycle.plan,
                self.changes.get(i, "-"),
                int(i in self.stops),
                cycle.number,
            )
            if c.version == 1:
                return row(i, *core)
            return row(i, *core, cycle.start, cycle.end)
        if op == "estimate":
            require(self.cycles[i], "conflict")
            cycle = self.cycles[i][-1]
            return row(i, *self.price(cycle.plan, self.usage(cycle)))
        if op == "activate":
            require(state == "pending", "conflict")
            order = contact(c, "merchant", "entitlement", id=app.order, version=2)
            terms = order[app.order].split(":")
            require(terms[0] == self.plans[app.plan].sku, "mismatch")
            require(int(terms[2]) > 0, "ineligible")
            self.start(i, app.plan)
        elif op == "renew":
            require(state == "paused" and i not in self.stops, "conflict")
            cycle = self.cycles[i][-1]
            account = self.account(self.billed[cycle], self.payments()[0])
            require(account[-1] == "settled", "balance")
            device = contact(c, "service", "device", id=app.device, version=2)
            terms = device[app.device].split(":")
            require(terms[5] == "active" and terms[2] == app.owner, "ineligible")
            self.start(i, self.changes.get(i, cycle.plan))
        elif op == "terminate":
            require(state == "paused" and i in self.stops, "conflict")
            self.ended.add(i)
        else:
            allowed = {
                "cancel": ("pending",),
                "change": ("active",),
                "stop": ("active", "paused"),
            }
            require(state in allowed[op], "conflict")
            require(c.actor == app.owner, "forbidden")
            if op == "cancel":
                self.cancelled.add(i)
            elif op == "stop":
                self.stops.add(i)
            else:
                plan = self.available(c.ref)
                current = self.cycles[i][-1].plan
                require(
                    c.ref != current and plan.sku == self.plans[current].sku,
                    "mismatch",
                )
                self.changes[i] = c.ref

    def finance(self, c, contact):
        op, i, ref, amount = c.op, c.id, c.ref, c.amount
        if op == "deposit":
            fresh(self.deposits, i)
            require(1 <= amount <= MAX_RECEIPT)
            self.deposits[i] = c
        elif op in ("pay", "dispute"):
            fresh(self.allocations if op == "pay" else self.disputes, i)
            invoice = existing(self.invoices, ref)
            paid, spent = self.payments()
            _, _, balance, state = self.account(ref, paid)
            require(state == "open", "conflict")
            if op == "pay":
                deposit = existing(self.deposits, c.key)
                require(deposit.actor == self.owner(ref), "mismatch")
                require(1 <= amount <= min(balance, MAX_RECEIPT))
                require(amount <= deposit.amount - spent[c.key], "funds")
                self.allocations[i] = c
            else:
                require(c.actor == self.owner(ref), "forbidden")
                require(self.today <= invoice.due, "late")
                fresh(self.by_invoice, ref)
                require(1 <= amount <= min(balance, MAX_RECEIPT))
                self.disputes[i] = c
                self.by_invoice[ref] = i
        elif op in ("resolve", "decision"):
            claim = existing(self.disputes, i)
            if op == "decision":
                status = "resolved" if i in self.resolutions else "pending"
                return row(
                    i,
                    claim.ref,
                    claim.actor,
                    claim.amount,
                    status,
                    *self.resolutions.get(i, (0, "-")),
                )
            require(i not in self.resolutions, "conflict")
            require(c.actor != claim.actor, "forbidden")
            require(0 <= amount <= claim.amount)
            self.resolutions[i] = amount, c.actor
        elif op in ("invoice", "earned", "export"):
            invoice = existing(self.invoices, i)
            cycle = invoice.cycle
            account = self.account(i, self.payments()[0])
            if op == "invoice":
                core = (
                    cycle.contract,
                    cycle.number,
                    cycle.start,
                    cycle.end,
                    invoice.units,
                    invoice.total,
                    invoice.due,
                )
                return row(i, *core) if c.version == 1 else row(i, *core, *account)
            if op == "earned":
                require(1 <= c.day <= self.today)
                plan = self.plans[cycle.plan]
                days = max(0, min(c.day, cycle.end) - cycle.start + 1)
                flat = plan.amount * days // plan.day
                price = self.price(cycle.plan, self.usage(cycle, c.day))
                variable = price[3]
                tax, credit = (price[4], account[1]) if c.day >= cycle.end else (0, 0)
                return row(i, flat, variable, tax, credit, flat + variable - credit)
            require(account[-1] == "settled", "conflict")
            if i not in self.exported:
                if account[0]:
                    contact(
                        c,
                        "merchant",
                        "fund",
                        id="U~" + i,
                        amount=account[0],
                        recovery="duplicate",
                    )
                self.exported.add(i)
        elif op in ("sealbook", "wallet"):
            if op == "sealbook":
                fresh(self.reports, i)
            paid, _ = self.payments()
            gross = cycles = applied = credit = owed = overdue = exported = 0
            for k, invoice in self.invoices.items():
                if self.owner(k) != c.actor:
                    continue
                cash, relief, balance, _ = self.account(k, paid)
                cycles += 1
                gross += invoice.total
                applied += cash
                credit += relief
                owed += balance
                if self.today > invoice.due:
                    overdue += balance
                if k in self.exported:
                    exported += cash
            if op == "wallet":
                total = sum(
                    d.amount for d in self.deposits.values() if d.actor == c.actor
                )
                return row(c.actor, total, applied, total - applied, owed, overdue)
            self.reports[i] = (
                c.actor,
                self.today,
                cycles,
                gross,
                credit,
                applied,
                applied - exported,
                exported,
                owed,
            )
        elif op == "report":
            data = existing(self.reports, i)
            return row(i, *(data[:6] if c.version == 1 else data))
        else:
            raise Rejected("unknown")
