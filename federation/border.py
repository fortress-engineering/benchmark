"""Independent valuation, surety, distribution rights and loss accounting."""

from types import SimpleNamespace as Fact
from commerce.model import expect, new, get, Reject
from .oracle import fields, row, positive, valid


def confirmed(call, allowed, *args, **kwargs):
    try:
        call(*args, **kwargs)
    except Reject as exc:
        if str(exc) != allowed:
            raise


def transition(table, key, required, next_status):
    record = get(table, key)
    expect(record.status in required.split())
    record.status = next_status
    return record


class Customs:
    def __init__(self):
        self.today = 1
        self.agents = {}
        self.rates = {}
        self.prohibited = set()
        self.bonds = {}
        self.docs = {}
        self.goods = {}
        self.paid = {}
        self.deliveries = {}

    def estimate(self, sku, origin, value):
        expect(origin not in self.prohibited, "embargo")
        valid(positive(value))
        rates = [
            (r.day, k)
            for k, r in self.rates.items()
            if r.country == origin and r.sku == sku and r.day <= self.today
        ]
        expect(rates, "missing")
        _, k = max(rates)
        rate = self.rates[k]
        duty = (rate.duty * value + 5000) // 10000
        tax = (rate.vat * (value + duty) + 5000) // 10000
        return k, duty, tax, duty + tax

    def totals(self, key):
        parts = [v for v in self.goods.values() if v.ref == key]
        return (
            sum(v.duty for v in parts),
            sum(v.vat for v in parts),
            sum(n for j, wire, n, actor in self.paid.values() if j == key),
        )

    def exposure(self, key):
        return sum(
            sum(self.totals(j)[:2])
            for j, v in self.docs.items()
            if v.bond == key and v.status in ("filed", "held", "appealed", "examined")
        )

    def quantity(self, key, stages):
        return sum(
            v.units
            for v in self.deliveries.values()
            if v.ref == key and v.status in stages.split()
        )

    def step(self, c, call):
        o, i, x, k, a, n, t, d, u = (
            c.Op,
            c.ID,
            c.Ref,
            c.Key,
            c.Actor,
            c.Amount,
            c.Kind,
            c.Day,
            c.Units,
        )
        if o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d
        elif o == "importer":
            new(self.agents, i)
            company, _, _, state = call("charter", "unit", ID=x)[x].split(":")
            expect(state == "active")
            self.agents[i] = Fact(unit=x, company=company, broker=a, status="licensed")
        elif o == "suspend":
            transition(self.agents, i, "licensed", "suspended")
        elif o == "license":
            transition(self.agents, i, "suspended", "licensed")
        elif o == "identity":
            j = get(self.agents, i)
            return row(i, j.unit, j.company, j.broker, j.status)
        elif o == "tariff":
            new(self.rates, i)
            valid(0 <= n <= 10000 and 0 <= c.Tax <= 10000 and self.today <= d <= 365000)
            expect(
                all(
                    (r.sku, r.country, r.day) != (c.SKU, t, d)
                    for r in self.rates.values()
                ),
                "duplicate",
            )
            self.rates[i] = Fact(sku=c.SKU, country=t, day=d, duty=n, vat=c.Tax)
        elif o in ("ban", "lift"):
            expect((i in self.prohibited) == (o == "lift"))
            self.prohibited.symmetric_difference_update({i})
        elif o == "quote":
            return row(i, *self.estimate(c.SKU, t, n))
        elif o == "bond":
            new(self.bonds, i)
            expect(get(self.agents, x).status == "licensed")
            valid(positive(n) and self.today <= d <= 365000)
            self.bonds[i] = Fact(ref=x, limit=n, end=d)
        elif o == "coverage":
            b = get(self.bonds, i)
            return row(i, b.ref, b.limit, b.end, self.exposure(i))

        elif o == "manifest":
            new(self.docs, i)
            agent = get(self.agents, x)
            expect(agent.status == "licensed")
            expect(a == agent.broker, "denied")
            self.docs[i] = Fact(
                agent=x,
                site=c.Site,
                origin=t,
                status="draft",
                bond="",
                penalty=0,
                inspector="",
            )
        elif o == "goods":
            new(self.goods, i)
            expect(get(self.docs, x).status == "draft")
            valid(1 <= u <= 10000 and positive(n))
            self.goods[i] = Fact(
                ref=x,
                sku=c.SKU,
                units=u,
                price=n,
                status="listed",
                tariff="",
                duty=0,
                vat=0,
            )
        elif o == "remove":
            v = transition(self.goods, i, "listed", "removed")
            expect(self.docs[v.ref].status == "draft")
        elif o == "item":
            v = get(self.goods, i)
            extra = (
                []
                if c.Version == 1
                else [self.quantity(i, "delivered"), self.quantity(i, "pending staged")]
            )
            return row(
                i,
                v.ref,
                v.sku,
                v.units,
                v.price,
                v.status,
                v.tariff,
                v.duty,
                v.vat,
                *extra,
            )
        elif o == "file":
            v = transition(self.docs, i, "draft", "filed")
            expect(self.agents[v.agent].status == "licensed")
            b = get(self.bonds, k)
            expect(v.agent == b.ref, "mismatch")
            expect(self.today <= b.end, "expired")
            listed = [
                j for j, g in self.goods.items() if g.ref == i and g.status == "listed"
            ]
            expect(listed, "empty")
            for j in sorted(listed):
                g = self.goods[j]
                g.tariff, g.duty, g.vat, _ = self.estimate(g.sku, v.origin, g.price)
                g.status = "bonded"
            v.bond = k
            expect(self.exposure(k) <= b.limit, "limit")
        elif o == "withdraw":
            transition(self.docs, i, "draft filed", "withdrawn")
            for g in self.goods.values():
                if g.ref == i and g.status != "removed":
                    g.status = "cancelled"

        elif o == "declaration":
            v = get(self.docs, i)
            return row(
                i,
                v.agent,
                v.site,
                v.origin,
                v.status,
                v.bond,
                *self.totals(i),
                v.penalty,
            )
        elif o == "inspect":
            v = transition(self.docs, i, "filed", "held" if t == "hold" else "examined")
            expect(self.agents[v.agent].broker != a, "separation")
            valid((t == "clear" and n == 0) or (t == "hold" and positive(n)))
            v.inspector, v.penalty = a, n
        elif o == "appeal":
            v = transition(self.docs, i, "held", "appealed")
            expect(a == self.agents[v.agent].broker, "denied")
        elif o == "decide":
            v = transition(self.docs, i, "appealed", "examined")
            expect(a not in (v.inspector, self.agents[v.agent].broker), "separation")
            valid(0 <= n <= v.penalty)
            v.penalty = n
        elif o == "concede":
            transition(self.docs, i, "held", "examined")
        elif o == "remit":
            new(self.paid, i)
            v = get(self.docs, x)
            expect(v.status == "examined")
            duty, tax, paid = self.totals(x)
            valid(positive(n) and n <= duty + tax + v.penalty - paid)
            expect(all(p[1] != k for p in self.paid.values()), "duplicate")
            wire = call("treasury", "wire", ID=k)[k].split(":")
            expect(wire[-1] == "final", "waiting")
            expect(int(wire[1]) == n and a == wire[4], "mismatch")
            self.paid[i] = x, k, n, a
        elif o == "payment":
            return row(i, *get(self.paid, i))
        elif o == "authorize":
            v = transition(self.docs, i, "examined", "cleared")
            duty, tax, paid = self.totals(i)
            expect(paid == duty + tax + v.penalty, "balance")
            j = self.agents[v.agent]
            expect(a not in (j.broker, v.inspector), "separation")
            bonded = [
                g for g in self.goods.values() if g.ref == i and g.status == "bonded"
            ]
            call(
                "charter",
                "sign",
                ID=i,
                Ref=k,
                Site=j.unit,
                Actor=a,
                Key="customs",
                Kind="inspect",
                Amount=len(bonded),
            )
            for g in bonded:
                g.status = "free"

        elif o == "permit":
            new(self.deliveries, i)
            g = get(self.goods, x)
            expect(g.status == "free")
            valid(positive(u))
            expect(
                self.quantity(x, "pending staged delivered") + u <= g.units, "shortage"
            )
            self.deliveries[i] = Fact(ref=x, units=u, status="staged")
        elif o == "retract":
            transition(self.deliveries, i, "staged", "cancelled")
        elif o == "consign":
            transition(self.deliveries, i, "staged", "pending")
        elif o == "unload":
            v = transition(self.deliveries, i, "pending", "delivered")
            g = self.goods[v.ref]
            confirmed(
                call,
                "duplicate",
                "warehouse",
                "receive",
                ID="B~" + i,
                Site=self.docs[g.ref].site,
                SKU=g.sku,
                Units=v.units,
            )
            if self.quantity(v.ref, "delivered") == g.units:
                g.status = "stocked"
        elif o == "finish":
            transition(self.docs, i, "cleared", "closed")
            expect(
                all(
                    g.status in ("removed", "stocked")
                    for g in self.goods.values()
                    if g.ref == i
                ),
                "incomplete",
            )
        elif o == "delivery":
            v = get(self.deliveries, i)
            return row(i, v.ref, v.units, v.status)
        elif o == "summary":
            get(self.agents, i)
            rows = {}
            for j, v in self.docs.items():
                if v.agent != i or v.status == "withdrawn":
                    continue
                duty, tax, paid = self.totals(j)
                qty = sum(
                    self.quantity(key, "delivered")
                    for key, g in self.goods.items()
                    if g.ref == j
                )
                data = duty, tax, v.penalty, paid, duty + tax + v.penalty - paid, qty
                rows[v.site] = [
                    a + b for a, b in zip(rows.get(v.site, [0] * 6), data, strict=True)
                ]
            return {k: fields(*v) for k, v in rows.items()}
        else:
            raise Reject("unknown")


