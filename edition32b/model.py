"""Specification model for the settlement extension. Derive balances from facts."""


class Reject(Exception):
    pass


def expect(condition, error="conflict"):
    if not condition:
        raise Reject(error)


def new(records, key):
    expect(key not in records, "duplicate")


def get(records, key):
    expect(key in records, "missing")
    return records[key]


def row(key, *values):
    return {str(key): ":".join(map(str, values))}


class Model:
    def __init__(self):
        from .assurance_model import Assurance
        from .fleet_model import Fleet
        from .ledger_model import Ledger
        from .plant_model import Plant
        from .sales_model import Trade
        from .service_model import Depot
        from .subscription_model import Billing
        from .supply_model import Office

        from .rental_model import Rental
        from .scheduler_model import Scheduler
        from .count_model import Count

        self.count = Count()
        self.changes = {}
        self.scheduler = Scheduler()
        self.rental = Rental()
        self.depot = Depot()
        self.assurance = Assurance()
        self.billing = Billing()
        self.fleet = Fleet()
        self.ledger = Ledger()
        self.plant = Plant()
        self.trade = Trade()
        self.supply = Office()
        self.sites = {}
        self.purchases = {}
        self.receipts = {}
        self.reservations = {}
        self.moves = []
        self.orders = {}
        self.returns = {}
        self.cash = {}
        self.transfers = {}
        self.lines = {}
        self.labels = {}
        self.corrections = {}
        self.closed = {}
        self.bank = {}
        self.carrier = {}

    def execute(self, c, peer=False):
        try:
            svc = c["Service"]
            op = c["Op"]
            if not peer and (svc, op) in {
                ("warehouse", "adjust"),
                ("warehouse", "dock"),
                ("bank", "send"),
                ("carrier", "book"),
            }:
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("P:")
                and (
                    (
                        svc == "merchant"
                        and op in ("refund", "payout", "reverse", "void")
                    )
                    or (svc == "warehouse" and op == "receive")
                )
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("S~")
                and (
                    (svc == "merchant" and op == "order")
                    or (svc == "warehouse" and op in ("reserve", "dispatch", "cancel"))
                    or (svc == "carrier" and op == "book")
                )
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("R~")
                and (
                    (svc == "warehouse" and op in ("reserve", "cancel", "dispatch"))
                    or (svc == "carrier" and op == "book")
                )
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("M~")
                and svc == "warehouse"
                and op in ("reserve", "cancel", "dispatch", "receive")
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("W~")
                and svc == "warehouse"
                and op in ("reserve", "cancel", "dispatch", "receive")
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("U~")
                and svc == "merchant"
                and op == "fund"
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("Q~")
                and (
                    svc == "warehouse"
                    and op in ("reserve", "cancel", "dispatch")
                    or svc == "merchant"
                    and op in ("payout", "refund", "reverse", "void")
                )
            ):
                raise Reject("forbidden")
            if (
                not peer
                and c.get("ID", "").startswith("L~")
                and (
                    svc == "warehouse"
                    and op in ("reserve", "cancel", "dispatch")
                    or svc == "merchant"
                    and op == "fund"
                )
            ):
                raise Reject("forbidden")
            if svc == "count":
                rows = self.count.execute(c, self.call)
            elif svc == "scheduler":
                rows = self.scheduler.execute(c, self.call)
            elif svc == "rental":
                rows = self.rental.execute(c, self.call)
            elif svc == "assurance":
                rows = self.assurance.execute(c, self.call)
            elif svc == "subscription":
                rows = self.billing.execute(c, self.call)
            elif svc == "fleet":
                rows = self.fleet.execute(c, self.call)
            elif svc == "ledger":
                rows = self.ledger.execute(c, self.call)
            elif svc == "plant":
                rows = self.plant.execute(c, self.call)
            elif svc == "service":
                rows = self.depot.execute(c, self.call)
            elif svc == "sales":
                rows = self.trade.execute(c, self.call)
            elif svc == "supply":
                rows = self.supply.execute(c, self.call)
            elif svc == "warehouse":
                rows = self.warehouse(c)
            elif svc == "merchant":
                rows = self.merchant(c)
            else:
                rows = self.other(c)
            return {"Code": "ok", "Rows": rows}
        except Reject as e:
            return {"Code": str(e), "Rows": None}

    def call(self, c, service, op, **kwargs):
        expect(c.get("Fault") != "offline", "deferred")
        reply = self.execute(dict(Service=service, Op=op, **kwargs), True)
        expect(c.get("Fault") != "lost", "deferred")
        expect(reply["Code"] == "ok", reply["Code"])
        return reply["Rows"]

    def other(self, c):
        service, op, k = c["Service"], c["Op"], c.get("ID", "")
        if service == "bank":
            if op == "audit":
                return {key: f"{kind}:{n}" for key, (kind, n) in self.bank.items()}
            expect(op in ("send", "reconcile"), "unknown")
            p = (c.get("Kind", ""), c.get("Amount", 0))
            if k in self.bank:
                expect(self.bank[k] == p, "disputed")
            else:
                expect(op == "send", "unmatched")
                self.bank[k] = p
        elif service == "carrier":
            if op == "audit":
                return {
                    key: ":".join(map(str, v[:3])) + ":" + str(v[-1]).lower()
                    for key, v in self.carrier.items()
                }
            if op == "book":
                terms = [c["Ref"], c["Site"], c["Units"]]
                expect(
                    k not in self.carrier or self.carrier[k][:3] == terms, "disputed"
                )
                self.carrier.setdefault(k, terms + [False])
            elif op in ("deliver", "track"):
                v = get(self.carrier, k)
                if op == "track":
                    expect(v[-1], "waiting")
                else:
                    v[-1] = True
            else:
                raise Reject("unknown")
        else:
            raise Reject("unknown")

    def available(self, site, sku=None):
        def match(v):
            return v["Site"] == site and (sku is None or sku == v["SKU"])

        stock = sum(v["Units"] for v in self.purchases.values() if match(v))
        stock += sum(
            v["Units"] - v["Amount"] for v in self.changes.values() if match(v)
        )
        stock += sum(
            q * ((dst == site) - (src == site))
            for src, dst, s, q in self.moves
            if sku in (s, None)
        )

        def count(data, status):
            return sum(
                v["Units"] for v in data.values() if match(v) and v["Status"] == status
            )

        stock += count(self.receipts, "release") - count(
            self.reservations, "dispatched"
        )
        return (
            stock,
            count(self.reservations, "active"),
            count(self.receipts, "pending"),
            count(self.receipts, "scrap"),
        )

    def room(self, site):
        stock, _, hold, _ = self.available(site)
        return self.sites[site][0] - stock - hold

    def warehouse(self, c):
        op, k = c["Op"], c.get("ID", "")
        site, sku, qty = c.get("Site"), c.get("SKU"), c.get("Units", 0)
        kind = c.get("Kind")
        if op == "adjust":
            if k in self.changes:
                expect(self.changes[k] == c)
                return
            expect(
                all(0 <= c[f] <= 10**6 for f in ("Units", "Tax", "Amount")), "invalid"
            )
            expect(get(self.sites, site)[1] == "open", "frozen")
            goods, reserved, *_ = self.available(site, sku)
            expect((goods, reserved) == (c["Amount"], c["Tax"]), "stale")
            expect(qty >= reserved, "shortage")
            expect(qty - goods <= self.room(site), "capacity")
            self.changes[k] = dict(c)
        elif op == "adjustment":
            v = get(self.changes, k)
            return row(
                k, *(v[f] for f in ("Site", "SKU", "Amount", "Tax", "Units", "Actor"))
            )
        elif op == "site":
            new(self.sites, k)
            expect(qty > 0, "invalid")
            self.sites[k] = [qty, "open"]
        elif op == "restrict":
            target = get(self.sites, k)
            expect(kind in ("open", "frozen"), "invalid")
            target[1] = kind
        elif op in ("dock", "receive", "reserve", "move", "stock"):
            if op == "dock" and k in self.receipts:
                expect(
                    all(
                        c[t] == self.receipts[k][t]
                        for t in ("Ref", "Site", "SKU", "Units")
                    )
                )
                return
            if op == "receive":
                new(self.purchases, k)
            if op == "reserve":
                new(self.reservations, k)
            if op != "stock":
                expect(qty > 0 and (op != "move" or site != c["Ref"]), "invalid")
            _, status = get(self.sites, site)
            if op == "move":
                get(self.sites, c["Ref"])
            if op == "stock":
                return row(sku, *self.available(site, sku), self.room(site), status)
            expect(
                status == "open"
                and (op != "move" or self.sites[c["Ref"]][1] == "open"),
                "frozen",
            )
            if op in ("move", "reserve"):
                stock, held, _, _ = self.available(site, sku)
                expect(qty <= stock - held, "shortage")
            if op != "reserve":
                expect(qty <= self.room(c["Ref"] if op == "move" else site), "capacity")
            if op == "receive":
                self.purchases[k] = c.copy()
            if op == "reserve":
                self.reservations[k] = dict(c, Status="active")
            if op == "dock":
                self.receipts[k] = dict(c, Status="pending", Actor="-")
            if op == "move":
                self.moves.append((site, c["Ref"], sku, qty))
        elif op in ("inspect", "receipt"):
            d = get(self.receipts, k)
            if op == "receipt":
                return row(
                    k,
                    *(d[t] for t in ("Ref", "Site", "SKU", "Units", "Status", "Actor")),
                )
            expect(d["Status"] == "pending")
            expect(kind in ("release", "scrap"), "invalid")
            d.update(Status=kind, Actor=c["Actor"])
        elif op in ("cancel", "dispatch", "reservation"):
            v = get(self.reservations, k)
            if op == "reservation":
                return row(k, *(v[t] for t in ("Site", "SKU", "Units", "Status")))
            expect(v["Status"] == "active")
            expect(op == "cancel" or self.sites[v["Site"]][1] == "open", "frozen")
            v["Status"] = "cancelled" if op == "cancel" else "dispatched"
        else:
            raise Reject("unknown")

    def totals(self):
        def active(states):
            return [v for v in self.transfers.values() if v["Status"] in states]

        posted = active(["settled"])
        gross = sum(v["Amount"] for v in posted)
        held = sum(v["Amount"] for v in active(["ready", "held"]))
        cash = sum(self.cash.values()) - gross
        return (
            cash,
            held,
            cash - held,
            gross,
            sum(v["Tax"] for v in posted),
            1 + len(self.closed),
        )

    def merchant(self, c):
        op, k, r = c["Op"], c.get("ID"), c.get("Ref")
        u, a, t = c.get("Units", 0), c.get("Amount", 0), c.get("Tax", 0)
        actor, day = c.get("Actor"), c.get("Day", 0)
        old = c.get("Version") == 1
        cash, held, available, gross, tax, period = self.totals()
        if op == "order":
            new(self.orders, k)
            expect(1 <= u <= 10000 and 1 <= a <= 10**10 and 0 <= t <= a, "invalid")
            self.orders[k] = c.copy()
        elif op in ("entitlement", "request"):
            name = r if op == "request" else k
            if op == "request" and k in self.returns:
                expect(
                    all(
                        c[x] == self.returns[k][x]
                        for x in ("Ref", "Site", "Units", "Actor")
                    )
                )
                return
            o = get(self.orders, name)
            n = o["Units"]
            prev = sum(v["Units"] for v in self.returns.values() if v["Ref"] == name)
            if op == "entitlement":
                return row(k, o["SKU"], n, n - prev, o["Amount"], o.get("Tax", 0))
            expect(u > 0, "invalid")
            expect(prev + u <= n, "shortage")

            def part(x):
                return x * (prev + u) // n - x * prev // n

            share = part(o.get("Tax", 0))
            money = share + part(o["Amount"] - o.get("Tax", 0))
            expect(money > 0, "dust")
            self.returns[k] = dict(
                c,
                Amount=money,
                Tax=share,
                Status="authorized",
                Disposition="-",
                Inspector="-",
                Approver="-",
            )
        elif op in ("collect", "confirm", "return"):
            x = get(self.returns, k)
            if op == "return":
                fields = "Ref Site Units Amount Tax Status".split()
                if not old:
                    fields += "Disposition Actor Inspector Approver".split()
                return row(k, *(x[f] for f in fields))
            if op == "collect":
                if x["Status"] != "authorized":
                    return
                expect(
                    all(
                        v["Status"] == "delivered"
                        for v in self.labels.values()
                        if v["Ref"] == k
                    ),
                    "waiting",
                )
                self.call(
                    c,
                    "warehouse",
                    "dock",
                    ID=k,
                    Ref=x["Ref"],
                    Site=x["Site"],
                    SKU=self.orders[x["Ref"]]["SKU"],
                    Units=x["Units"],
                )
                x["Status"] = "docked"
            else:
                expect(x["Status"] == "docked")
                expect(actor != x["Actor"], "forbidden")
                data = self.call(c, "warehouse", "receipt", ID=k)[k].split(":")
                expect(data[4] != "pending", "waiting")
                expect(
                    data[:4]
                    == [
                        x["Ref"],
                        x["Site"],
                        self.orders[x["Ref"]]["SKU"],
                        str(x["Units"]),
                    ],
                    "disputed",
                )
                expect(data[5] != actor, "forbidden")
                x.update(
                    Status="approved",
                    Disposition=data[4],
                    Inspector=data[5],
                    Approver=actor,
                )
        elif op == "label":
            new(self.labels, k)
            expect(get(self.returns, r)["Status"] == "authorized")
            expect(all(v["Ref"] != r for v in self.labels.values()), "duplicate")
            self.labels[k] = dict(c, Status="planned")
        elif op in ("tender", "track", "shipment"):
            v = get(self.labels, k)
            if op == "shipment":
                return row(k, v["Ref"], v["Actor"], v["Status"])
            if op == "tender":
                if v["Status"] != "planned":
                    return
                x = self.returns[v["Ref"]]
                self.call(
                    c,
                    "carrier",
                    "book",
                    ID=k,
                    Ref=v["Ref"],
                    Site=x["Site"],
                    Units=x["Units"],
                )
                v["Status"] = "moving"
            else:
                expect(v["Status"] != "planned")
                if v["Status"] == "moving":
                    self.call(c, "carrier", "track", ID=k)
                    v["Status"] = "delivered"
        elif op == "fund":
            new(self.cash, k)
            expect(a > 0, "invalid")
            self.cash[k] = a
        elif op == "balance":
            return row("cash", *self.totals())
        elif op in ("payout", "refund"):
            new(self.transfers, k)
            if op == "refund":
                x = get(self.returns, r)
                expect(x["Status"] == "approved")
                expect(actor not in (x["Actor"], x["Approver"]), "forbidden")
                a, t = x["Amount"], x["Tax"]
            else:
                expect(a > 0, "invalid")
                r, t = "-", 0
            expect(a <= available, "funds")
            self.transfers[k] = dict(
                Kind=op,
                Ref=r,
                Amount=a,
                Tax=t,
                Status="held",
                Actor=actor,
                Approver="-",
                Posted=0,
                Reversed=0,
            )
            if op == "refund":
                x["Status"] = "reserved"
        elif op in ("payment", "void", "authorize", "send", "reconcile", "reverse"):
            x = get(self.transfers, k)
            status = x["Status"]
            if op == "payment":
                keys = "Kind Ref Amount Tax Status".split()
                if not old:
                    keys += "Actor Approver Posted Reversed".split()
                return row(k, *(x[f] for f in keys))
            if op in ("void", "authorize"):
                expect(status == "held")
                expect((actor == x["Actor"]) == (op == "void"), "forbidden")
                if op == "void":
                    x["Status"] = "void"
                    if x["Kind"] == "refund":
                        self.returns[x["Ref"]]["Status"] = "approved"
                else:
                    x.update(Status="ready", Approver=actor)
            elif op == "reverse":
                expect(status == "settled")
                expect(actor not in (x["Actor"], x["Approver"]), "forbidden")
                expect(period > x["Posted"], "open")
                x.update(Status="reversed", Reversed=period)
                if x["Kind"] == "refund":
                    self.returns[x["Ref"]]["Status"] = "reversed"
            else:
                if status in ("settled", "reversed"):
                    return
                expect(status == "ready")
                self.call(c, "bank", op, ID=k, Kind=x["Kind"], Amount=x["Amount"])
                x.update(Status="settled", Posted=period)
                if x["Kind"] == "refund":
                    self.returns[x["Ref"]]["Status"] = "refunded"
        elif op == "statement":
            new(self.lines, k)
            x = get(self.transfers, r)
            expect(x["Status"] in ("ready", "settled"))
            expect(a > 0, "invalid")
            expect(all(v["Ref"] != r for v in self.lines.values()), "duplicate")
            ok = x["Status"] == "settled" and a == x["Amount"]
            self.lines[k] = dict(
                c,
                Status="matched" if ok else "open",
                Resolver="-",
                Correction=0,
                Period=0,
            )
        elif op in ("line", "match", "correct"):
            v = get(self.lines, k)
            if op == "line":
                return row(
                    k,
                    *(
                        v[f]
                        for f in "Ref Amount Status Actor Resolver Correction Period".split()
                    ),
                )
            expect(v["Status"] == "open")
            expect(actor != v["Actor"], "forbidden")
            x = self.transfers[v["Ref"]]
            expect(x["Status"] == "settled", "waiting")
            if op == "match":
                expect(x["Amount"] == v["Amount"], "disputed")
                v.update(Status="matched", Resolver=actor)
            else:
                expect(a == x["Amount"] and a != v["Amount"], "invalid")
                v.update(
                    Status="corrected", Resolver=actor, Correction=a, Period=period
                )
        elif op == "close":
            expect(day == period, "stale")
            expect(all(v["Status"] != "open" for v in self.lines.values()), "disputed")
            reported = {v["Ref"] for v in self.lines.values()}
            expect(
                all(
                    v["Status"] != "settled" or key in reported
                    for key, v in self.transfers.items()
                ),
                "unmatched",
            )
            self.closed[day] = [
                gross,
                tax,
                cash,
                held,
                sum(x["Amount"] for x in self.corrections.values()),
            ]
        elif op == "amend":
            new(self.corrections, k)
            get(self.closed, day)
            x = get(self.transfers, r)
            expect(x["Posted"] == day)
            expect(actor not in (x["Actor"], x["Approver"]), "forbidden")
            delta = a + sum(
                v["Amount"] for v in self.corrections.values() if v["Ref"] == r
            )
            expect(a and abs(delta) <= x["Amount"], "invalid")
            self.corrections[k] = dict(c, Period=period)
        elif op == "amendment":
            v = get(self.corrections, k)
            return row(k, *(v[f] for f in "Ref Day Amount Actor Period".split()))
        elif op == "book":
            v = get(self.closed, day)
            return row(day, *(v[:4] if old else v))
        else:
            raise Reject("unknown")
