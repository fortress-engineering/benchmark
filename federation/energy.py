"""Settlement intervals and uniform-price procurement reference."""

from types import SimpleNamespace as Fact
from commerce.model import new, get, expect, Reject
from .oracle import fields, row, positive, valid


def find(table, i, statuses):
    v = get(table, i)
    expect(v.status in statuses.split())
    return v


class Metering:
    def __init__(self):
        self.meters = {}
        self.windows = {}
        self.readings = {}
        self.active = {}

    def open(self, x):
        return next(
            (
                w
                for w in self.windows.values()
                if w.meter == x and w.status in ("open", "proposed")
            ),
            None,
        )

    def slots(self, w):
        return {
            day: self.readings.get(self.active.get((w.meter, day)))
            for day in range(w.first, w.last + 1)
        }

    def enter(self, i, meter, d, n, t, old="", estimated=False):
        limit = self.meters[meter].cap
        valid(0 <= n <= limit and 0 <= t <= limit)
        status = (
            "estimated"
            if estimated
            else "suspect"
            if abs(n - t) * 5 > 4 * limit
            else "valid"
        )
        self.readings[i] = Fact(meter=meter, d=d, n=n, t=t, old=old, status=status)
        self.active[meter, d] = i

    def step(self, c, call):
        i, x, o, n, t, d, a = c.ID, c.Ref, c.Op, c.Amount, c.Tax, c.Day, c.Actor
        if o == "install":
            new(self.meters, i)
            expect(all(v.facility != x for v in self.meters.values()), "duplicate")
            valid(positive(n))
            values = call("outage", "facility", ID=x)[x].split(":")
            expect(values[5] == "operating")
            self.meters[i] = Fact(
                facility=x,
                unit=values[1],
                actor=a,
                cap=n,
                status="online",
                generation=1,
                through=0,
            )
        elif o == "isolate":
            find(self.meters, i, "online").status = "isolated"
        elif o == "reconnect":
            find(self.meters, i, "isolated").status = "online"
        elif o == "upgrade":
            v = find(self.meters, i, "isolated")
            expect(v.generation == 1)
            expect(v.actor == a, "denied")
            v.generation = 2
        elif o == "instrument":
            v = get(self.meters, i)
            return row(
                i, v.facility, v.unit, v.actor, v.status, v.cap, v.generation, v.through
            )
        elif o == "packet":
            new(self.readings, i)
            v = find(self.meters, x, "online")
            valid(positive(d))
            expect(d > v.through, "sealed")
            new(self.active, (x, d))
            valid(c.Version in (0, 1, 2))
            expect(c.Version <= v.generation, "upgrade")
            valid(c.Version == 2 or t == 0)
            self.enter(i, x, d, n, t)
        elif o == "reading":
            r = get(self.readings, i)
            return row(
                i,
                r.meter,
                r.d,
                r.n - r.t,
                r.status,
                *([] if c.Version == 1 else [r.n, r.t]),
            )
        elif o == "adjust":
            new(self.readings, i)
            r = find(self.readings, x, "suspect estimated valid")
            v = self.meters[r.meter]
            expect(v.actor == a, "denied")
            expect(r.d > v.through, "sealed")
            w = self.open(r.meter)
            expect(not w or r.d > w.last, "frozen")
            valid(v.generation == 2 or not t)
            self.enter(i, r.meter, r.d, n, t, x)
            r.status = "replaced"
        elif o == "validate":
            r = find(self.readings, i, "suspect")
            expect(self.meters[r.meter].actor != a, "separation")
            r.status = "valid"
        elif o == "trace":
            r = get(self.readings, i)
            return {
                j: fields(v.old, v.status)
                for j, v in self.readings.items()
                if v.meter == r.meter and r.d == v.d
            }
        else:
            return self.settle(c)

    def settle(self, c):
        i, x, d, o, a = c.ID, c.Ref, c.Day, c.Op, c.Actor
        if o == "window":
            new(self.windows, i)
            v = get(self.meters, x)
            last = d + c.Units - 1
            valid(1 <= d <= last <= 1000000 and (d - 1) // 96 == (last - 1) // 96)
            expect(d == v.through + 1, "gap")
            expect(not self.open(x), "pending")
            self.windows[i] = Fact(
                meter=x, first=d, last=last, status="open", peak=0, estimates=0
            )
        elif o == "gaps":
            w = find(self.windows, i, "open")
            return {
                str(slot): "missing" if not r else r.status
                for slot, r in self.slots(w).items()
                if not r or r.status == "suspect"
            }
        elif o == "estimate":
            new(self.readings, i)
            w = find(self.windows, x, "open")
            expect(w.first <= d <= w.last, "outside")
            new(self.active, (w.meter, d))
            m = self.meters[w.meter]
            expect(a == m.actor, "denied")
            self.enter(i, w.meter, d, c.Amount, 0, estimated=True)
            slots = self.slots(w)
            expect(
                sum(1 for r in slots.values() if r and r.status == "estimated") * 4
                <= len(slots),
                "quota",
            )
        elif o == "cancel":
            find(self.windows, i, "open proposed").status = "cancelled"
        elif o == "propose":
            w = find(self.windows, i, "open")
            expect(self.meters[w.meter].actor == a, "denied")
            rs = self.slots(w).values()
            expect(all(r and r.status != "suspect" for r in rs), "incomplete")
            w.estimates = sum(r.status == "estimated" for r in rs)
            expect(w.estimates * 4 <= len(rs), "quota")
            w.peak = max([0] + [r.n - r.t for r in rs])
            w.status = "proposed"
        elif o == "seal":
            w = find(self.windows, i, "proposed")
            v = self.meters[w.meter]
            expect(a != v.actor, "separation")
            w.status, v.through = "closed", w.last
        elif o == "period":
            w = get(self.windows, i)
            return row(i, w.meter, w.first, w.last, w.status, w.estimates, w.peak)
        elif o == "consumption":
            w = find(self.windows, i, "closed")
            v = self.meters[w.meter]
            rs = self.slots(w).values()
            n = sum(r.n for r in rs)
            t = sum(r.t for r in rs)
            return row(
                i,
                v.unit,
                v.facility,
                w.first,
                w.last,
                *([n - t] if c.Version == 1 else [n, t, w.peak, w.estimates]),
            )
        elif o == "series":
            w = find(self.windows, i, "closed")
            return {
                str(d): fields(r.n, r.t, r.status) for d, r in self.slots(w).items()
            }
        else:
            raise Reject("unknown")


class Grid:
    def __init__(self):
        self.rounds = {}
        self.bids = {}
        self.lines = {}
        self.bills = {}

    def offers(self, i, state):
        return {
            k: b for k, b in self.bids.items() if b.round == i and b.status == state
        }

    def attached(self, i):
        return [
            v for v in self.lines.values() if v.round == i and v.status == "attached"
        ]

    def allocate(self, i, actor):
        r = find(self.rounds, i, "bidding")
        bids = self.offers(i, "standing")
        expect(
            r.buyer != actor and all(b.supplier != actor for b in bids.values()),
            "separation",
        )
        left = r.units
        expect(sum(b.units for b in bids.values()) >= left, "short")
        r.auctioneer, r.status = actor, "allocated"
        for price in sorted({b.price for b in bids.values()}):
            layer = {j: b for j, b in bids.items() if b.price == price}
            volume = sum(b.units for b in layer.values())
            supply = min(volume, left)
            if supply:
                r.price = price
            numerators = {j: b.units * supply for j, b in layer.items()}
            remaining = supply - sum(q // volume for q in numerators.values())
            priority = sorted(layer, key=lambda j: (-(numerators[j] % volume), j))
            for rank, j in enumerate(priority):
                b = bids[j]
                b.won = numerators[j] // volume + int(rank < remaining)
                b.status = "awarded" if b.won else "rejected"
            left -= supply

    def step(self, c, call):
        i, o, x, a, n, u = c.ID, c.Op, c.Ref, c.Actor, c.Amount, c.Units
        if o == "invite":
            new(self.rounds, i)
            valid(positive(c.Day) and positive(u) and positive(n))
            expect(call("charter", "unit", ID=c.Site)[c.Site].split(":")[3] == "active")
            self.rounds[i] = Fact(
                unit=c.Site,
                first=c.Day,
                units=u,
                buyer=a,
                cap=n,
                status="bidding",
                auctioneer="",
                price=0,
            )
        elif o == "bid":
            new(self.bids, i)
            r = find(self.rounds, x, "bidding")
            expect(a != r.buyer, "separation")
            expect(
                all(b.supplier != a for b in self.offers(x, "standing").values()),
                "duplicate",
            )
            valid(positive(u) and positive(n))
            expect(n <= r.cap, "ceiling")
            self.bids[i] = Fact(
                round=x, units=u, price=n, supplier=a, status="standing", won=0
            )
        elif o == "withdraw":
            b = find(self.bids, i, "standing")
            expect(a == b.supplier, "denied")
            b.status = "withdrawn"
        elif o == "void":
            r = find(self.rounds, i, "bidding")
            expect(r.buyer == a, "denied")
            r.status = "cancelled"
            for b in self.offers(i, "standing").values():
                b.status = "rejected"
        elif o == "clear":
            self.allocate(i, a)
        elif o == "round":
            r = get(self.rounds, i)
            return row(
                i,
                r.unit,
                r.first,
                r.buyer,
                r.units,
                r.cap,
                r.status,
                r.auctioneer,
                r.price,
            )
        elif o == "award":
            b = get(self.bids, i)
            return row(i, b.round, b.supplier, b.units, b.price, b.status, b.won)
        elif o == "confirm":
            r = find(self.rounds, i, "allocated")
            expect(a not in (r.auctioneer, r.buyer), "separation")
            call(
                "charter",
                "sign",
                ID=i,
                Actor=a,
                Ref=x,
                Site=r.unit,
                Key="grid",
                Kind="procure",
                Amount=r.units,
            )
            r.status = "committed"
        elif o == "book":
            get(self.rounds, i)
            return {
                j: fields(b.supplier, b.units, b.price, b.won)
                for j, b in self.bids.items()
                if b.round == i and b.status != "withdrawn"
            }
        else:
            return self.balance(c, call)

    def balance(self, c, call):
        i, o, x, a, k = c.ID, c.Op, c.Ref, c.Actor, c.Key
        if o == "allocate":
            new(self.lines, i)
            r = find(self.rounds, x, "committed")
            expect(
                all(
                    v.period != k or v.status == "removed" for v in self.lines.values()
                ),
                "duplicate",
            )
            unit, facility, start, end, n, t, _, count = call(
                "metering", "consumption", ID=k
            )[k].split(":")
            expect(unit == r.unit and int(start) == r.first, "mismatch")
            attached = self.attached(x)
            expect(all(v.end == int(end) for v in attached), "mismatch")
            expect(all(v.facility != facility for v in attached), "duplicate")
            self.lines[i] = Fact(
                round=x,
                period=k,
                facility=facility,
                end=int(end),
                n=int(n),
                t=int(t),
                estimates=int(count),
                status="attached",
            )
        elif o == "remove":
            v = find(self.lines, i, "attached")
            find(self.rounds, v.round, "committed")
            v.status = "removed"
        elif o == "line":
            v = get(self.lines, i)
            return row(
                i, v.round, v.period, v.facility, v.end, v.n, v.t, v.estimates, v.status
            )
        elif o == "reconcile":
            r = find(self.rounds, i, "committed")
            expect(a == r.auctioneer, "denied")
            valid(0 <= c.Tax <= r.price <= c.Amount <= 1000000)
            lines = self.attached(i)
            expect(lines, "empty")
            demand = sum(v.n - v.t for v in lines)
            estimates = sum(v.estimates for v in lines)
            buy = max(0, demand - r.units)
            sell = max(0, r.units - demand)
            r.invoice = (
                demand,
                r.units,
                buy,
                sell,
                r.units * r.price + c.Amount * buy - c.Tax * sell,
                estimates,
            )
            r.status = "provisional" if estimates else "balanced"
            for v in lines:
                v.status = "settled"
        elif o == "countersign":
            r = find(self.rounds, i, "provisional")
            expect(a not in (r.buyer, r.auctioneer), "separation")
            r.status = "balanced"
        elif o == "balance":
            return row(i, *find(self.rounds, i, "provisional balanced closed").invoice)
        else:
            return self.remit(c, call)

    def remit(self, c, call):
        i, o, x, a = c.ID, c.Op, c.Ref, c.Actor
        if o == "invoice":
            new(self.bills, i)
            b = find(self.bids, x, "awarded")
            r = find(self.rounds, b.round, "balanced")
            expect(a == b.supplier, "denied")
            expect(c.Amount == r.price * b.won, "mismatch")
            expect(
                all(v.bid != x or v.status == "void" for v in self.bills.values()),
                "duplicate",
            )
            self.bills[i] = Fact(bid=x, amount=c.Amount, status="pending", payments={})
        elif o in ("reject", "approve"):
            v = find(self.bills, i, "pending")
            b = self.bids[v.bid]
            r = self.rounds[b.round]
            if o == "reject":
                expect(a == r.buyer, "denied")
                v.status = "void"
            else:
                expect(a not in (r.buyer, r.auctioneer, b.supplier), "separation")
                v.status = "approved"
        elif o == "settle":
            v = find(self.bills, i, "approved partial")
            expect(
                all(x not in bill.payments for bill in self.bills.values()), "duplicate"
            )
            wire = call("treasury", "wire", ID=x)[x].split(":")
            expect(wire[7] == "final", "waiting")
            n = int(wire[1])
            expect(n <= v.amount - sum(v.payments.values()), "excess")
            v.payments[x] = n
            v.status = "paid" if sum(v.payments.values()) == v.amount else "partial"
        elif o == "payable":
            v = get(self.bills, i)
            return row(i, v.bid, v.amount, v.status, sum(v.payments.values()))
        elif o == "evidence":
            return {j: str(n) for j, n in get(self.bills, i).payments.items()}
        elif o == "close":
            r = find(self.rounds, i, "balanced")
            paid = {v.bid for v in self.bills.values() if v.status == "paid"}
            expect(set(self.offers(i, "awarded")).issubset(paid), "incomplete")
            r.status = "closed"
        elif o == "report":
            r = find(self.rounds, i, "closed")
            return {
                b.supplier: fields(b.won, b.won * r.price)
                for b in self.offers(i, "awarded").values()
            }
        else:
            raise Reject("unknown")
