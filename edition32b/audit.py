"""Independent in-memory behavioral audit of network 3.2B, contract 1.

Replay one serialized history per Audit instance. The host controls admission and
delivery. Only peer effects can survive a rejected top-level command. Financial
balances and return states are projections of independent business facts.
"""

from collections import Counter
from typing import NamedTuple


class Command(NamedTuple):
    op: str = ""
    id: str = ""
    ref: str = ""
    key: str = ""
    sku: str = ""
    site: str = ""
    actor: str = ""
    kind: str = ""
    units: int = 0
    amount: int = 0
    tax: int = 0
    day: int = 0
    version: int = 0
    service: str = ""
    fault: str = ""


class Rejected(Exception):
    pass


def require(test, code="invalid"):
    if not test:
        raise Rejected(code)


def existing(index, key):
    require(key in index, "missing")
    return index[key]


def fresh(index, key):
    require(key not in index, "duplicate")


def fields(*values):
    return ":".join(map(str, values))


def row(key, *values):
    return {str(key): fields(*values)}


class Warehouse:
    def __init__(self):
        self.capacity = {}
        self.mode = {}
        self.purchases = set()
        self.adjustments = {}
        self.arrivals = {}
        self.decisions = {}
        self.reservations = {}
        self.terminal = {}
        # Counts by site and SKU. Occupancy includes uninspected arrivals.
        self.saleable = Counter()
        self.quarantine = Counter()
        self.scrap = Counter()
        self.reserved = Counter()
        self.occupied = Counter()

    def space(self, site):
        return existing(self.capacity, site) - self.occupied[site]

    def check_open(self, site):
        require(existing(self.mode, site) == "open", "frozen")

    def check_free(self, location, units):
        require(self.saleable[location] - self.reserved[location] >= units, "shortage")

    def run(self, c):
        op, i, site, sku, n = c.op, c.id, c.site, c.sku, c.units
        location = site, sku
        if op == "site":
            fresh(self.capacity, i)
            require(n > 0)
            self.capacity[i] = n
            self.mode[i] = "open"
        elif op == "restrict":
            existing(self.capacity, i)
            require(c.kind in ("open", "frozen"))
            self.mode[i] = c.kind
        elif op in ("receive", "dock"):
            receipt = c.ref, site, sku, n
            if op == "receive":
                fresh(self.purchases, i)
            elif i in self.arrivals:
                require(self.arrivals[i] == receipt, "conflict")
                return
            require(n > 0)
            self.check_open(site)
            require(self.space(site) >= n, "capacity")
            self.occupied[site] += n
            if op == "receive":
                self.purchases.add(i)
                self.saleable[location] += n
            else:
                self.arrivals[i] = receipt
                self.quarantine[location] += n
        elif op == "inspect":
            _, site, sku, n = existing(self.arrivals, i)
            require(i not in self.decisions, "conflict")
            require(c.kind in ("release", "scrap"))
            self.decisions[i] = c.kind, c.actor
            self.quarantine[site, sku] -= n
            if c.kind == "release":
                self.saleable[site, sku] += n
            else:
                self.occupied[site] -= n
                self.scrap[site, sku] += n
        elif op == "receipt":
            return row(
                i, *existing(self.arrivals, i), *self.decisions.get(i, ("pending", "-"))
            )
        elif op == "reserve":
            fresh(self.reservations, i)
            require(n > 0)
            self.check_open(site)
            self.check_free(location, n)
            self.reservations[i] = site, sku, n
            self.reserved[location] += n
        elif op in ("cancel", "dispatch"):
            site, sku, n = existing(self.reservations, i)
            require(i not in self.terminal, "conflict")
            if op == "dispatch":
                self.check_open(site)
                self.saleable[site, sku] -= n
                self.occupied[site] -= n
                self.terminal[i] = "dispatched"
            else:
                self.terminal[i] = "cancelled"
            self.reserved[site, sku] -= n
        elif op == "reservation":
            return row(
                i, *existing(self.reservations, i), self.terminal.get(i, "active")
            )
        elif op == "move":
            dest = c.ref
            require(n > 0 and site != dest)
            existing(self.capacity, site)
            existing(self.capacity, dest)
            self.check_open(site)
            self.check_open(dest)
            self.check_free(location, n)
            require(self.space(dest) >= n, "capacity")
            self.saleable[location] -= n
            self.occupied[site] -= n
            self.saleable[dest, sku] += n
            self.occupied[dest] += n
        elif op == "adjust":
            terms = site, sku, c.amount, c.tax, n, c.actor
            if i in self.adjustments:
                require(self.adjustments[i] == terms, "conflict")
                return
            require(all(0 <= value <= 10**6 for value in (n, c.amount, c.tax)))
            self.check_open(site)
            require(
                (self.saleable[location], self.reserved[location]) == (c.amount, c.tax),
                "stale",
            )
            require(n >= c.tax, "shortage")
            delta = n - c.amount
            require(self.space(site) >= delta, "capacity")
            self.adjustments[i] = terms
            self.occupied[site] += delta
            self.saleable[location] = n
        elif op == "adjustment":
            return row(i, *existing(self.adjustments, i))
        elif op == "stock":
            return row(
                sku,
                self.saleable[location],
                self.reserved[location],
                self.quarantine[location],
                self.scrap[location],
                self.space(site),
                self.mode[site],
            )
        else:
            raise Rejected("unknown")


