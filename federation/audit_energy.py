"""Offline specification model for the federation's two energy authorities.

Only peer projections and the charter signing request cross the model boundary.
A branch checks every rejection condition before publishing local changes.
"""

from dataclasses import dataclass, field
from itertools import groupby

LIMIT = 1_000_000


class _Rejected(Exception):
    pass


def _check(condition, code="conflict"):
    if not condition:
        raise _Rejected(code)


def _find(records, key, *states):
    _check(key in records, "missing")
    record = records[key]
    _check(not states or record.status in states)
    return record


def _new(records, key):
    _check(key not in records, "duplicate")


def _row(*parts):
    return ":".join(str(part) for part in parts)


@dataclass
class _Meter:
    facility: str
    unit: str
    operator: str
    limit: int
    status: str = "online"
    generation: int = 1
    through: int = 0
    active: str | None = None
    current: dict[int, str] = field(default_factory=dict)


@dataclass
class _Reading:
    meter: str
    slot: int
    energy: int | tuple[int, int]
    status: str
    previous: str = "-"

    @property
    def flows(self):
        return (self.energy, 0) if isinstance(self.energy, int) else self.energy


@dataclass
class _Window:
    meter: str
    slots: range
    status: str = "open"
    imports: int = 0
    exports: int = 0
    peak: int = 0
    estimates: int = 0
    series: dict[str, str] = field(default_factory=dict)


@dataclass
class _Round:
    unit: str
    start: int
    buyer: str
    volume: int
    ceiling: int
    status: str = "bidding"
    auctioneer: str = "-"
    price: int = 0
    balance: str = ""


@dataclass
class _Bid:
    auction: str
    supplier: str
    volume: int
    price: int
    status: str = "standing"
    won: int = 0


@dataclass
class _Line:
    auction: str
    period: str
    facility: str
    last: int
    imports: int
    exports: int
    estimates: int
    status: str = "attached"


@dataclass
class _Invoice:
    bid: str
    amount: int
    status: str = "pending"
    payments: dict[str, int] = field(default_factory=dict)

    @property
    def paid(self):
        return sum(self.payments.values())