class Transit:
    def __init__(self):
        self.today = 1
        self.batches = {}
        self.rights = {}
        self.carriers = {}
        self.shipments = {}

    def totals(self, field, key):
        sent = held = 0
        for s in self.shipments.values():
            if getattr(s, field) != key or s.status == "cancelled":
                continue
            if s.status == "enroute" or s.arrival:
                sent += s.n
            else:
                held += s.n
        return held, sent

    def step(self, c, call):
        o, i, x, k, a, n, t, d, u = (
            c.Op,
            c.ID,
            c.Ref,
            c.Key,
            c.Actor,
            c.Amount,
            c.Kind,
            c.Day,
            c.Units,
        )
        if o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d
        elif o == "register":
            new(self.batches, i)
            expect(
                all(
                    b.status == "void" or b.delivery != x for b in self.batches.values()
                ),
                "duplicate",
            )
            valid(positive(u))
            item, amount, status = call("customs", "delivery", ID=x)[x].split(":")
            expect(status == "delivered", "waiting")
            expect(int(amount) == u, "mismatch")
            self.batches[i] = Fact(
                delivery=x,
                item=item,
                sku=c.SKU,
                site=c.Site,
                units=u,
                status="provisional",
                declaration="",
                importer="",
                origin="",
            )
        elif o == "validate":
            b = transition(self.batches, i, "provisional", "checked")
            item = call("customs", "item", ID=b.item)[b.item].split(":")
            expect(item[1] == b.sku and int(item[8]) >= b.units, "mismatch")
            b.declaration = item[0]
        elif o == "admit":
            b = transition(self.batches, i, "checked", "available")
            doc = call("customs", "declaration", ID=b.declaration)[b.declaration].split(
                ":"
            )
            expect(doc[1] == b.site, "mismatch")
            b.importer, b.origin = doc[0], doc[2]
        elif o == "void":
            transition(self.batches, i, "provisional checked", "void")
        elif o == "batch":
            b = get(self.batches, i)
            return row(
                i,
                b.delivery,
                b.item,
                b.sku,
                b.site,
                b.units,
                b.status,
                b.declaration,
                b.importer,
                b.origin,
                *self.totals("batch", i),
            )

        elif o == "license":
            new(self.rights, i)
            valid(self.today <= d <= 365000 and positive(u))
            self.rights[i] = Fact(dest=t, sku=c.SKU, end=d, units=u, status="active")
        elif o == "revoke":
            transition(self.rights, i, "active", "revoked")
        elif o == "authority":
            v = get(self.rights, i)
            return row(
                i, v.dest, v.sku, v.end, v.units, v.status, *self.totals("right", i)
            )
        elif o == "carrier":
            new(self.carriers, i)
            valid(positive(n))
            self.carriers[i] = Fact(dispatcher=a, capacity=n, status="ready")
        elif o == "ground":
            transition(self.carriers, i, "ready", "grounded")
        elif o == "restore":
            transition(self.carriers, i, "grounded", "ready")
        elif o == "book":
            new(self.shipments, i)
            b = get(self.batches, x)
            expect(b.status == "available")
            v = get(self.rights, k)
            expect(v.status == "active")
            expect(v.sku == b.sku, "mismatch")
            expect(v.dest != b.origin, "domestic")
            expect(self.today <= v.end, "expired")
            valid(positive(u))
            expect(sum(self.totals("batch", x)) + u <= b.units, "shortage")
            expect(sum(self.totals("right", k)) + u <= v.units, "quota")
            self.shipments[i] = Fact(
                batch=x,
                right=k,
                n=u,
                sender=a,
                carrier="",
                day=0,
                status="planned",
                arrival=0,
                received=0,
                receiver="",
                price=0,
                paid=0,
            )
        elif o == "arrivals":
            get(self.carriers, i)
            return {
                j: fields(s.arrival, s.arrival - s.day, s.received, s.n - s.received)
                for j, s in self.shipments.items()
                if s.carrier == i and s.arrival
            }
        else:
            return self.delivery(c, call)

    def delivery(self, c, call):
        o, i, x, a, n, d, u = c.Op, c.ID, c.Ref, c.Actor, c.Amount, c.Day, c.Units
        states = dict(
            assign="planned",
            unassign="assigned",
            approve="assigned",
            reserve="securing",
            cancel="planned assigned",
            recall="loaded",
            release="cancelling",
            depart="loaded",
            dispatch="dispatching",
            shipment="",
            receive="enroute",
            survey="short",
            recover="surveyed",
            settle="surveyed",
            loss="",
        )
        expect(o in states, "unknown")
        s = get(self.shipments, i)
        expect(not states[o] or s.status in states[o].split())
        batch = self.batches[s.batch]
        right = self.rights[s.right]
        if o == "assign":
            r = get(self.carriers, x)
            expect(r.status == "ready")
            expect(r.dispatcher != s.sender, "separation")
            expect(r.capacity >= s.n, "capacity")
            expect(
                not any(
                    j.carrier == x
                    and j.day == d
                    and not j.arrival
                    and j.status not in ("cancelled", "planned")
                    for j in self.shipments.values()
                ),
                "busy",
            )
            valid(self.today <= d <= right.end)
            s.carrier, s.day, s.status = x, d, "assigned"
        elif o == "unassign":
            s.carrier, s.day, s.status = "", 0, "planned"
        elif o == "approve":
            expect(self.today == s.day, "stale")
            expect(right.status == "active")
            expect(
                a not in (s.sender, self.carriers[s.carrier].dispatcher), "separation"
            )
            call(
                "charter",
                "sign",
                ID=i,
                Ref=x,
                Site=c.Site,
                Actor=a,
                Key="transit",
                Kind="ship",
                Amount=s.n,
            )
            s.status = "securing"
        elif o == "reserve":
            confirmed(
                call,
                "duplicate",
                "warehouse",
                "reserve",
                ID="T~" + i,
                Site=batch.site,
                SKU=batch.sku,
                Units=s.n,
            )
            s.status = "loaded"
        elif o in ("release", "dispatch"):
            confirmed(
                call,
                "conflict",
                "warehouse",
                "cancel" if o == "release" else "dispatch",
                ID="T~" + i,
            )
            s.status = "cancelled" if o == "release" else "enroute"

        elif o == "shipment":
            extra = [] if c.Version == 1 else [s.arrival, s.received]
            return row(
                i, s.batch, s.right, s.n, s.sender, s.carrier, s.day, s.status, *extra
            )
        elif o == "receive":
            expect(
                a not in (s.sender, self.carriers[s.carrier].dispatcher), "separation"
            )
            valid(0 <= u <= s.n)
            s.receiver, s.received, s.arrival = a, u, self.today
            s.status = "delivered" if u == s.n else "short"
        elif o == "survey":
            expect(
                a not in (s.receiver, self.carriers[s.carrier].dispatcher), "separation"
            )
            valid(positive(n))
            s.price, s.status = n, "surveyed"
        elif o == "recover":
            valid(0 < u <= s.n - s.received)
            s.received += u
            if s.received == s.n:
                s.status = "delivered"
        elif o == "settle":
            valid(0 <= n <= (s.n - s.received) * s.price)
            s.paid, s.status = n, "settled"
        elif o == "loss":
            qty = s.n - s.received if s.arrival else 0
            return row(i, s.receiver, qty, s.price, s.price * qty, s.paid)
        else:
            s.status = {
                "depart": "dispatching",
                "cancel": "cancelled",
                "recall": "cancelling",
            }[o]
