"""Trade credit model derived from frozen offers, commitments and applications."""

from .model import Reject, expect, get, new, row


def rounded(n, d=10000):
    return (2 * n + d) // (2 * d)


class Trade:
    def __init__(self):
        self.now = 1
        self.customers = {}
        self.rates = {}
        self.current = {}
        self.tariffs = {}
        self.deals = {}
        self.pools = {}
        self.offers = {}
        self.sales = {}
        self.invoices = {}
        self.cash = {}
        self.apps = {}
        self.chases = {}
        self.statements = {}

    def buyer(self, k):
        return get(self.customers, k)

    def committed(self):
        return [
            self.offers[v["Ref"]]
            for v in self.sales.values()
            if v["Status"] != "cancelled"
        ]

    def unused(self, k):
        return self.deals[k]["Units"] - sum(
            x["Units"] for x in self.committed() if x["Deal"] == k
        )

    def available(self, k):
        return self.pools[k]["Amount"] - sum(
            x["Discount"] for x in self.committed() if x["Promo"] == k
        )

    def amount(self, k):
        return self.cash[k]["Amount"] - sum(
            v["Cash"] for v in self.apps.values() if v["Key"] == k
        )

    def paid(self, k):
        return tuple(
            sum(v[f] for v in self.apps.values() if v["Ref"] == k)
            for f in ("Units", "Principal", "Cash")
        )

    def totals(self, buyer):
        exposure = sum(v["Base"] for v in self.committed() if v["Ref"] == buyer)
        realized = 0
        ages = [0, 0, 0, 0]
        for k, inv in self.invoices.items():
            if inv["Buyer"] != buyer:
                continue
            _, principal, cash = self.paid(k)
            exposure -= principal
            realized += cash - principal
            ages[sum(self.now - inv["Due"] > d for d in (0, 30, 60))] += (
                inv["Base"] - principal
            )
        return exposure, sum(ages[1:]), realized, ages

    def execute(self, c, call):
        op, k, r, key = c["Op"], c.get("ID"), c.get("Ref"), c.get("Key", "")
        a, u, t, d = [c.get(f, 0) for f in ("Amount", "Units", "Tax", "Day")]
        actor, sku, currency = c.get("Actor"), c.get("SKU"), c.get("Kind")
        if op == "clock":
            expect(self.now < d <= 365000, "stale")
            self.now = d
        elif op == "customer":
            new(self.customers, k)
            expect(a > 0 and 1 <= d <= 90, "invalid")
            self.customers[k] = dict(c, Status="active")
        elif op in ("block", "release", "limit", "account", "age"):
            cust = self.buyer(k)
            total, due, fx, ages = self.totals(k)
            if op == "account":
                return row(
                    k,
                    cust["Kind"],
                    cust["Amount"],
                    cust["Day"],
                    cust["Status"],
                    total,
                    due,
                    fx,
                )
            if op == "age":
                return row(k, *ages)
            if op == "limit":
                expect(a > 0, "invalid")
                expect(a >= total, "exposure")
                cust["Amount"] = a
            else:
                status = "blocked" if op == "block" else "active"
                expect(cust["Status"] != status)
                cust["Status"] = status
        elif op == "rate":
            new(self.rates, k)
            expect(1 <= a <= 50000, "invalid")
            self.rates[k] = a
            self.current[currency] = k
        elif op in ("tariff", "deal", "promotion"):
            index = {
                "tariff": self.tariffs,
                "deal": self.deals,
                "promotion": self.pools,
            }[op]
            new(index, k)
            if op == "deal":
                expect(self.buyer(r)["Status"] == "active", "blocked")
            if op == "promotion":
                expect(0 < t < 10000 and a > 0, "invalid")
            else:
                expect(0 < u <= 10000 and 0 < a <= 100000, "invalid")
            expect(d >= self.now, "invalid")
            index[k] = dict(c, Active=True)
        elif op == "retire":
            price = get(self.tariffs, k)
            expect(price["Active"])
            price["Active"] = False
        elif op == "pool":
            promo = get(self.pools, k)
            return row(
                k,
                promo["SKU"],
                promo["Kind"],
                promo["Amount"],
                promo["Tax"],
                self.available(k),
                promo["Day"],
            )
        elif op == "quota":
            deal = get(self.deals, k)
            return row(
                k,
                deal["Ref"],
                deal["SKU"],
                deal["Amount"],
                deal["Units"],
                self.unused(k),
                deal["Day"],
            )
        elif op == "quote":
            new(self.offers, k)
            cust = self.buyer(r)
            expect(cust["Status"] == "active", "blocked")
            expect(1 <= u <= 10000 and 0 <= t <= 10000 and d >= self.now, "invalid")
            currency = cust["Kind"]
            expect(currency in self.current, "unpriced")
            fx = self.current[currency]
            bids = [
                (v["Amount"], i)
                for i, v in self.tariffs.items()
                if v["Active"]
                and v["SKU"] == sku
                and v["Kind"] == currency
                and v["Units"] <= u
                and v["Day"] >= d
            ]
            expect(bids, "unpriced")
            price, tariff = min(bids)
            price, deal = min(
                [(price, "-")]
                + [
                    (v["Amount"], i)
                    for i, v in self.deals.items()
                    if v["Ref"] == r
                    and v["SKU"] == sku
                    and v["Day"] >= d
                    and self.unused(i) >= u
                    and v["Amount"] < price
                ]
            )
            listed = u * price
            disc = 0
            if key:
                promo = get(self.pools, key)
                expect(
                    promo["SKU"] == sku
                    and promo["Kind"] == currency
                    and promo["Day"] >= d,
                    "mismatch",
                )
                disc = min(self.available(key), rounded(listed * promo["Tax"]))
            tax = rounded((listed - disc) * t)
            gross = listed - disc + tax
            base = rounded(gross * self.rates[fx])
            expect(gross * base > 0, "dust")
            self.offers[k] = dict(
                c,
                Tariff=tariff,
                Deal=deal,
                Promo=key or "-",
                List=listed,
                Discount=disc,
                Tax=tax,
                Gross=gross,
                Rate=fx,
                Base=base,
                Status="open",
            )
        elif op in ("offer", "abandon"):
            o = get(self.offers, k)
            if op == "offer":
                names = "Ref SKU Site Units Tariff Deal Promo List Discount Tax Gross".split()
                if c.get("Version") != 1:
                    names += "Rate Base Day Status".split()
                return row(k, *(o[f] for f in names))
            expect(o["Status"] == "open")
            o["Status"] = "withdrawn"
        elif op == "sale":
            new(self.sales, k)
            o = get(self.offers, r)
            expect(o["Status"] == "open")
            expect(self.now <= o["Day"], "expired")
            cust = self.buyer(o["Ref"])
            expect(cust["Status"] == "active", "blocked")
            total, due, _, _ = self.totals(o["Ref"])
            expect(not due, "overdue")
            expect(o["Deal"] == "-" or self.unused(o["Deal"]) >= o["Units"], "quota")
            expect(
                o["Promo"] == "-" or self.available(o["Promo"]) >= o["Discount"],
                "budget",
            )
            expect(total + o["Base"] <= cust["Amount"], "credit")
            o["Status"] = "won"
            self.sales[k] = dict(
                c, Status="committed", Picker="-", Shipped=0, Delivered=0, Invoice="-"
            )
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
            sale = get(self.sales, k)
            status = sale["Status"]
            if op == "progress":
                return row(
                    k,
                    *(
                        sale[f]
                        for f in "Ref Actor Status Picker Shipped Delivered Invoice".split()
                    ),
                )
            if op in ("recall", "pick"):
                expect(status == "reserved")
                expect(sale["Actor"] != actor, "forbidden")
                if op == "pick":
                    sale.update(Status="picking", Picker=actor)
                else:
                    sale.update(Status="recalling")
                return
            o = self.offers[sale["Ref"]]
            source, end, service, verb, fields = {
                "allocate": (
                    "committed",
                    "reserved",
                    "warehouse",
                    "reserve",
                    "Site SKU Units",
                ),
                "cancel": ("recalling", "cancelled", "warehouse", "cancel", ""),
                "ship": ("picking", "shipped", "warehouse", "dispatch", ""),
                "route": ("shipped", "moving", "carrier", "book", "Ref Site Units"),
                "prove": ("moving", "delivered", "carrier", "track", ""),
                "export": (
                    "delivered",
                    "exported",
                    "merchant",
                    "order",
                    "SKU Units Tax",
                ),
            }[op]
            if end == status:
                return
            expect(status == source)
            request = {f: o[f] for f in fields.split()}
            if op == "export":
                request["Amount"] = o["Gross"]
            try:
                call(c, service, verb, ID="S~" + k, **request)
            except Reject as e:
                if str(e) != {
                    "allocate": "duplicate",
                    "export": "duplicate",
                    "cancel": "conflict",
                    "ship": "conflict",
                }.get(op):
                    raise
            sale["Status"] = end
            if op == "ship":
                sale["Shipped"] = self.now
            if op == "prove":
                sale["Delivered"] = self.now
        elif op == "bill":
            new(self.invoices, k)
            sale = get(self.sales, r)
            expect(sale["Status"] == "exported")
            expect(sale["Invoice"] == "-", "duplicate")
            expect(actor not in (sale["Actor"], sale["Picker"]), "forbidden")
            o = self.offers[sale["Ref"]]
            b = o["Ref"]
            self.invoices[k] = dict(
                c,
                Buyer=b,
                Gross=o["Gross"],
                Base=o["Base"],
                Due=self.now + self.buyer(b)["Day"],
            )
            sale["Invoice"] = k
        elif op == "receivable":
            v = get(self.invoices, k)
            paid = self.paid(k)
            return row(
                k,
                v["Ref"],
                v["Buyer"],
                v["Gross"],
                v["Base"],
                v["Due"],
                *paid,
                "paid" if paid[0] == v["Gross"] else "open",
            )
        elif op == "deposit":
            new(self.cash, k)
            self.buyer(r)
            expect(a > 0, "invalid")
            self.cash[k] = c.copy()
        elif op == "receipt":
            v = get(self.cash, k)
            return row(k, v["Ref"], v["Actor"], v["Amount"], self.amount(k))
        elif op == "apply":
            new(self.apps, k)
            inv = get(self.invoices, r)
            foreign, principal, _ = self.paid(r)
            expect(foreign < inv["Gross"])
            deposit = get(self.cash, key)
            expect(inv["Buyer"] == deposit["Ref"], "mismatch")
            expect(actor != deposit["Actor"], "forbidden")
            expect(0 < u <= min(10**9, inv["Gross"] - foreign), "invalid")
            fx = self.current[self.buyer(inv["Buyer"])["Kind"]]
            used = rounded(u * self.rates[fx])
            share = rounded((foreign + u) * inv["Base"], inv["Gross"]) - principal
            expect(used > 0 and share > 0, "dust")
            expect(used <= self.amount(key), "funds")
            self.apps[k] = dict(c, Principal=share, Cash=used, Rate=fx)
        elif op == "allocation":
            v = get(self.apps, k)
            return row(
                k, *(v[f] for f in "Ref Key Units Principal Cash Rate Actor".split())
            )
        elif op == "chase":
            new(self.chases, k)
            inv = get(self.invoices, r)
            foreign, paid, _ = self.paid(r)
            expect(inv["Due"] < self.now and foreign < inv["Gross"], "notdue")
            expect(d > self.now, "invalid")
            expect(
                not any(
                    v["Ref"] == r and v["Status"] == "promised"
                    for v in self.chases.values()
                ),
                "duplicate",
            )
            self.chases[k] = dict(c, Promised=inv["Base"] - paid, Status="promised")
        elif op in ("review", "collection"):
            v = get(self.chases, k)
            if op == "collection":
                return row(
                    k, v["Ref"], v["Day"], v["Promised"], v["Actor"], v["Status"]
                )
            expect(v["Status"] == "promised")
            inv = self.invoices[v["Ref"]]
            if self.paid(v["Ref"])[0] == inv["Gross"]:
                v["Status"] = "resolved"
            else:
                expect(self.now > v["Day"], "early")
                v["Status"] = "broken"
                self.customers[inv["Buyer"]]["Status"] = "blocked"
        elif op == "statement":
            new(self.statements, k)
            self.buyer(r)
            self.statements[k] = row(
                k,
                r,
                self.now,
                *self.totals(r)[:3],
                sum(self.amount(i) for i, v in self.cash.items() if v["Ref"] == r),
            )
        elif op == "history":
            return get(self.statements, k)
        else:
            raise Reject("unknown")