class Review:
    """One history, with peer(command, origin) supplying external replies."""

    def __init__(self, peer):
        self.peer = peer
        self.meters: dict[str, _Meter] = {}
        self.readings: dict[str, _Reading] = {}
        self.windows: dict[str, _Window] = {}
        self.rounds: dict[str, _Round] = {}
        self.bids: dict[str, _Bid] = {}
        self.lines: dict[str, _Line] = {}
        self.invoices: dict[str, _Invoice] = {}
        self.wires: set[str] = set()

    def execute(self, command: dict) -> dict:
        try:
            service = command.get("Service")
            if service == "metering":
                rows = self._metering(command)
            elif service == "grid":
                rows = self._grid(command)
            else:
                raise _Rejected("unknown")
            return {"Code": "ok", "Rows": rows}
        except _Rejected as rejection:
            return {"Code": str(rejection), "Rows": None}

    def _call(self, source, service, operation, key, **terms):
        fault = source.get("Fault")
        _check(fault != "offline", "deferred")
        request = {"Service": service, "Op": operation, "ID": key, **terms}
        if service == "metering":
            reply = self.execute(request)
        else:
            reply = self.peer(request, source["Service"])
        # Even a lost signature has already reached the other authority.
        code = reply["Code"]
        _check(fault != "lost" and code not in ("offline", "lost"), "deferred")
        _check(code == "ok", code)
        if reply["Rows"] is not None:
            return reply["Rows"][key].split(":")

    def _metering(self, c):
        op, key = c.get("Op"), c.get("ID", "")
        actor, ref = c.get("Actor", ""), c.get("Ref", "")
        slot, amount = c.get("Day", 0), c.get("Amount", 0)
        if op == "install":
            _new(self.meters, key)
            _check(all(m.facility != ref for m in self.meters.values()), "duplicate")
            _check(1 <= amount <= LIMIT, "invalid")
            facility = self._call(c, "outage", "facility", ref)
            _check(facility[5] == "operating")
            self.meters[key] = _Meter(ref, facility[1], actor, amount)
        elif op in ("instrument", "isolate", "reconnect", "upgrade"):
            meter = _find(self.meters, key)
            if op == "instrument":
                return {
                    key: _row(
                        meter.facility,
                        meter.unit,
                        meter.operator,
                        meter.status,
                        meter.limit,
                        meter.generation,
                        meter.through,
                    )
                }
            if op == "upgrade":
                _check(meter.status == "isolated" and meter.generation == 1)
                _check(actor == meter.operator, "denied")
                for reading in self.readings.values():
                    if reading.meter == key:
                        reading.energy = reading.flows
                meter.generation = 2
            elif op == "isolate":
                _check(meter.status == "online")
                meter.status = "isolated"
            else:
                _check(meter.status == "isolated")
                meter.status = "online"
        elif op in ("packet", "estimate", "adjust"):
            self._record(c, op, key, actor, ref, slot, amount)
        elif op in ("reading", "trace", "validate"):
            reading = _find(self.readings, key)
            if op == "reading":
                incoming, outgoing = reading.flows
                row = _row(
                    reading.meter, reading.slot, incoming - outgoing, reading.status
                )
                if c.get("Version") != 1:
                    row = _row(row, incoming, outgoing)
                return {key: row}
            if op == "trace":
                return {
                    name: _row(r.previous, r.status)
                    for name, r in self.readings.items()
                    if r.meter == reading.meter and r.slot == reading.slot
                }
            _check(reading.status == "suspect")
            _check(actor != self.meters[reading.meter].operator, "separation")
            reading.status = "valid"
        elif op == "window":
            _new(self.windows, key)
            meter = _find(self.meters, ref)
            length = c.get("Units", 0)
            last = slot + length - 1
            _check(1 <= length <= 96 and 1 <= slot <= last <= LIMIT, "invalid")
            _check((slot - 1) // 96 == (last - 1) // 96, "invalid")
            _check(slot == meter.through + 1, "gap")
            _check(meter.active is None, "pending")
            self.windows[key] = _Window(ref, range(slot, last + 1))
            meter.active = key
        elif op in (
            "gaps",
            "cancel",
            "propose",
            "seal",
            "period",
            "consumption",
            "series",
        ):
            return self._period(op, key, actor, c.get("Version"))
        else:
            raise _Rejected("unknown")

    def _record(self, c, op, key, actor, ref, slot, incoming):
        _new(self.readings, key)
        outgoing = c.get("Tax", 0)
        previous = "-"
        if op == "packet":
            meter_id = ref
            meter = _find(self.meters, ref, "online")
            _check(1 <= slot <= LIMIT, "invalid")
            _check(slot > meter.through, "sealed")
            _new(meter.current, slot)
            version = c.get("Version", 0)
            _check(version in (0, 1, 2), "invalid")
            _check(version <= meter.generation, "upgrade")
            _check(version == 2 or outgoing == 0, "invalid")
        elif op == "adjust":
            old = _find(self.readings, ref, "suspect", "estimated", "valid")
            previous, meter_id, slot = ref, old.meter, old.slot
            meter = self.meters[meter_id]
            _check(actor == meter.operator, "denied")
            _check(slot > meter.through, "sealed")
            if meter.active is not None:
                _check(slot not in self.windows[meter.active].slots, "frozen")
            _check(meter.generation == 2 or outgoing == 0, "invalid")
        else:
            period = _find(self.windows, ref, "open")
            meter_id = period.meter
            meter = self.meters[meter_id]
            _check(slot in period.slots, "outside")
            _new(meter.current, slot)
            _check(actor == meter.operator, "denied")
            outgoing = 0
        _check(0 <= incoming <= meter.limit and 0 <= outgoing <= meter.limit, "invalid")
        if op == "estimate":
            count = sum(
                self.readings[meter.current[s]].status == "estimated"
                for s in period.slots
                if s in meter.current
            )
            _check(4 * (count + 1) <= len(period.slots), "quota")
            status = "estimated"
        else:
            status = (
                "suspect" if 5 * abs(incoming - outgoing) > 4 * meter.limit else "valid"
            )
        energy = incoming if meter.generation == 1 else (incoming, outgoing)
        if op == "adjust":
            old.status = "replaced"
        self.readings[key] = _Reading(meter_id, slot, energy, status, previous)
        meter.current[slot] = key

    def _period(self, op, key, actor, version):
        period = _find(self.windows, key)
        meter = self.meters[period.meter]
        first, last = period.slots[0], period.slots[-1]
        if op == "period":
            return {
                key: _row(
                    period.meter,
                    first,
                    last,
                    period.status,
                    period.estimates,
                    period.peak,
                )
            }
        if op in ("consumption", "series"):
            _check(period.status == "closed")
            if op == "series":
                return period.series.copy()
            prefix = _row(meter.unit, meter.facility, first, last)
            if version == 1:
                return {key: _row(prefix, period.imports - period.exports)}
            return {
                key: _row(
                    prefix,
                    period.imports,
                    period.exports,
                    period.peak,
                    period.estimates,
                )
            }
        if op == "cancel":
            _check(period.status in ("open", "proposed"))
            period.status = "cancelled"
            meter.active = None
        elif op == "seal":
            _check(period.status == "proposed")
            _check(actor != meter.operator, "separation")
            period.status = "closed"
            meter.through = last
            meter.active = None
        else:
            _check(period.status == "open")
            if op == "propose":
                _check(actor == meter.operator, "denied")
            gaps = {}
            active = []
            for slot in period.slots:
                if slot not in meter.current:
                    gaps[str(slot)] = "missing"
                else:
                    reading = self.readings[meter.current[slot]]
                    if reading.status == "suspect":
                        gaps[str(slot)] = "suspect"
                    active.append(reading)
            if op == "gaps":
                return gaps
            _check(not gaps, "incomplete")
            estimates = sum(r.status == "estimated" for r in active)
            _check(4 * estimates <= len(period.slots), "quota")
            period.estimates = estimates
            for reading in active:
                incoming, outgoing = reading.flows
                period.imports += incoming
                period.exports += outgoing
                period.peak = max(period.peak, incoming - outgoing)
                period.series[str(reading.slot)] = _row(
                    incoming, outgoing, reading.status
                )
            period.status = "proposed"

    def _grid(self, c):
        op, key = c.get("Op"), c.get("ID", "")
        actor, ref = c.get("Actor", ""), c.get("Ref", "")
        amount, units = c.get("Amount", 0), c.get("Units", 0)
        if op == "invite":
            _new(self.rounds, key)
            site, start = c.get("Site", ""), c.get("Day", 0)
            _check(
                1 <= start <= LIMIT and 1 <= units <= LIMIT and 1 <= amount <= LIMIT,
                "invalid",
            )
            unit = self._call(c, "charter", "unit", site)
            _check(unit[3] == "active")
            self.rounds[key] = _Round(site, start, actor, units, amount)
        elif op == "bid":
            _new(self.bids, key)
            auction = _find(self.rounds, ref, "bidding")
            _check(actor != auction.buyer, "separation")
            _check(
                all(
                    b.supplier != actor for b in self._offers(ref, "standing").values()
                ),
                "duplicate",
            )
            _check(1 <= units <= LIMIT and 1 <= amount <= LIMIT, "invalid")
            _check(amount <= auction.ceiling, "ceiling")
            self.bids[key] = _Bid(ref, actor, units, amount)
        elif op == "withdraw":
            bid = _find(self.bids, key, "standing")
            _check(actor == bid.supplier, "denied")
            bid.status = "withdrawn"
        elif op == "award":
            bid = _find(self.bids, key)
            return {
                key: _row(
                    bid.auction,
                    bid.supplier,
                    bid.volume,
                    bid.price,
                    bid.status,
                    bid.won,
                )
            }
        elif op in ("void", "clear"):
            auction = _find(self.rounds, key, "bidding")
            standing = self._offers(key, "standing")
            if op == "void":
                _check(auction.buyer == actor, "denied")
                auction.status = "cancelled"
                for bid in standing.values():
                    bid.status = "rejected"
            else:
                self._clear(auction, standing, actor)
        elif op == "round":
            auction = _find(self.rounds, key)
            return {
                key: _row(
                    auction.unit,
                    auction.start,
                    auction.buyer,
                    auction.volume,
                    auction.ceiling,
                    auction.status,
                    auction.auctioneer,
                    auction.price,
                )
            }
        elif op == "book":
            _find(self.rounds, key)
            return {
                name: _row(b.supplier, b.volume, b.price, b.won)
                for name, b in self.bids.items()
                if b.auction == key and b.status != "withdrawn"
            }
        elif op == "confirm":
            auction = _find(self.rounds, key, "allocated")
            _check(actor not in (auction.buyer, auction.auctioneer), "separation")
            self._call(
                c,
                "charter",
                "sign",
                key,
                Actor=actor,
                Ref=ref,
                Site=auction.unit,
                Key="grid",
                Kind="procure",
                Amount=auction.volume,
            )
            auction.status = "committed"
        elif op == "allocate":
            _new(self.lines, key)
            auction = _find(self.rounds, ref, "committed")
            period = c.get("Key", "")
            _check(
                all(
                    line.period != period or line.status == "removed"
                    for line in self.lines.values()
                ),
                "duplicate",
            )
            values = self._call(c, "metering", "consumption", period)
            unit, facility = values[:2]
            start, last, incoming, outgoing, _, estimates = map(int, values[2:])
            _check(unit == auction.unit and start == auction.start, "mismatch")
            attached = self._attached(ref)
            _check(all(line.last == last for line in attached), "mismatch")
            _check(all(line.facility != facility for line in attached), "duplicate")
            self.lines[key] = _Line(
                ref, period, facility, last, incoming, outgoing, estimates
            )
        elif op == "remove":
            line = _find(self.lines, key, "attached")
            _find(self.rounds, line.auction, "committed")
            line.status = "removed"
        elif op == "line":
            line = _find(self.lines, key)
            return {
                key: _row(
                    line.auction,
                    line.period,
                    line.facility,
                    line.last,
                    line.imports,
                    line.exports,
                    line.estimates,
                    line.status,
                )
            }
        elif op == "reconcile":
            auction = _find(self.rounds, key, "committed")
            _check(actor == auction.auctioneer, "denied")
            tax = c.get("Tax", 0)
            _check(
                auction.price <= amount <= LIMIT and 0 <= tax <= auction.price,
                "invalid",
            )
            attached = self._attached(key)
            _check(attached, "empty")
            demand = sum(line.imports - line.exports for line in attached)
            estimates = sum(line.estimates for line in attached)
            buy = max(demand - auction.volume, 0)
            sell = max(auction.volume - demand, 0)
            charge = auction.price * auction.volume + buy * amount - sell * tax
            auction.balance = _row(demand, auction.volume, buy, sell, charge, estimates)
            auction.status = "provisional" if estimates else "balanced"
            for line in attached:
                line.status = "settled"
        elif op == "countersign":
            auction = _find(self.rounds, key, "provisional")
            _check(actor not in (auction.auctioneer, auction.buyer), "separation")
            auction.status = "balanced"
        elif op == "balance":
            auction = _find(self.rounds, key, "provisional", "balanced", "closed")
            return {key: auction.balance}
        elif op in ("invoice", "reject", "approve", "settle", "payable", "evidence"):
            return self._remittance(c, op, key, ref, actor, amount)
        elif op in ("close", "report"):
            auction = _find(self.rounds, key, "balanced" if op == "close" else "closed")
            winners = self._offers(key, "awarded")
            if op == "report":
                return {
                    b.supplier: _row(b.won, b.won * auction.price)
                    for b in winners.values()
                }
            paid = {i.bid for i in self.invoices.values() if i.status == "paid"}
            _check(winners.keys() <= paid, "incomplete")
            auction.status = "closed"
        else:
            raise _Rejected("unknown")

    def _offers(self, key, status):
        return {
            name: b
            for name, b in self.bids.items()
            if b.auction == key and b.status == status
        }

    def _attached(self, key):
        return [
            line
            for line in self.lines.values()
            if line.auction == key and line.status == "attached"
        ]

    @staticmethod
    def _clear(auction, standing, actor):
        _check(
            actor != auction.buyer
            and all(b.supplier != actor for b in standing.values()),
            "separation",
        )
        _check(sum(b.volume for b in standing.values()) >= auction.volume, "short")
        remaining = auction.volume

        def price(name):
            return standing[name].price

        for level, names in groupby(sorted(standing, key=price), key=price):
            bids = list(names)
            available = sum(standing[name].volume for name in bids)
            take = min(remaining, available)
            # Common denominator per price level. Rank integer remainders
            # directly to preserve exact ties even for large volume products.
            shares = {
                name: divmod(take * standing[name].volume, available) for name in bids
            }
            extras = take - sum(q for q, _ in shares.values())
            ranked = sorted(bids, key=lambda name: (-shares[name][1], name))
            for index, name in enumerate(ranked):
                standing[name].won = shares[name][0] + int(index < extras)
            remaining -= take
            auction.price = level
            if not remaining:
                break
        for bid in standing.values():
            bid.status = "awarded" if bid.won else "rejected"
        auction.status = "allocated"
        auction.auctioneer = actor

    def _remittance(self, c, op, key, ref, actor, amount):
        if op == "invoice":
            _new(self.invoices, key)
            bid = _find(self.bids, ref, "awarded")
            auction = _find(self.rounds, bid.auction, "balanced")
            _check(actor == bid.supplier, "denied")
            _check(amount == bid.won * auction.price, "mismatch")
            _check(
                all(i.bid != ref or i.status == "void" for i in self.invoices.values()),
                "duplicate",
            )
            self.invoices[key] = _Invoice(ref, amount)
            return
        invoice = _find(self.invoices, key)
        bid = self.bids[invoice.bid]
        auction = self.rounds[bid.auction]
        if op == "reject":
            _check(invoice.status == "pending")
            _check(actor == auction.buyer, "denied")
            invoice.status = "void"
        elif op == "approve":
            _check(invoice.status == "pending")
            _check(
                actor not in (bid.supplier, auction.buyer, auction.auctioneer),
                "separation",
            )
            invoice.status = "approved"
        elif op == "settle":
            _check(invoice.status in ("approved", "partial"))
            _new(self.wires, ref)
            wire = self._call(c, "treasury", "wire", ref)
            _check(wire[7] == "final", "waiting")
            principal = int(wire[1])
            unpaid = invoice.amount - invoice.paid
            _check(principal <= unpaid, "excess")
            invoice.payments[ref] = principal
            self.wires.add(ref)
            invoice.status = "paid" if principal == unpaid else "partial"
        elif op == "payable":
            return {
                key: _row(invoice.bid, invoice.amount, invoice.status, invoice.paid)
            }
        else:
            return {name: str(value) for name, value in invoice.payments.items()}