class Claim(NamedTuple):
    order: str
    site: str
    units: int
    requester: str
    gross: int
    tax: int


class Transfer(NamedTuple):
    kind: str
    ref: str
    amount: int
    tax: int
    originator: str


class Audit:
    def __init__(self):
        from .audit_assurance import Assurance
        from .audit_count import Count
        from .audit_fleet import Fleet
        from .audit_ledger import Ledger
        from .audit_plant import Plant
        from .audit_rental import Rental
        from .audit_sales import Sales
        from .audit_scheduler import Scheduler
        from .audit_service import Service
        from .audit_subscription import Subscription
        from .audit_supply import Supply

        self.assurance = Assurance()
        self.count = Count()
        self.fleet = Fleet()
        self.ledger = Ledger()
        self.plant = Plant()
        self.rental = Rental()
        self.sales = Sales()
        self.scheduler = Scheduler()
        self.service = Service()
        self.subscription = Subscription()
        self.supply = Supply()
        self.warehouse = Warehouse()
        self.effects = {}
        self.parcels = {}
        self.delivered = set()
        self.orders = {}
        self.allocated = Counter()
        self.claims = {}
        self.docked = set()
        self.approvals = {}
        self.labels = {}
        self.by_claim = {}
        self.moving = set()
        self.arrived = set()
        self.deposits = {}
        self.transfers = {}
        self.refunds = {}
        self.voided = set()
        self.authorized = {}
        self.posted = {}
        self.reversed = {}
        self.lines = {}
        self.observed = set()
        self.resolutions = {}
        self.books = {}
        self.adjustments = {}

    def execute(self, c: dict) -> dict:
        # Go JSON fields are case insensitive. Extra fields have no effect.
        command = Command(
            **{
                k.lower(): v
                for k, v in c.items()
                if k.lower() in Command._fields and v is not None
            }
        )
        try:
            require(
                (command.service, command.op)
                not in {("warehouse", "dock"), ("bank", "send"), ("carrier", "book")},
                "forbidden",
            )
            if command.service == "sales":
                rows = self.sales.run(command, self.contact)
            elif command.service == "supply":
                rows = self.supply.run(command, self.contact)
            elif command.service == "service":
                rows = self.service.run(command, self.contact)
            elif command.service == "plant":
                rows = self.plant.run(command, self.contact)
            elif command.service == "fleet":
                rows = self.fleet.run(command, self.contact)
            elif command.service == "ledger":
                rows = self.ledger.run(command, self.contact)
            elif command.service == "subscription":
                rows = self.subscription.run(command, self.contact)
            elif command.service == "assurance":
                rows = self.assurance.run(command, self.contact)
            elif command.service == "count":
                rows = self.count.run(command, self.contact)
            elif command.service == "rental":
                rows = self.rental.run(command, self.contact)
            elif command.service == "scheduler":
                rows = self.scheduler.run(command, self.contact)
            else:
                rows = self.peer(command)
            return dict(Code="ok", Rows=rows)
        except Rejected as error:
            return dict(Code=str(error), Rows=None)

    def peer(self, c, origin=""):
        i = c.id
        route = c.service, c.op
        if route == ("warehouse", "adjust"):
            require(origin == "count", "forbidden")
        if i.startswith("L~") and origin != "rental":
            require(
                route
                not in {
                    ("warehouse", "reserve"),
                    ("warehouse", "cancel"),
                    ("warehouse", "dispatch"),
                    ("merchant", "fund"),
                },
                "forbidden",
            )
        if i.startswith("U~") and origin != "subscription":
            require(route != ("merchant", "fund"), "forbidden")
        if i.startswith("Q~") and origin != "assurance":
            require(
                route
                not in {
                    ("warehouse", "reserve"),
                    ("warehouse", "cancel"),
                    ("warehouse", "dispatch"),
                    ("merchant", "payout"),
                    ("merchant", "refund"),
                    ("merchant", "void"),
                    ("merchant", "reverse"),
                },
                "forbidden",
            )
        if i.startswith("P:") and origin != "supply":
            require(
                (c.service, c.op)
                not in {
                    ("merchant", "payout"),
                    ("merchant", "refund"),
                    ("merchant", "void"),
                    ("merchant", "reverse"),
                    ("warehouse", "receive"),
                },
                "forbidden",
            )
        if i.startswith("S~") and origin != "sales":
            require(
                (c.service, c.op)
                not in {
                    ("merchant", "order"),
                    ("warehouse", "reserve"),
                    ("warehouse", "cancel"),
                    ("warehouse", "dispatch"),
                    ("carrier", "book"),
                },
                "forbidden",
            )
        if i.startswith("R~") and origin != "service":
            require(
                (c.service, c.op)
                not in {
                    ("warehouse", "reserve"),
                    ("warehouse", "cancel"),
                    ("warehouse", "dispatch"),
                    ("carrier", "book"),
                },
                "forbidden",
            )
        if i.startswith("W~") and origin != "fleet":
            require(
                c.service != "warehouse"
                or c.op not in {"reserve", "cancel", "dispatch", "receive"},
                "forbidden",
            )
        if i.startswith("M~") and origin != "plant":
            require(
                c.service != "warehouse"
                or c.op not in {"reserve", "cancel", "dispatch", "receive"},
                "forbidden",
            )
        if origin == "scheduler" and route in self.scheduler.actions.values():
            if c.service != "merchant":
                return getattr(self, c.service).run(c, self.contact)
        if origin == "rental" and route == ("sales", "account"):
            return self.sales.run(c, self.contact)
        if origin == "subscription" and route == ("service", "device"):
            return self.service.run(c, self.contact)
        if origin == "assurance":
            if route == ("plant", "trace"):
                return self.plant.run(c, self.contact)
            if c.service == "sales" and c.op in {"progress", "offer"}:
                return self.sales.run(c, self.contact)
            if c.service == "service" and c.op in {"device", "bulletin", "case"}:
                return self.service.run(c, self.contact)
        if origin == "ledger":
            if (c.service, c.op) == ("plant", "entry"):
                return self.plant.run(c, self.contact)
            if (c.service, c.op) == ("sales", "receivable"):
                return self.sales.run(c, self.contact)
            if (c.service, c.op) == ("service", "invoice"):
                return self.service.run(c, self.contact)
        if c.service == "merchant":
            return self.merchant(c)
        if c.service == "warehouse":
            return self.warehouse.run(c)
        if c.service == "bank":
            if c.op == "audit":
                return {key: fields(*effect) for key, effect in self.effects.items()}
            if c.op in ("send", "reconcile"):
                effect = c.kind, c.amount
                if i in self.effects:
                    require(self.effects[i] == effect, "disputed")
                else:
                    require(c.op == "send", "unmatched")
                    self.effects[i] = effect
                return
        if c.service == "carrier":
            if c.op == "audit":
                return {
                    key: fields(*parcel, str(key in self.delivered).lower())
                    for key, parcel in self.parcels.items()
                }
            if c.op == "book":
                parcel = c.ref, c.site, c.units
                require(self.parcels.get(i, parcel) == parcel, "disputed")
                self.parcels[i] = parcel
                return
            if c.op in ("track", "deliver"):
                existing(self.parcels, i)
                if c.op == "deliver":
                    self.delivered.add(i)
                else:
                    require(i in self.delivered, "waiting")
                return
        raise Rejected("unknown")

    def contact(self, c, service, op, *, recovery=None, **terms):
        """A peer may commit even if the initiating office hears nothing.

        >>> a = Audit()
        >>> a.execute(dict(Service="warehouse", Op="site", ID="H", Units=8))
        {'Code': 'ok', 'Rows': None}
        >>> def receive(fault):
        ...     c = Command(service="supply", op="putaway", id="L", fault=fault)
        ...     try:
        ...         a.contact(c, "warehouse", "receive", id="P:L", site="H",
        ...                   sku="X", units=3, recovery="duplicate")
        ...     except Rejected as error:
        ...         return str(error)
        ...     return "ok"
        >>> receive("offline"), a.warehouse.space("H")
        ('deferred', 8)
        >>> receive("lost"), a.warehouse.space("H")
        ('deferred', 5)
        >>> receive("lost"), receive(""), a.warehouse.space("H")
        ('deferred', 'ok', 5)
        """
        require(c.fault != "offline", "deferred")
        terms.setdefault("id", c.id)
        # Lost replies mask peer rejections as well as successful commits.
        try:
            result = self.peer(Command(service=service, op=op, **terms), c.service)
        except Rejected as error:
            require(c.fault != "lost", "deferred")
            if str(error) == recovery:
                return
            raise
        require(c.fault != "lost", "deferred")
        return result

    def claim_status(self, i):
        if i in self.refunds:
            payment = self.refunds[i]
            if payment in self.reversed:
                return "reversed"
            if payment in self.posted:
                return "refunded"
            return "reserved"
        if i in self.approvals:
            return "approved"
        return "docked" if i in self.docked else "authorized"

    def merchant(self, c):
        op, i, ref, n = c.op, c.id, c.ref, c.units
        if op == "order":
            fresh(self.orders, i)
            require(
                1 <= n <= 10000 and 1 <= c.amount <= 10**10 and 0 <= c.tax <= c.amount
            )
            self.orders[i] = c.sku, n, c.amount, c.tax
        elif op == "entitlement":
            sku, total, amount, tax = existing(self.orders, i)
            return row(i, sku, total, total - self.allocated[i], amount, tax)
        elif op == "request":
            if i in self.claims:
                require(self.claims[i][:4] == (ref, c.site, n, c.actor), "conflict")
                return
            _, total, amount, tax = existing(self.orders, ref)
            require(n > 0)
            start = self.allocated[ref]
            end = start + n
            require(end <= total, "shortage")

            def share(component):
                return end * component // total - start * component // total

            gross = share(amount - tax) + share(tax)
            require(gross > 0, "dust")
            self.claims[i] = Claim(ref, c.site, n, c.actor, gross, share(tax))
            self.allocated[ref] = end
        elif op in ("collect", "confirm", "return"):
            claim = existing(self.claims, i)
            sku = self.orders[claim.order][0]
            status = self.claim_status(i)
            if op == "return":
                core = (
                    claim.order,
                    claim.site,
                    claim.units,
                    claim.gross,
                    claim.tax,
                    status,
                )
                if c.version == 1:
                    return row(i, *core)
                disposition, inspector, approver = self.approvals.get(
                    i, ("-", "-", "-")
                )
                return row(i, *core, disposition, claim.requester, inspector, approver)
            if op == "collect":
                if status == "authorized":
                    if i in self.by_claim:
                        require(self.by_claim[i] in self.arrived, "waiting")
                    self.contact(
                        c,
                        "warehouse",
                        "dock",
                        ref=claim.order,
                        site=claim.site,
                        sku=sku,
                        units=claim.units,
                    )
                    self.docked.add(i)
                return
            require(status == "docked", "conflict")
            require(c.actor != claim.requester, "forbidden")
            receipt = self.contact(c, "warehouse", "receipt")[i].split(":")
            require(receipt[4] != "pending", "waiting")
            require(
                receipt[:4] == [claim.order, claim.site, sku, str(claim.units)],
                "disputed",
            )
            require(c.actor != receipt[5], "forbidden")
            self.approvals[i] = receipt[4], receipt[5], c.actor
        elif op == "label":
            fresh(self.labels, i)
            existing(self.claims, ref)
            require(self.claim_status(ref) == "authorized", "conflict")
            fresh(self.by_claim, ref)
            self.labels[i] = ref, c.actor
            self.by_claim[ref] = i
        elif op in ("tender", "track", "shipment"):
            ref, actor = existing(self.labels, i)
            if op == "shipment":
                state = "moving" if i in self.moving else "planned"
                return row(i, ref, actor, "delivered" if i in self.arrived else state)
            if op == "tender":
                if i not in self.moving:
                    claim = self.claims[ref]
                    self.contact(
                        c,
                        "carrier",
                        "book",
                        ref=ref,
                        site=claim.site,
                        units=claim.units,
                    )
                    self.moving.add(i)
            elif i not in self.arrived:
                require(i in self.moving, "conflict")
                self.contact(c, "carrier", "track")
                self.arrived.add(i)
        else:
            return self.finance(c)

    @property
    def period(self):
        return len(self.books) + 1

    def transfer_status(self, i):
        if i in self.voided:
            return "void"
        if i in self.reversed:
            return "reversed"
        if i in self.posted:
            return "settled"
        return "ready" if i in self.authorized else "held"

    def balances(self):
        gross = tax = reserved = 0
        for key, payment in self.transfers.items():
            if key in self.reversed or key in self.voided:
                continue
            if key in self.posted:
                gross += payment.amount
                tax += payment.tax
            else:
                reserved += payment.amount
        cash = sum(self.deposits.values()) - gross
        return cash, reserved, cash - reserved, gross, tax

    def finance(self, c):
        op, i, ref, actor = c.op, c.id, c.ref, c.actor
        if op == "fund":
            fresh(self.deposits, i)
            require(c.amount > 0)
            self.deposits[i] = c.amount
        elif op == "balance":
            return row("cash", *self.balances(), self.period)
        elif op in ("payout", "refund"):
            fresh(self.transfers, i)
            if op == "payout":
                require(c.amount > 0)
                payment = Transfer(op, "-", c.amount, 0, actor)
            else:
                claim = existing(self.claims, ref)
                require(self.claim_status(ref) == "approved", "conflict")
                require(
                    actor not in (claim.requester, self.approvals[ref][2]), "forbidden"
                )
                payment = Transfer(op, ref, claim.gross, claim.tax, actor)
            require(payment.amount <= self.balances()[2], "funds")
            self.transfers[i] = payment
            if op == "refund":
                self.refunds[ref] = i
        elif op in ("void", "authorize", "send", "reconcile", "reverse", "payment"):
            payment = existing(self.transfers, i)
            state = self.transfer_status(i)
            if op == "payment":
                core = *payment[:4], state
                if c.version == 1:
                    return row(i, *core)
                return row(
                    i,
                    *core,
                    payment.originator,
                    self.authorized.get(i, "-"),
                    self.posted.get(i, 0),
                    self.reversed.get(i, 0),
                )
            if op in ("void", "authorize"):
                require(state == "held", "conflict")
                if op == "void":
                    require(actor == payment.originator, "forbidden")
                    self.voided.add(i)
                    if payment.kind == "refund":
                        del self.refunds[payment.ref]
                else:
                    require(actor != payment.originator, "forbidden")
                    self.authorized[i] = actor
            elif op == "reverse":
                require(state == "settled", "conflict")
                require(
                    actor not in (payment.originator, self.authorized[i]), "forbidden"
                )
                require(self.posted[i] in self.books, "open")
                self.reversed[i] = self.period
            elif state not in ("settled", "reversed"):
                require(state == "ready", "conflict")
                self.contact(c, "bank", op, kind=payment.kind, amount=payment.amount)
                self.posted[i] = self.period
        else:
            return self.statements(c)

    def statements(self, c):
        op, i, ref, actor = c.op, c.id, c.ref, c.actor
        if op == "statement":
            fresh(self.lines, i)
            payment = existing(self.transfers, ref)
            status = self.transfer_status(ref)
            require(status in ("ready", "settled"), "conflict")
            require(c.amount > 0)
            fresh(self.observed, ref)
            self.lines[i] = ref, c.amount, actor
            self.observed.add(ref)
            if status == "settled" and c.amount == payment.amount:
                self.resolutions[i] = "matched", "-", 0, 0
        elif op in ("line", "match", "correct"):
            ref, imported, uploader = existing(self.lines, i)
            if op == "line":
                status, resolver, correction, period = self.resolutions.get(
                    i, ("open", "-", 0, 0)
                )
                return row(
                    i, ref, imported, status, uploader, resolver, correction, period
                )
            require(i not in self.resolutions, "conflict")
            require(actor != uploader, "forbidden")
            require(self.transfer_status(ref) == "settled", "waiting")
            original = self.transfers[ref].amount
            if op == "match":
                require(imported == original, "disputed")
                self.resolutions[i] = "matched", actor, 0, 0
            else:
                require(c.amount == original and c.amount != imported)
                self.resolutions[i] = "corrected", actor, c.amount, self.period
        elif op == "close":
            require(c.day == self.period, "stale")
            require(len(self.resolutions) == len(self.lines), "disputed")
            require(
                all(i in self.observed or i in self.reversed for i in self.posted),
                "unmatched",
            )
            cash, reserved, _, gross, tax = self.balances()
            delta = sum(entry[2] for entry in self.adjustments.values())
            self.books[c.day] = gross, tax, cash, reserved, delta
        elif op == "book":
            book = existing(self.books, c.day)
            return row(c.day, *(book[:4] if c.version == 1 else book))
        elif op == "amend":
            fresh(self.adjustments, i)
            existing(self.books, c.day)
            payment = existing(self.transfers, ref)
            require(self.posted.get(ref) == c.day, "conflict")
            require(
                actor not in (payment.originator, self.authorized[ref]), "forbidden"
            )
            delta = sum(
                entry[2] for entry in self.adjustments.values() if entry[0] == ref
            )
            require(c.amount != 0 and abs(delta + c.amount) <= payment.amount)
            self.adjustments[i] = ref, c.day, c.amount, actor, self.period
        elif op == "amendment":
            return row(i, *existing(self.adjustments, i))
        else:
            raise Rejected("unknown")
