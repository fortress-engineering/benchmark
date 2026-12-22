"""Independent in-memory evaluator for customs and transit.

Each branch checks its entire precondition list before updating the ledgers.
Peer requests cross the same row boundary as public queries. Acknowledgement
loss can therefore discard a response but cannot roll back a peer's effects.
"""

from collections import defaultdict
from dataclasses import dataclass, field


class Rejection(Exception):
    """A business decision. Invariant failures must escape the evaluator."""


def require(condition, code="conflict"):
    if not condition:
        raise Rejection(code)


def positive(number):
    require(1 <= number <= 1_000_000, "invalid")


def fresh(table, name):
    require(name not in table, "duplicate")


def lookup(table, name, *states):
    require(name in table, "missing")
    entry = table[name]
    if states:
        require(entry.status in states)
    return entry


def row(*fields):
    return ":".join("-" if value == "" else str(value) for value in fields)


@dataclass
class Importer:
    unit: str
    company: str
    broker: str
    status: str = "licensed"


@dataclass
class Bond:
    importer: str
    limit: int
    expiry: int
    exposure: int = 0


@dataclass
class Declaration:
    importer: str
    site: str
    origin: str
    status: str = "draft"
    bond: str = ""
    duty: int = 0
    vat: int = 0
    paid: int = 0
    penalty: int = 0
    inspector: str = ""
    items: list[str] = field(default_factory=list)

    @property
    def balance(self):
        return self.duty + self.vat + self.penalty - self.paid


@dataclass
class Item:
    declaration: str
    sku: str
    units: int
    value: int
    status: str = "listed"
    schedule: str = ""
    duty: int = 0
    vat: int = 0
    released: int = 0
    reserved: int = 0


@dataclass
class Delivery:
    item: str
    units: int
    status: str = "staged"


@dataclass
class Batch:
    delivery: str
    item: str
    sku: str
    site: str
    units: int
    status: str = "provisional"
    declaration: str = ""
    importer: str = ""
    origin: str = ""
    held: int = 0
    sent: int = 0


@dataclass
class Right:
    destination: str
    sku: str
    expiry: int
    quota: int
    status: str = "active"
    held: int = 0
    sent: int = 0


@dataclass
class Carrier:
    dispatcher: str
    capacity: int
    status: str = "ready"


@dataclass
class Shipment:
    batch: str
    license: str
    units: int
    sender: str
    carrier: str = ""
    day: int = 0
    status: str = "planned"
    receiver: str = ""
    arrived: int = 0
    received: int = 0
    price: int = 0
    settlement: int = 0

    @property
    def missing(self):
        return self.units - self.received if self.arrived else 0


