"""Repair specification. Derive usage from completed visits and payments."""

from .model import Reject, expect, get, new, row


class Depot:
    def __init__(self):
        self.today = 1
        self.policy, self.device, self.recall, self.ticket = {}, {}, {}, {}
        self.part, self.shift, self.paid, self.claim, self.reports = {}, {}, {}, {}, {}

    def visits(self, d):
        return [t for t in self.ticket.values() if t["Ref"] == d]

    def enrolled(self, r):
        return sum(d["Ref"] == r for d in self.device.values())

    def current(self, d):
        return next(
            (
                t["ID"]
                for t in self.visits(d)
                if t["state"] not in ("cancelled", "closed")
            ),
            "-",
        )

    def usage(self, d):
        visits = [t for t in self.visits(d) if "done" in t and not t.get("Key")]
        return len(visits), self.policy[self.device[d]["Key"]]["Amount"] - sum(
            t["terms"][1] for t in visits
        )

    def parts(self, k):
        return [p for p in self.part.values() if p["Ref"] == k]

    def estimate(self, t):
        if "terms" in t:
            return t["terms"]
        total = t["labor"] + sum(
            p["Units"] * p["Amount"]
            for p in self.parts(t["ID"])
            if p["state"] != "withdrawn"
        )
        d = t["Ref"]
        excess = self.policy[self.device[d]["Key"]].get("Tax", 0)
        benefit = (
            total
            if t.get("Key")
            else min(max(total - excess, 0), self.usage(d)[1])
            if t["covered"]
            else 0
        )
        return total, benefit, total - benefit

    def invoice(self, t):
        gross, benefit, due = t["terms"]
        paid = sum(p["Amount"] for p in self.paid.values() if p["Ref"] == t["ID"])
        a = self.claim.get(t.get("claim"), {})
        settled = a.get("state") == "settled"
        recovered = a["approved"] if settled else 0
        return (
            gross,
            benefit,
            paid,
            due - paid,
            recovered,
            benefit - recovered if settled else 0,
        )

    def free(self, shift):
        return shift["Units"] - sum(
            t.get("visit") == shift["ID"] for t in self.ticket.values()
        )

    def execute(self, c, call):
        op, k, r, key, a, sku, site, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor SKU Site Kind".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def customer(order):
            return call(c, "merchant", "entitlement", ID=order)[order].split(":")

        def authorize(records, target, state):
            x = get(records, target)
            expect(x["state"] == state)
            return x

        if op == "advance":
            expect(self.today < day, "stale")
            expect(day <= 365000, "invalid")
            self.today = day
        elif op == "policy":
            new(self.policy, k)
            expect(0 <= tax < n and u > 0 and 0 < day <= 3650, "invalid")
            self.policy[k] = dict(c, state="active")
        elif op == "retire":
            authorize(self.policy, k, "active")["state"] = "retired"
        elif op == "enroll":
            new(self.device, k)
            p = authorize(self.policy, key, "active")
            item, _, remaining, *_ = customer(r)
            expect(item == p["SKU"], "mismatch")
            expect(self.enrolled(r) < int(remaining), "shortage")
            self.device[k] = dict(
                c, state="active", start=self.today, end=self.today + p["Day"]
            )
        elif op in ("transfer", "retiredevice"):
            d = authorize(self.device, k, "active")
            expect(d["Actor"] == a, "forbidden")
            if op == "transfer":
                expect(r != a, "invalid")
            expect(self.current(k) == "-", "busy")
            if op == "transfer":
                d["Actor"] = r
            else:
                d["state"] = "retired"
        elif op == "device":
            d = get(self.device, k)
            return row(
                k,
                d["Ref"],
                d["Key"],
                d["Actor"],
                d["start"],
                d["end"],
                d["state"],
                *self.usage(k),
                self.current(k),
            )
        elif op == "recall":
            new(self.recall, k)
            expect(self.today <= day <= 365000, "invalid")
            self.recall[k] = dict(c, state="active")
        elif op == "lift":
            authorize(self.recall, k, "active")["state"] = "lifted"
        elif op == "bulletin":
            b = get(self.recall, k)
            return row(
                k,
                b["SKU"],
                b["Site"],
                b["Day"],
                b["state"],
                sum(t.get("Key") == k and "done" in t for t in self.ticket.values()),
            )
        elif op == "ticket":
            new(self.ticket, k)
            d = authorize(self.device, r, "active")
            expect(d["Actor"] == a, "forbidden")
            expect(self.current(r) == "-", "busy")
            p = self.policy[d["Key"]]
            if key:
                b = get(self.recall, key)
                expect(b["state"] == "active" and self.today <= b["Day"], "expired")
                expect(b["SKU"] == p["SKU"] and b["Site"] == site, "mismatch")
                expect(
                    not any(
                        t.get("Key") == key and "done" in t for t in self.visits(r)
                    ),
                    "duplicate",
                )
            expect(self.enrolled(d["Ref"]) <= int(customer(d["Ref"])[2]), "review")
            covered = bool(key) or (
                self.today <= d["end"] and self.usage(r)[0] < p["Units"]
            )
            self.ticket[k] = dict(c, state="open", covered=covered, start=self.today)
        elif op == "diagnose":
            t = authorize(self.ticket, k, "open")
            expect(t["Actor"] != a, "forbidden")
            expect(n > 0 and kind in ("wear", "damage", "failure"), "invalid")
            t.update(
                state="estimated",
                labor=n,
                tech=a,
                covered=t["covered"] and (kind != "damage" or bool(t.get("Key"))),
            )
        elif op == "part":
            new(self.part, k)
            authorize(self.ticket, r, "estimated")
            expect(0 < u <= 10000 and 0 < n <= 100000, "invalid")
            expect(len(self.parts(r)) < 20, "limit")
            self.part[k] = dict(c, state="quoted")
        elif op == "remove":
            p = authorize(self.part, k, "quoted")
            authorize(self.ticket, p["Ref"], "estimated")
            p["state"] = "withdrawn"
        elif op == "estimate":
            t = get(self.ticket, k)
            expect(t["state"] not in ("open", "cancelled"))
            return row(k, *self.estimate(t))
        elif op == "consent":
            t = authorize(self.ticket, k, "estimated")
            expect(t["Actor"] == a, "forbidden")
            terms = self.estimate(t)
            expect(n == terms[-1], "mismatch")
            t.update(terms=terms, state="accepted")
        elif op == "cancel":
            t = get(self.ticket, k)
            expect(t["state"] in ("open", "estimated"))
            expect(t["Actor"] == a, "forbidden")
            t["state"] = "cancelled"
        elif op == "case":
            t = get(self.ticket, k)
            end = (
                ()
                if c.get("Version") == 1
                else (t.get("tech", "-"), t.get("visit", "-"), t.get("end", 0))
            )
            return row(
                k,
                t["Ref"],
                t["Actor"],
                t["Site"],
                t["start"],
                t.get("Key") or "-",
                int(t["covered"]),
                t["state"],
                *end,
            )
        elif op == "bench":
            new(self.shift, k)
            expect(self.today <= day <= 365000 and u > 0, "invalid")
            expect(
                all((v["Actor"], v["Day"]) != (a, day) for v in self.shift.values()),
                "duplicate",
            )
            self.shift[k] = c
        elif op == "capacity":
            v = get(self.shift, k)
            return row(k, v["Site"], v["Day"], v["Actor"], v["Units"], self.free(v))
        elif op in ("schedule", "reschedule"):
            t = authorize(
                self.ticket, k, "accepted" if op == "schedule" else "scheduled"
            )
            expect(all(p["state"] not in ("installed", "held") for p in self.parts(k)))
            expect(r != t.get("visit"), "invalid")
            v = get(self.shift, r)
            expect(v["Site"] == t["Site"], "mismatch")
            expect(v["Actor"] != t["Actor"], "forbidden")
            expect(v["Day"] >= self.today, "late")
            expect(self.free(v) > 0, "capacity")
            t.update(state="scheduled", visit=r)
        elif op == "component":
            p = get(self.part, k)
            return row(k, p["Ref"], p["SKU"], p["Units"], p["Amount"], p["state"])
        elif op in ("reserve", "install"):
            p = get(self.part, k)
            install = op == "install"
            status = "installed" if install else "held"
            if p["state"] == status:
                return
            expect(p["state"] == ("held" if install else "quoted"))
            t = authorize(self.ticket, p["Ref"], "scheduled")
            args = {}
            if install:
                v = self.shift[t["visit"]]
                expect(a == v["Actor"], "forbidden")
                expect(self.today >= v["Day"], "early")
            else:
                args = dict(SKU=p["SKU"], Site=t["Site"], Units=p["Units"])
            try:
                call(
                    c,
                    "warehouse",
                    "dispatch" if install else "reserve",
                    ID="R~" + k,
                    **args,
                )
            except Reject as e:
                if str(e) != ("conflict" if install else "duplicate"):
                    raise
            p["state"] = status
        elif op == "complete":
            t = authorize(self.ticket, k, "scheduled")
            v = self.shift[t["visit"]]
            expect(a == v["Actor"], "forbidden")
            expect(self.today >= v["Day"], "early")
            expect(
                all(p["state"] in ("withdrawn", "installed") for p in self.parts(k)),
                "parts",
            )
            t.update(state="repaired", done=True)
        elif op == "payment":
            new(self.paid, k)
            t = authorize(self.ticket, r, "repaired")
            expect(a not in (t["Actor"], self.shift[t["visit"]]["Actor"]), "forbidden")
            expect(0 < n <= self.invoice(t)[3], "invalid")
            self.paid[k] = c
        elif op == "release":
            t = get(self.ticket, k)
            if t["state"] in ("closed", "outbound"):
                return
            expect(t["state"] == "repaired")
            expect(not self.invoice(t)[3], "balance")
            call(
                c, "carrier", "book", ID="R~" + k, Ref=t["Ref"], Site=t["Site"], Units=1
            )
            t["state"] = "outbound"
        elif op == "close":
            t = get(self.ticket, k)
            if t["state"] == "closed":
                return
            expect(t["state"] == "outbound")
            call(c, "carrier", "track", ID="R~" + k)
            t.update(state="closed", end=self.today)
        elif op == "invoice":
            t = get(self.ticket, k)
            expect("terms" in t)
            return row(k, *self.invoice(t))
        elif op == "file":
            new(self.claim, k)
            t = authorize(self.ticket, r, "closed")
            expect(t["terms"][1] > 0, "excluded")
            expect("claim" not in t, "duplicate")
            expect(self.today <= t["end"] + 30, "late")
            expect(a not in (t["tech"], self.shift[t["visit"]]["Actor"]), "forbidden")
            t["claim"] = k
            self.claim[k] = dict(c, approved=0, state="filed", benefit=t["terms"][1])
        elif op == "assess":
            v = authorize(self.claim, k, "filed")
            expect(a != v["Actor"], "forbidden")
            expect(0 <= n <= v["benefit"], "invalid")
            v.update(
                assessor=a,
                approved=n,
                state="settled" if n == v["benefit"] else "challenged",
            )
        elif op in ("appeal", "accept"):
            v = authorize(self.claim, k, "challenged")
            expect(a == v["Actor"], "forbidden")
            v["state"] = "appealed" if op == "appeal" else "settled"
        elif op == "decide":
            v = authorize(self.claim, k, "appealed")
            expect(a not in (v["Actor"], v["assessor"]), "forbidden")
            expect(v["approved"] <= n <= v["benefit"], "invalid")
            v.update(approved=n, state="settled")
        elif op == "claim":
            v = get(self.claim, k)
            return row(
                k,
                v["Ref"],
                v["benefit"],
                v["approved"],
                v["state"],
                v["Actor"],
                v.get("assessor", "-"),
            )
        elif op == "snapshot":
            new(self.reports, k)
            rows = [
                self.invoice(t)
                for t in self.ticket.values()
                if t["Site"] == site and "terms" in t
            ]
            gross, b, paid, due, recovered, loss = map(sum, zip((0,) * 6, *rows))
            self.reports[k] = [
                self.today,
                len(rows),
                gross,
                b,
                paid,
                due,
                b - recovered - loss,
                recovered,
                loss,
            ]
        elif op == "report":
            values = get(self.reports, k)
            return row(k, *(values[:6] if c.get("Version") == 1 else values))
        else:
            raise Reject("unknown")
