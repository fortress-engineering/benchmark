"""Asset custody and hire oracle. Recompute all liabilities on demand."""

from .model import expect, new, get, row, Reject


class Rental:
    def __init__(self):
        self.now = 1
        self.classes, self.assets, self.books, self.rates = {}, {}, {}, {}
        self.customers, self.cash, self.orders, self.paid, self.jobs = (
            {},
            {},
            {},
            {},
            {},
        )

    def value(self, x, day):
        expect("start" in x)
        expect(x["start"] <= day <= self.now, "invalid")
        policy = self.classes[x["Ref"]]
        cost = policy["Amount"]
        gone = x.get("end", self.now + 1) <= day
        duration = min(x.get("end", day), day) - x["start"]
        accrued = (
            (cost - policy.get("Tax", 0))
            * min(duration, policy["Units"])
            // policy["Units"]
        )
        price = x.get("price", 0) if gone else 0
        return (
            cost,
            accrued,
            cost - accrued,
            price,
            price - cost + accrued if gone else 0,
        )

    def invoices(self, t):
        hire = t["held"]
        rate = self.rates[t["Key"]]
        late = 2 * rate["Amount"] * max(0, t["back"] - t["end"])
        extra = rate["Tax"] * max(
            0, t["used"] - rate.get("Units", 0) * (1 + t["end"] - t["Day"])
        )
        total = hire + late + extra + t["damage"]
        paid = sum(p["Amount"] for p in self.paid.values() if p["Ref"] == t["ID"])
        return hire, late, extra, t["damage"], total, hire, paid, total - hire - paid

    def wallet(self, k):
        amount = sum(p for who, p in self.cash.values() if who == k)
        held = debt = 0
        for t in self.orders.values():
            if t["Actor"] != k:
                continue
            if t["state"] == "assessed":
                amount -= t["held"]
                debt += self.invoices(t)[-1]
            elif t["state"] != "cancelled":
                held += t["held"]
        return amount, held, amount - held, debt

    def conflict(self, x, start, end, skip=None):
        return any(
            t is not skip
            and t["Ref"] == x["ID"]
            and t["state"] == "reserved"
            and start <= t["end"]
            and t["Day"] <= end
            for t in self.orders.values()
        )

    def safe(self, x, end):
        return x["inspection"] + self.classes[x["Ref"]]["Day"] >= end

    def execute(self, c, call):
        op, k, r, key, actor, site, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor Site Kind".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def state(records, i, s):
            v = get(records, i)
            expect(v["state"] == s)
            return v

        def transact(svc, action, prefix="L~", **args):
            try:
                call(c, svc, action, ID=prefix + k, **args)
            except Reject as e:
                if str(e) != ("conflict" if action == "dispatch" else "duplicate"):
                    raise

        def solvent(buyer):
            parts = call(c, "sales", "account", ID=buyer)[buyer].split(":")
            expect(parts[3] == "active" and int(parts[5]) == 0, "credit")

        def secure(x, start, end, customer, price, skip=None):
            expect(self.safe(x, end), "inspection")
            expect(not self.conflict(x, start, end, skip), "busy")
            expect(customer["Day"] >= end, "insurance")
            _, _, free, due = self.wallet(customer["ID"])
            expect(not due, "debt")
            expect(free >= price, "funds")

        if op == "advance":
            expect(self.now < day <= 365000, "stale")
            self.now = day
        elif op == "class":
            new(self.classes, k)
            expect(1 <= u <= 36500 and 1 <= day <= 3650 and 0 <= tax < n, "invalid")
            self.classes[k] = c
        elif op == "acquire":
            new(self.assets, k)
            get(self.classes, r)
            self.assets[k] = dict(c, state="requested", meter=0)
        elif op == "reserve":
            x = get(self.assets, k)
            if x["state"] == "held":
                return
            expect(x["state"] == "requested")
            transact(
                "warehouse",
                "reserve",
                Site=x["Site"],
                SKU=self.classes[x["Ref"]]["SKU"],
                Units=1,
            )
            x["state"] = "held"
        elif op == "commission":
            x = get(self.assets, k)
            if x["state"] == "available":
                return
            expect(x["state"] == "held")
            transact("warehouse", "dispatch")
            x.update(state="available", start=self.now, inspection=self.now)
        elif op == "value":
            return row(k, *self.value(get(self.assets, k), day))
        elif op == "retire":
            x = get(self.assets, k)
            expect(x["state"] in ("available", "damaged"))
            expect(actor != x["Actor"], "forbidden")
            expect(not self.conflict(x, 1, 365000), "busy")
            expect(n >= 0, "invalid")
            x.update(state="disposed", price=n, end=self.now)
        elif op == "asset":
            x = get(self.assets, k)
            more = (
                ()
                if c.get("Version") == 1
                else (x.get("inspection", 0), x["meter"], x.get("end", 0))
            )
            return row(
                k, x["Ref"], x["Site"], x["Actor"], x["state"], x.get("start", 0), *more
            )
        elif op == "snapshot":
            new(self.books, k)
            current, retired = [], []
            for x in self.assets.values():
                if x["Site"] == site and "start" in x:
                    (retired if "end" in x else current).append(self.value(x, self.now))
            cost, accrued, book, _, _ = map(sum, zip((0,) * 5, *current))
            self.books[k] = (
                site,
                self.now,
                len(current),
                cost,
                accrued,
                book,
                sum(v[-1] for v in retired),
            )
        elif op == "capital":
            return row(k, *get(self.books, k))
        elif op == "rate":
            new(self.rates, k)
            get(self.classes, r)
            expect(0 < n <= 100000 and 0 <= u <= 10000 and 0 < tax <= 10000, "invalid")
            self.rates[k] = c
        elif op == "renter":
            new(self.customers, k)
            expect(all(t["Ref"] != r for t in self.customers.values()), "duplicate")
            expect(0 < n <= 10**10 and self.now <= day <= 365000, "invalid")
            solvent(r)
            self.customers[k] = dict(c)
        elif op == "insure":
            v = get(self.customers, k)
            expect(v["Day"] < day <= 365000, "invalid")
            v["Day"] = day
        elif op in ("deposit", "withdraw"):
            new(self.cash, k)
            v = get(self.customers, r)
            expect(0 < n <= 10**10, "invalid")
            balance, _, free, _ = self.wallet(r)
            if op == "deposit":
                expect(balance + n <= v["Amount"], "limit")
            else:
                expect(free >= n, "funds")
            self.cash[k] = (r, n if op == "deposit" else -n)
        elif op == "wallet":
            v = get(self.customers, k)
            return row(k, v["Ref"], v["Day"], v["Amount"], *self.wallet(k))
        elif op == "find":
            rate = get(self.rates, r)
            end = day + u - 1
            expect(self.now <= day and 1 <= u <= 365 and end <= 365000, "invalid")
            options = [
                (x["meter"], x["start"], i)
                for i, x in self.assets.items()
                if x["state"] == "available"
                and x["Site"] == site
                and x["Ref"] == rate["Ref"]
                and self.safe(x, end)
                and not self.conflict(x, day, end)
            ]
            expect(options, "empty")
            meter, _, serial = min(options)
            return row(r, serial, meter, end, u * rate["Amount"])
        elif op == "book":
            new(self.orders, k)
            x = get(self.assets, r)
            rate = get(self.rates, key)
            v = get(self.customers, actor)
            end = day + u - 1
            expect(day >= self.now and 1 <= u <= 365 and end <= 365000, "invalid")
            expect(x["state"] == "available")
            expect(rate["Ref"] == x["Ref"], "mismatch")
            price = u * rate["Amount"]
            secure(x, day, end, v, price)
            self.orders[k] = dict(c, state="reserved", end=end, held=price)
        elif op == "extend":
            t = get(self.orders, k)
            expect(t["state"] in ("reserved", "out"))
            expect(self.now <= t["end"], "late")
            end = t["end"] + u
            expect(u > 0 and end - t["Day"] < 365 and end <= 365000, "invalid")
            price = self.rates[t["Key"]]["Amount"] * u
            secure(
                self.assets[t["Ref"]],
                t["Day"],
                end,
                self.customers[t["Actor"]],
                price,
                t,
            )
            t.update(held=t["held"] + price, end=end)
        elif op == "cancel":
            t = state(self.orders, k, "reserved")
            expect(t["Actor"] == actor, "forbidden")
            t["state"] = "cancelled"
        elif op == "pickup":
            t = state(self.orders, k, "reserved")
            expect(t["Actor"] == actor, "forbidden")
            expect(t["Day"] <= self.now <= t["end"], "window")
            x = self.assets[t["Ref"]]
            expect(x["state"] == "available", "busy")
            expect(self.safe(x, t["end"]), "inspection")
            expect(not self.wallet(actor)[-1], "debt")
            solvent(self.customers[actor]["Ref"])
            x["state"] = "out"
            t.update(state="out", meter=x["meter"], picked=self.now)
        elif op == "booking":
            t = get(self.orders, k)
            return row(
                k,
                t["Ref"],
                t["Key"],
                t["Actor"],
                t["Day"],
                t["end"],
                t["held"],
                t["state"],
                t.get("picked", 0),
                t.get("back", 0),
            )
        elif op == "calendar":
            get(self.assets, k)
            return {
                i: row(i, v["Day"], v["end"], v["state"])[i]
                for i, v in self.orders.items()
                if v["Ref"] == k and v["state"] in ("reserved", "out")
            }
        elif op == "return":
            t = state(self.orders, k, "out")
            x = self.assets[t["Ref"]]
            expect(actor == x["Actor"], "forbidden")
            expect(t["meter"] <= u <= t["meter"] + 10**6, "invalid")
            t.update(state="returned", used=u - t["meter"], back=self.now)
            x.update(state="awaiting", meter=u)
        elif op == "assess":
            t = state(self.orders, k, "returned")
            x = self.assets[t["Ref"]]
            expect(actor not in (t["Actor"], x["Actor"]), "forbidden")
            expect(
                (kind == "clear" and n == 0)
                or (kind == "damage" and 0 < n <= self.classes[x["Ref"]]["Amount"]),
                "invalid",
            )
            t.update(state="assessed", damage=n)
            if kind == "clear":
                x.update(state="available", inspection=self.now)
            else:
                x["state"] = "damaged"
        elif op == "invoice":
            values = self.invoices(state(self.orders, k, "assessed"))
            return row(k, *(values[:6] if c.get("Version") == 1 else values))
        elif op == "pay":
            new(self.paid, k)
            t = state(self.orders, r, "assessed")
            expect(actor == t["Actor"], "forbidden")
            expect(0 < n <= self.invoices(t)[-1], "invalid")
            self.paid[k] = c
        elif op == "settle":
            t = state(self.orders, k, "assessed")
            if t.get("paid"):
                return
            bill = self.invoices(t)
            expect(not bill[-1], "balance")
            transact("merchant", "fund", Amount=bill[4])
            t["paid"] = True
        elif op == "lien":
            get(self.customers, k)
            result = {}
            for i, t in self.orders.items():
                if t["Actor"] == k and t["state"] == "assessed":
                    owe = self.invoices(t)[-1]
                    if owe:
                        result.update(row(i, owe, self.now - t["back"]))
            return result
        elif op == "inspect":
            x = state(self.assets, k, "available")
            expect(x["Actor"] != actor, "forbidden")
            expect(kind in ("fail", "clear"), "invalid")
            if kind == "fail":
                x["state"] = "damaged"
            else:
                x["inspection"] = self.now
        elif op == "work":
            new(self.jobs, k)
            x = state(self.assets, r, "damaged")
            expect(x["Actor"] != actor, "forbidden")
            expect(u > 0 and n > 0, "invalid")
            self.jobs[k] = dict(c, state="planned")
            x["state"] = "repairing"
        elif op == "secure":
            j = get(self.jobs, k)
            if j["state"] == "held":
                return
            expect(j["state"] == "planned")
            transact(
                "warehouse",
                "reserve",
                "L~P~",
                Site=self.assets[j["Ref"]]["Site"],
                SKU=j["SKU"],
                Units=j["Units"],
            )
            j["state"] = "held"
        elif op == "install":
            j = get(self.jobs, k)
            if j["state"] == "fitted":
                return
            expect(j["state"] == "held")
            expect(actor == j["Actor"], "forbidden")
            transact("warehouse", "dispatch", "L~P~")
            j["state"] = "fitted"
        elif op == "certify":
            j = state(self.jobs, k, "fitted")
            x = self.assets[j["Ref"]]
            expect(actor not in (x["Actor"], j["Actor"]), "forbidden")
            expect(kind in ("pass", "fail"), "invalid")
            j.update(state="certified" if kind == "pass" else "failed", inspector=actor)
            if kind == "pass":
                x.update(state="available", inspection=self.now)
            else:
                x["state"] = "damaged"
        elif op == "maintenance":
            j = get(self.jobs, k)
            return row(
                k,
                j["Ref"],
                j["SKU"],
                j["Units"],
                j["Amount"],
                j["Actor"],
                j["state"],
                j.get("inspector", "-"),
            )
        elif op == "performance":
            dep = self.value(get(self.assets, k), self.now)[1]
            expenses = sum(
                j["Amount"]
                for j in self.jobs.values()
                if j["Ref"] == k and "inspector" in j
            )
            billed = collected = sent = 0
            for t in self.orders.values():
                if t["Ref"] == k and t["state"] == "assessed":
                    bill = self.invoices(t)
                    billed += bill[4]
                    collected += bill[4] - bill[-1]
                    if t.get("paid"):
                        sent += bill[4]
            return row(
                k, billed, collected, sent, expenses, dep, billed - expenses - dep
            )
        else:
            raise Reject("unknown")