class Review:
    def __init__(self, peer):
        self.peer = peer
        self.today = {"customs": 1, "transit": 1}
        self.importers = {}
        self.bonds = {}
        self.tariffs = {}
        self.schedule_ids = set()
        self.bans = set()
        self.declarations = {}
        self.items = {}
        self.payments = {}
        self.wires = set()
        self.deliveries = {}
        self.batches = {}
        self.registered = set()
        self.rights = {}
        self.carriers = {}
        self.shipments = {}

    def execute(self, command: dict):
        service = command["Service"]
        try:
            require(service in self.today, "unknown")
            if command.get("Op") == "advance":
                day = command.get("Day", 0)
                require(day > self.today[service], "stale")
                require(day <= 365_000, "invalid")
                self.today[service] = day
                rows = None
            elif service == "customs":
                rows = self._customs(command)
            else:
                rows = self._transit(command)
            return {"Code": "ok", "Rows": rows}
        except Rejection as error:
            return {"Code": str(error), "Rows": None}

    def _call(self, caller, service, op, name, *, replay=None, **terms):
        fault = caller.get("Fault")
        require(fault != "offline", "deferred")
        outgoing = {"Service": service, "Op": op, "ID": name, **terms}
        if service == "customs":
            result = self.execute(outgoing)
        else:
            result = self.peer(outgoing, caller["Service"])
        code = result["Code"]
        require(fault != "lost" and code not in ("offline", "lost"), "deferred")
        require(code == "ok" or code == replay, code)
        if result["Rows"] is not None:
            return result["Rows"][name].split(":")

    def _quote(self, sku, country, value):
        require(country not in self.bans, "embargo")
        positive(value)
        effective = [
            start
            for product, origin, start in self.tariffs
            if product == sku and origin == country and start <= self.today["customs"]
        ]
        require(effective, "missing")
        name, duty_rate, vat_rate = self.tariffs[sku, country, max(effective)]
        duty = (value * duty_rate + 5000) // 10000
        vat = ((value + duty) * vat_rate + 5000) // 10000
        return name, duty, vat

    def _customs(self, c):
        op, name, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, kind, sku = c.get("Actor", ""), c.get("Kind", ""), c.get("SKU", "")
        amount, day, units = c.get("Amount", 0), c.get("Day", 0), c.get("Units", 0)
        today = self.today["customs"]
        if op == "importer":
            fresh(self.importers, name)
            company, _, _, status = self._call(c, "charter", "unit", ref)
            require(status == "active")
            self.importers[name] = Importer(ref, company, actor)
        elif op in ("suspend", "license"):
            previous, new = (
                ("licensed", "suspended")
                if op == "suspend"
                else ("suspended", "licensed")
            )
            lookup(self.importers, name, previous).status = new
        elif op == "identity":
            account = lookup(self.importers, name)
            return {
                name: row(account.unit, account.company, account.broker, account.status)
            }
        elif op == "tariff":
            fresh(self.schedule_ids, name)
            tax = c.get("Tax", 0)
            require(0 <= amount <= 10000 and 0 <= tax <= 10000, "invalid")
            require(today <= day <= 365_000, "invalid")
            fresh(self.tariffs, (sku, kind, day))
            self.tariffs[sku, kind, day] = name, amount, tax
            self.schedule_ids.add(name)
        elif op in ("lift", "ban"):
            if op == "lift":
                require(name in self.bans)
                self.bans.remove(name)
            else:
                require(name not in self.bans)
                self.bans.add(name)
        elif op == "quote":
            schedule, duty, vat = self._quote(sku, kind, amount)
            return {name: row(schedule, duty, vat, duty + vat)}
        elif op == "bond":
            fresh(self.bonds, name)
            lookup(self.importers, ref, "licensed")
            positive(amount)
            require(today <= day <= 365_000, "invalid")
            self.bonds[name] = Bond(ref, amount, day)
        elif op == "coverage":
            bond = lookup(self.bonds, name)
            return {name: row(bond.importer, bond.limit, bond.expiry, bond.exposure)}
        elif op == "manifest":
            fresh(self.declarations, name)
            account = lookup(self.importers, ref, "licensed")
            require(actor == account.broker, "denied")
            self.declarations[name] = Declaration(ref, c.get("Site", ""), kind)
        elif op == "goods":
            fresh(self.items, name)
            declaration = lookup(self.declarations, ref, "draft")
            require(1 <= units <= 10000, "invalid")
            positive(amount)
            self.items[name] = Item(ref, sku, units, amount)
            declaration.items.append(name)
        elif op == "remove":
            item = lookup(self.items, name, "listed")
            lookup(self.declarations, item.declaration, "draft")
            item.status = "removed"
        elif op == "item":
            item = lookup(self.items, name)
            fields = (
                item.declaration,
                item.sku,
                item.units,
                item.value,
                item.status,
                item.schedule,
                item.duty,
                item.vat,
            )
            if c.get("Version") != 1:
                fields += (item.released, item.reserved)
            return {name: row(*fields)}
        elif op == "declaration":
            entry = lookup(self.declarations, name)
            return {
                name: row(
                    entry.importer,
                    entry.site,
                    entry.origin,
                    entry.status,
                    entry.bond,
                    entry.duty,
                    entry.vat,
                    entry.paid,
                    entry.penalty,
                )
            }
        elif op == "payment":
            return {name: row(*lookup(self.payments, name))}
        elif op == "summary":
            lookup(self.importers, name)
            sites = defaultdict(lambda: [0] * 6)
            for entry in self.declarations.values():
                if entry.importer != name or entry.status == "withdrawn":
                    continue
                released = sum(self.items[i].released for i in entry.items)
                for index, value in enumerate(
                    (
                        entry.duty,
                        entry.vat,
                        entry.penalty,
                        entry.paid,
                        entry.balance,
                        released,
                    )
                ):
                    sites[entry.site][index] += value
            return {site: row(*totals) for site, totals in sites.items()}
        elif op == "file":
            self._file(name, c.get("Key", ""))
        elif op in (
            "withdraw",
            "inspect",
            "appeal",
            "decide",
            "concede",
            "remit",
            "authorize",
        ):
            self._clearance(c, name, actor, amount)
        elif op in ("permit", "retract", "consign", "unload", "finish", "delivery"):
            return self._release(c, name, ref, units)
        else:
            raise Rejection("unknown")

    def _file(self, name, key):
        entry = lookup(self.declarations, name, "draft")
        lookup(self.importers, entry.importer, "licensed")
        bond = lookup(self.bonds, key)
        require(bond.importer == entry.importer, "mismatch")
        require(bond.expiry >= self.today["customs"], "expired")
        listed = [
            self.items[i]
            for i in sorted(entry.items)
            if self.items[i].status == "listed"
        ]
        require(listed, "empty")
        assessments = [
            self._quote(item.sku, entry.origin, item.value) for item in listed
        ]
        duty = sum(q[1] for q in assessments)
        vat = sum(q[2] for q in assessments)
        require(duty + vat <= bond.limit - bond.exposure, "limit")
        for item, quote in zip(listed, assessments, strict=True):
            item.schedule, item.duty, item.vat = quote
            item.status = "bonded"
        entry.bond, entry.duty, entry.vat = key, duty, vat
        entry.status = "filed"
        bond.exposure += duty + vat
        self._check_bond(key)

    def _check_bond(self, key):
        bond = self.bonds[key]
        total = sum(
            self.items[i].duty + self.items[i].vat
            for entry in self.declarations.values()
            if entry.bond == key
            for i in entry.items
            if self.items[i].status == "bonded"
        )
        assert 0 <= bond.exposure == total <= bond.limit

    def _clearance(self, c, name, actor, amount):
        op, key = c["Op"], c.get("Key", "")
        if op == "remit":
            fresh(self.payments, name)
            ref = c.get("Ref", "")
            entry = lookup(self.declarations, ref, "examined")
            positive(amount)
            require(amount <= entry.balance, "invalid")
            fresh(self.wires, key)
            _, principal, _, _, maker, _, _, status = self._call(
                c, "treasury", "wire", key
            )
            require(status == "final", "waiting")
            require(int(principal) == amount and maker == actor, "mismatch")
            self.wires.add(key)
            self.payments[name] = ref, key, amount, actor
            entry.paid += amount
            assert entry.paid == sum(
                payment[2] for payment in self.payments.values() if payment[0] == ref
            )
            return
        entry = lookup(self.declarations, name)
        importer = self.importers[entry.importer]
        if op == "withdraw":
            require(entry.status in ("draft", "filed"))
            for i in entry.items:
                if self.items[i].status != "removed":
                    self.items[i].status = "cancelled"
            entry.status = "withdrawn"
            if entry.bond:
                self.bonds[entry.bond].exposure -= entry.duty + entry.vat
                self._check_bond(entry.bond)
        elif op == "inspect":
            require(entry.status == "filed")
            require(actor != importer.broker, "separation")
            kind = c.get("Kind")
            require(kind in ("clear", "hold"), "invalid")
            if kind == "clear":
                require(amount == 0, "invalid")
            else:
                positive(amount)
            entry.inspector, entry.penalty = actor, amount
            entry.status = "held" if amount else "examined"
        elif op == "appeal":
            require(entry.status == "held")
            require(actor == importer.broker, "denied")
            entry.status = "appealed"
        elif op == "decide":
            require(entry.status == "appealed")
            require(actor not in (entry.inspector, importer.broker), "separation")
            require(0 <= amount <= entry.penalty, "invalid")
            entry.penalty = amount
            entry.status = "examined"
        elif op == "concede":
            require(entry.status == "held")
            entry.status = "examined"
        elif op == "authorize":
            require(entry.status == "examined")
            require(entry.balance == 0, "balance")
            require(actor not in (entry.inspector, importer.broker), "separation")
            bonded = [
                self.items[i] for i in entry.items if self.items[i].status == "bonded"
            ]
            self._call(
                c,
                "charter",
                "sign",
                name,
                Ref=key,
                Site=importer.unit,
                Actor=actor,
                Key="customs",
                Kind="inspect",
                Amount=len(bonded),
            )
            self.bonds[entry.bond].exposure -= entry.duty + entry.vat
            entry.status = "cleared"
            for item in bonded:
                item.status = "free"
            self._check_bond(entry.bond)

    def _release(self, c, name, ref, units):
        op = c["Op"]
        if op == "finish":
            entry = lookup(self.declarations, name, "cleared")
            require(
                all(
                    self.items[i].status in ("stocked", "removed") for i in entry.items
                ),
                "incomplete",
            )
            entry.status = "closed"
            return
        if op == "permit":
            fresh(self.deliveries, name)
            item = lookup(self.items, ref, "free")
            positive(units)
            require(units <= item.units - item.released - item.reserved, "shortage")
            delivery = self.deliveries[name] = Delivery(ref, units)
            item.reserved += units
        else:
            delivery = lookup(self.deliveries, name)
            item = self.items[delivery.item]
            if op == "delivery":
                return {name: row(delivery.item, delivery.units, delivery.status)}
            if op == "unload":
                require(delivery.status == "pending")
                site = self.declarations[item.declaration].site
                self._call(
                    c,
                    "warehouse",
                    "receive",
                    "B~" + name,
                    Site=site,
                    SKU=item.sku,
                    Units=delivery.units,
                    replay="duplicate",
                )
                item.released += delivery.units
                item.reserved -= delivery.units
                delivery.status = "delivered"
                if item.released == item.units:
                    item.status = "stocked"
            else:
                require(delivery.status == "staged")
                if op == "retract":
                    item.reserved -= delivery.units
                    delivery.status = "cancelled"
                else:
                    delivery.status = "pending"
        totals = defaultdict(int)
        for movement in self.deliveries.values():
            if movement.item == delivery.item:
                totals[movement.status] += movement.units
        assert item.reserved == totals["staged"] + totals["pending"]
        assert item.released == totals["delivered"]
        assert item.reserved + item.released <= item.units

    def _transit(self, c):
        op, name, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, sku, site = c.get("Actor", ""), c.get("SKU", ""), c.get("Site", "")
        amount, day, units = c.get("Amount", 0), c.get("Day", 0), c.get("Units", 0)
        if op == "register":
            fresh(self.batches, name)
            fresh(self.registered, ref)
            positive(units)
            item, quantity, status = self._call(c, "customs", "delivery", ref)
            require(status == "delivered", "waiting")
            require(int(quantity) == units, "mismatch")
            self.batches[name] = Batch(ref, item, sku, site, units)
            self.registered.add(ref)
        elif op == "validate":
            batch = lookup(self.batches, name, "provisional")
            decl, product, _, _, _, _, _, _, released, _ = self._call(
                c, "customs", "item", batch.item
            )
            require(batch.sku == product and int(released) >= batch.units, "mismatch")
            batch.declaration = decl
            batch.status = "checked"
        elif op == "admit":
            batch = lookup(self.batches, name, "checked")
            importer, destination, origin, *_ = self._call(
                c, "customs", "declaration", batch.declaration
            )
            require(batch.site == destination, "mismatch")
            batch.importer, batch.origin = importer, origin
            batch.status = "available"
        elif op == "void":
            batch = lookup(self.batches, name, "provisional", "checked")
            batch.status = "void"
            self.registered.remove(batch.delivery)
        elif op == "batch":
            batch = lookup(self.batches, name)
            return {
                name: row(
                    batch.delivery,
                    batch.item,
                    batch.sku,
                    batch.site,
                    batch.units,
                    batch.status,
                    batch.declaration,
                    batch.importer,
                    batch.origin,
                    batch.held,
                    batch.sent,
                )
            }
        elif op == "license":
            fresh(self.rights, name)
            require(self.today["transit"] <= day <= 365_000, "invalid")
            positive(units)
            self.rights[name] = Right(c.get("Kind", ""), sku, day, units)
        elif op == "revoke":
            lookup(self.rights, name, "active").status = "revoked"
        elif op == "authority":
            right = lookup(self.rights, name)
            return {
                name: row(
                    right.destination,
                    right.sku,
                    right.expiry,
                    right.quota,
                    right.status,
                    right.held,
                    right.sent,
                )
            }
        elif op == "carrier":
            fresh(self.carriers, name)
            positive(amount)
            self.carriers[name] = Carrier(actor, amount)
        elif op in ("ground", "restore"):
            previous, new = (
                ("ready", "grounded") if op == "ground" else ("grounded", "ready")
            )
            lookup(self.carriers, name, previous).status = new
        elif op == "arrivals":
            lookup(self.carriers, name)
            return {
                ident: row(s.arrived, s.arrived - s.day, s.received, s.missing)
                for ident, s in self.shipments.items()
                if s.carrier == name and s.arrived
            }
        elif op == "shipment":
            s = lookup(self.shipments, name)
            fields = (s.batch, s.license, s.units, s.sender, s.carrier, s.day, s.status)
            if c.get("Version") != 1:
                fields += (s.arrived, s.received)
            return {name: row(*fields)}
        elif op == "loss":
            s = lookup(self.shipments, name)
            return {
                name: row(
                    s.receiver, s.missing, s.price, s.missing * s.price, s.settlement
                )
            }
        elif op == "book":
            self._book(name, ref, c.get("Key", ""), units, actor)
        elif op in ("assign", "unassign", "approve"):
            self._schedule(c, name, ref, day, actor)
        elif op in ("reserve", "cancel", "recall", "release", "depart", "dispatch"):
            self._move(c, name)
        elif op in ("receive", "survey", "recover", "settle"):
            self._arrival(op, name, actor, units, amount)
        else:
            raise Rejection("unknown")

    def _book(self, name, ref, key, units, actor):
        fresh(self.shipments, name)
        batch = lookup(self.batches, ref, "available")
        right = lookup(self.rights, key, "active")
        require(batch.sku == right.sku, "mismatch")
        require(batch.origin != right.destination, "domestic")
        require(self.today["transit"] <= right.expiry, "expired")
        positive(units)
        require(units <= batch.units - batch.held - batch.sent, "shortage")
        require(units <= right.quota - right.held - right.sent, "quota")
        self.shipments[name] = Shipment(ref, key, units, actor)
        batch.held += units
        right.held += units
        self._check_holds(self.shipments[name])

    def _check_holds(self, shipment):
        # Reconstruct usage independently along each allocation dimension.
        batch = self.batches[shipment.batch]
        right = self.rights[shipment.license]
        for field_name, account, limit in (
            ("batch", batch, batch.units),
            ("license", right, right.quota),
        ):
            reserved = sent = 0
            for other in self.shipments.values():
                if getattr(other, field_name) != getattr(shipment, field_name):
                    continue
                if other.status in (
                    "enroute",
                    "short",
                    "surveyed",
                    "settled",
                    "delivered",
                ):
                    sent += other.units
                elif other.status != "cancelled":
                    reserved += other.units
            assert (account.held, account.sent) == (reserved, sent)
            assert reserved + sent <= limit

    def _schedule(self, c, name, ref, day, actor):
        today = self.today["transit"]
        if c["Op"] == "assign":
            s = lookup(self.shipments, name, "planned")
            carrier = lookup(self.carriers, ref, "ready")
            require(carrier.dispatcher != s.sender, "separation")
            require(carrier.capacity >= s.units, "capacity")
            blocking = (
                "assigned",
                "securing",
                "loaded",
                "cancelling",
                "dispatching",
                "enroute",
            )
            require(
                not any(
                    other.carrier == ref
                    and other.day == day
                    and other.status in blocking
                    for other in self.shipments.values()
                ),
                "busy",
            )
            require(today <= day <= self.rights[s.license].expiry, "invalid")
            s.carrier, s.day, s.status = ref, day, "assigned"
        elif c["Op"] == "unassign":
            s = lookup(self.shipments, name, "assigned")
            s.carrier, s.day, s.status = "", 0, "planned"
        else:
            s = lookup(self.shipments, name, "assigned")
            require(today == s.day, "stale")
            lookup(self.rights, s.license, "active")
            require(
                actor not in (s.sender, self.carriers[s.carrier].dispatcher),
                "separation",
            )
            self._call(
                c,
                "charter",
                "sign",
                name,
                Ref=ref,
                Site=c.get("Site", ""),
                Actor=actor,
                Key="transit",
                Kind="ship",
                Amount=s.units,
            )
            s.status = "securing"

    def _move(self, c, name):
        op = c["Op"]
        s = lookup(self.shipments, name)
        batch = self.batches[s.batch]
        if op == "reserve":
            require(s.status == "securing")
            self._call(
                c,
                "warehouse",
                "reserve",
                "T~" + name,
                Site=batch.site,
                SKU=batch.sku,
                Units=s.units,
                replay="duplicate",
            )
            s.status = "loaded"
        elif op == "recall":
            require(s.status == "loaded")
            s.status = "cancelling"
        elif op == "depart":
            require(s.status == "loaded")
            s.status = "dispatching"
        else:
            if op == "cancel":
                require(s.status in ("planned", "assigned"))
            else:
                require(
                    s.status == ("cancelling" if op == "release" else "dispatching")
                )
                self._call(
                    c,
                    "warehouse",
                    "cancel" if op == "release" else "dispatch",
                    "T~" + name,
                    replay="conflict",
                )
            right = self.rights[s.license]
            right.held -= s.units
            batch.held -= s.units
            if op == "dispatch":
                s.status = "enroute"
                right.sent += s.units
                batch.sent += s.units
            else:
                s.status = "cancelled"
            self._check_holds(s)

    def _arrival(self, op, name, actor, units, amount):
        s = lookup(self.shipments, name)
        if op == "receive":
            require(s.status == "enroute")
            require(
                actor not in (s.sender, self.carriers[s.carrier].dispatcher),
                "separation",
            )
            require(0 <= units <= s.units, "invalid")
            s.receiver, s.received, s.arrived = actor, units, self.today["transit"]
            s.status = "short" if s.missing else "delivered"
        elif op == "survey":
            require(s.status == "short")
            require(
                actor not in (s.receiver, self.carriers[s.carrier].dispatcher),
                "separation",
            )
            positive(amount)
            s.price = amount
            s.status = "surveyed"
        elif op == "recover":
            require(s.status == "surveyed")
            positive(units)
            require(units <= s.missing, "invalid")
            s.received += units
            if not s.missing:
                s.status = "delivered"
        else:
            require(s.status == "surveyed")
            require(0 <= amount <= s.price * s.missing, "invalid")
            s.settlement = amount
            s.status = "settled"
