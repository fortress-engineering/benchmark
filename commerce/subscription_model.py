"""Independent tariff calculations from metered facts."""

from .model import get, expect, new, row, Reject


class Billing:
    def __init__(self):
        self.today = 1
        self.catalog, self.band, self.orders, self.events, self.adj = {}, {}, {}, {}, {}
        self.bill, self.cash, self.alloc, self.review, self.book = {}, {}, {}, {}, {}

    def tariff(self, k, u):
        p = get(self.catalog, k)
        used = min(u, p.get("Units", 0))
        excess = u - used
        last = variable = 0
        for rate in self.band.values():
            if rate["Ref"] != k:
                continue
            upper = rate["Units"]
            variable += max(0, min(upper, excess) - last) * rate["Amount"]
            last = upper
        expect(excess <= last, "ceiling")
        flat = p["Amount"]
        tax = (flat + variable) * p.get("Tax", 0) // 10000
        return flat, used, excess, variable, tax, flat + variable + tax

    def corrected(self, i):
        return self.events[i]["Units"] + sum(
            c["Units"] for c in self.adj.values() if c["Ref"] == i
        )

    def units(self, contract, cycle, day=365000):
        return sum(
            self.corrected(i)
            for i, x in self.events.items()
            if x["Ref"] == contract and x["cycle"] == cycle and x["Day"] <= day
        )

    def usage(self, t):
        return self.units(t["ID"], t["cycle"])

    def start(self, t):
        plan = t.get("next", t["Key"])
        end = self.today + self.catalog[plan]["Day"] - 1
        expect(end < 365000, "horizon")
        t.update(
            state="active",
            cycle=t.get("cycle", 0) + 1,
            start=self.today,
            end=end,
            Key=plan,
        )
        t.pop("next", None)

    def totals(self, i):
        b = self.bill[i]
        paid = sum(x["Amount"] for x in self.alloc.values() if x["Ref"] == i)
        credit = self.review.get(b.get("review"), {}).get("credit", 0)
        return paid, credit, b["total"] - paid - credit

    def applied(self, k):
        return sum(x["Amount"] for x in self.alloc.values() if x["Key"] == k)

    def execute(self, c, call):
        op, k, r, key, a, sku = [
            c.get(f, "") for f in "Op ID Ref Key Actor SKU".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def state(records, i, s):
            v = get(records, i)
            expect(v["state"] == s)
            return v

        def device(i):
            fields = call(c, "service", "device", ID=i)[i].split(":")
            return fields[0], fields[2], fields[5]

        def cap(t, u):
            expect(u <= 10**7, "ceiling")
            self.tariff(t["Key"], u)

        if op == "advance":
            expect(self.today < day <= 365000, "stale")
            self.today = day
        elif op == "plan":
            new(self.catalog, k)
            expect(
                2 <= day <= 90 and n > 0 and 0 <= u <= 100000 and 0 <= tax <= 10000,
                "invalid",
            )
            self.catalog[k] = dict(c, state="active")
        elif op == "band":
            new(self.band, k)
            state(self.catalog, r, "active")
            prev = [x["Units"] for x in self.band.values() if x["Ref"] == r]
            expect(max(prev, default=0) < u <= 10**7 and 0 < n <= 10000, "invalid")
            expect(len(prev) < 12, "limit")
            self.band[k] = c
        elif op == "seal":
            t = state(self.catalog, k, "active")
            expect(any(x["Ref"] == k for x in self.band.values()), "empty")
            t["state"] = "sealed"
        elif op == "withdraw":
            state(self.catalog, k, "sealed")["state"] = "retired"
        elif op == "price":
            expect(get(self.catalog, k)["state"] != "active")
            expect(0 <= u <= 10**7, "invalid")
            return row(k, *self.tariff(k, u))
        elif op == "apply":
            new(self.orders, k)
            state(self.catalog, key, "sealed")
            order, owner, status = device(r)
            expect(a == owner, "forbidden")
            expect(status == "active", "inactive")
            expect(
                all(
                    x["Ref"] != r or x["state"] in ("cancelled", "ended")
                    for x in self.orders.values()
                ),
                "duplicate",
            )
            self.orders[k] = dict(c, state="pending", order=order)
        elif op == "activate":
            t = state(self.orders, k, "pending")
            order = t["order"]
            terms = call(c, "merchant", "entitlement", ID=order)[order].split(":")
            expect(terms[0] == self.catalog[t["Key"]]["SKU"], "mismatch")
            expect(int(terms[2]) > 0, "ineligible")
            self.start(t)
        elif op == "cancel":
            t = state(self.orders, k, "pending")
            expect(t["Actor"] == a, "forbidden")
            t["state"] = "cancelled"
        elif op == "change":
            t = state(self.orders, k, "active")
            expect(t["Actor"] == a, "forbidden")
            plan = state(self.catalog, r, "sealed")
            expect(
                t["Key"] != r and plan["SKU"] == self.catalog[t["Key"]]["SKU"],
                "mismatch",
            )
            t["next"] = r
        elif op == "stop":
            t = get(self.orders, k)
            expect(t["state"] in ("active", "paused"))
            expect(t["Actor"] == a, "forbidden")
            t["stop"] = 1
        elif op == "contract":
            t = get(self.orders, k)
            extra = (
                () if c.get("Version") == 1 else (t.get("start", 0), t.get("end", 0))
            )
            return row(
                k,
                t["Ref"],
                t["order"],
                t["Actor"],
                t["state"],
                t["Key"],
                t.get("next", "-"),
                t.get("stop", 0),
                t.get("cycle", 0),
                *extra,
            )
        elif op == "event":
            if k in self.events:
                prev = self.events[k]
                expect((r, day, u) == (prev["Ref"], prev["Day"], prev["Units"]))
                return
            t = state(self.orders, r, "active")
            expect(t["start"] <= day <= min(self.today, t["end"]), "window")
            expect(u > 0, "invalid")
            cap(t, self.usage(t) + u)
            self.events[k] = dict(c, cycle=t["cycle"])
        elif op == "adjust":
            new(self.adj, k)
            x = get(self.events, r)
            t = state(self.orders, x["Ref"], "active")
            expect(x["cycle"] == t["cycle"])
            expect(t["Actor"] != a, "forbidden")
            expect(u and self.corrected(r) + u >= 0, "invalid")
            cap(t, self.usage(t) + u)
            self.adj[k] = c
        elif op == "reading":
            x = get(self.events, k)
            return row(k, x["Ref"], x["cycle"], x["Day"], x["Units"], self.corrected(k))
        elif op == "estimate":
            t = get(self.orders, k)
            expect("cycle" in t)
            return row(k, *self.tariff(t["Key"], self.usage(t)))
        elif op == "bill":
            new(self.bill, k)
            t = state(self.orders, r, "active")
            expect(self.today > t["end"], "early")
            qty = self.usage(t)
            self.bill[k] = dict(
                t,
                state="open",
                due=self.today + 7,
                units=qty,
                total=self.tariff(t["Key"], qty)[-1],
            )
            t.update(last=k, state="ended" if t.get("stop") else "paused")
        elif op == "renew":
            t = state(self.orders, k, "paused")
            expect(not t.get("stop"))
            expect(self.bill[t["last"]]["state"] == "settled", "balance")
            _, owner, status = device(t["Ref"])
            expect(status == "active" and owner == t["Actor"], "ineligible")
            self.start(t)
        elif op == "terminate":
            t = state(self.orders, k, "paused")
            expect(t.get("stop"))
            t["state"] = "ended"
        elif op == "invoice":
            b = get(self.bill, k)
            extra = () if c.get("Version") == 1 else (*self.totals(k), b["state"])
            return row(
                k,
                b["ID"],
                b["cycle"],
                b["start"],
                b["end"],
                b["units"],
                b["total"],
                b["due"],
                *extra,
            )
        elif op == "deposit":
            new(self.cash, k)
            expect(0 < n <= 2 * 10**11, "invalid")
            self.cash[k] = c
        elif op == "pay":
            new(self.alloc, k)
            b = state(self.bill, r, "open")
            d = get(self.cash, key)
            expect(b["Actor"] == d["Actor"], "mismatch")
            expect(0 < n <= self.totals(r)[2], "invalid")
            expect(n <= d["Amount"] - self.applied(key), "funds")
            self.alloc[k] = c
            if not self.totals(r)[2]:
                b["state"] = "settled"
        elif op == "wallet":
            deposits = [i for i, d in self.cash.items() if d["Actor"] == a]
            funds = sum(self.cash[i]["Amount"] for i in deposits)
            applied = sum(self.applied(i) for i in deposits)
            owed = [
                (self.totals(i)[2], b["due"])
                for i, b in self.bill.items()
                if b["Actor"] == a
            ]
            return row(
                a,
                funds,
                applied,
                funds - applied,
                sum(x for x, _ in owed),
                sum(x for x, d in owed if self.today > d),
            )
        elif op == "dispute":
            new(self.review, k)
            b = state(self.bill, r, "open")
            expect(a == b["Actor"], "forbidden")
            expect(self.today <= b["due"], "late")
            expect("review" not in b, "duplicate")
            expect(0 < n <= self.totals(r)[2], "invalid")
            b.update(state="disputed", review=k)
            self.review[k] = dict(c, state="pending")
        elif op == "resolve":
            v = state(self.review, k, "pending")
            expect(v["Actor"] != a, "forbidden")
            expect(0 <= n <= v["Amount"], "invalid")
            v.update(credit=n, resolver=a, state="resolved")
            self.bill[v["Ref"]]["state"] = (
                "open" if self.totals(v["Ref"])[2] else "settled"
            )
        elif op == "decision":
            v = get(self.review, k)
            return row(
                k,
                v["Ref"],
                v["Actor"],
                v["Amount"],
                v["state"],
                v.get("credit", 0),
                v.get("resolver", "-"),
            )
        elif op == "earned":
            b = get(self.bill, k)
            expect(1 <= day <= self.today, "invalid")
            end = b["end"]
            flat, _, _, variable, _, _ = self.tariff(
                b["Key"], self.units(b["ID"], b["cycle"], day)
            )
            flat = (
                flat * max(0, min(day, end) - b["start"] + 1) // (end - b["start"] + 1)
            )
            credit = self.totals(k)[1] if day >= end else 0
            sales_tax = self.tariff(b["Key"], b["units"])[4] if day >= end else 0
            return row(k, flat, variable, sales_tax, credit, flat + variable - credit)
        elif op == "export":
            b = state(self.bill, k, "settled")
            if b.get("sent"):
                return
            paid = self.totals(k)[0]
            if paid:
                try:
                    call(c, "merchant", "fund", ID="U~" + k, Amount=paid)
                except Reject as e:
                    if str(e) != "duplicate":
                        raise
            b["sent"] = True
        elif op == "sealbook":
            new(self.book, k)
            ids = [i for i, b in self.bill.items() if b["Actor"] == a]
            paid, credit, owed = map(
                sum, zip((0, 0, 0), *(self.totals(i) for i in ids))
            )
            sent = sum(self.totals(i)[0] for i in ids if self.bill[i].get("sent"))
            self.book[k] = (
                a,
                self.today,
                len(ids),
                sum(self.bill[i]["total"] for i in ids),
                credit,
                paid,
                paid - sent,
                sent,
                owed,
            )
        elif op == "report":
            values = get(self.book, k)
            return row(k, *(values[:6] if c.get("Version") == 1 else values))
        else:
            raise Reject("unknown")
