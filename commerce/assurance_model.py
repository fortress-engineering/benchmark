"""Reconstruct product interventions against frozen captures."""

from collections import Counter
from .model import get, new, expect, row, Reject


class Assurance:
    def __init__(self):
        self.today = 1
        (
            self.incidents,
            self.alerts,
            self.holds,
            self.notices,
            self.grants,
            self.reports,
        ) = {}, {}, {}, {}, {}, {}

    def owner(self, x):
        return self.alerts[x["Ref"]]["Ref"]

    def notices_for(self, k):
        return [x for x in self.notices.values() if self.owner(x) == k]

    def compliance(self, k):
        t = get(self.incidents, k)
        c = Counter()
        for v in self.holds.values():
            if v["Ref"] == k:
                c[v["decision"] if v["state"] == "resolved" else "held"] += v["Units"]
        for x in self.notices_for(k):
            if x["state"] == "excluded":
                continue
            c["escalated"] += x.get("flag", 0)
            done = x["state"] == "remedied"
            c["done" if done else "risk"] += 1
            c["late"] += int(x.get("close", self.today) > t["deadline"])
        busy = sum(c[s] for s in ("held", "destroy", "release", "risk", "done"))
        return (
            t["scope"],
            t["scope"] - busy,
            c["held"],
            c["destroy"],
            c["release"],
            c["risk"],
            c["done"],
            c["late"],
            c["escalated"],
        )

    def cost(self, k):
        t = get(self.incidents, k)
        totals = Counter()
        for v in self.grants.values():
            if self.owner(self.notices[v["Ref"]]) == k:
                totals[v["state"]] += v["Amount"]
        outstanding = sum(
            1
            for v in self.notices_for(k)
            if v["state"] == "remedied" and "grant" not in v
        )
        return (
            totals["proposed"],
            totals["approved"],
            totals["issued"],
            totals["paid"],
            0 if t["Kind"] == "advisory" else t.get("cap", 0) * outstanding,
        )

    def execute(self, c, call):
        op, k, r, key, a, site, kind, sku = [
            c.get(f, "") for f in "Op ID Ref Key Actor Site Kind SKU".split()
        ]
        u, n, day = [c.get(f, 0) for f in "Units Amount Day".split()]

        def state(records, i, s):
            v = get(records, i)
            expect(v["state"] == s)
            return v

        def read(s, op, i):
            return call(c, s, op, ID=i)[i].split(":")

        def deliver(service, action, **args):
            try:
                call(c, service, action, ID="Q~" + k, **args)
            except Reject as e:
                if str(e) != (
                    "conflict" if action in ("cancel", "dispatch") else "duplicate"
                ):
                    raise

        if op == "advance":
            expect(self.today < day <= 365000, "stale")
            self.today = day
        elif op == "incident":
            new(self.incidents, k)
            expect(kind in ("advisory", "major", "critical"), "invalid")
            expect(
                all(t["Ref"] != r or t["SKU"] != sku for t in self.incidents.values()),
                "duplicate",
            )
            parts = call(c, "plant", "trace", ID=r)
            jobs = {
                i: x.split(":", 1)[1]
                for i, x in parts.items()
                if x.split(":")[0] == sku
            }
            scope = sum(int(v.split(":")[-1]) for v in jobs.values())
            expect(scope, "unexposed")
            self.incidents[k] = dict(
                c, jobs=jobs, scope=scope, day=self.today, state="investigating"
            )
        elif op == "scope":
            return get(self.incidents, k)["jobs"]
        elif op == "authorize":
            t = state(self.incidents, k, "investigating")
            expect(t["Actor"] != a, "forbidden")
            expect(0 < n <= 100000 and self.today <= day <= 365000, "invalid")
            t.update(state="active", lead=a, cap=n, deadline=day)
        elif op == "dismiss":
            t = state(self.incidents, k, "investigating")
            expect(a != t["Actor"], "forbidden")
            t["state"] = "dismissed"
        elif op == "case":
            t = get(self.incidents, k)
            rest = (
                ()
                if c.get("Version") == 1
                else (
                    t.get("lead", "-"),
                    t.get("deadline", 0),
                    t.get("cap", 0),
                    t["scope"],
                )
            )
            return row(
                k,
                t["Ref"],
                t["SKU"],
                t["Kind"],
                t["Actor"],
                t["state"],
                t["day"],
                *rest,
            )
        elif op == "alert":
            new(self.alerts, k)
            t = state(self.incidents, r, "active")
            product, shop, end, status, _ = read("service", "bulletin", key)
            expect(product == t["SKU"], "mismatch")
            expect(status == "active" and int(end) >= t["deadline"], "expired")
            expect(
                all(x["site"] != shop or x["Ref"] != r for x in self.alerts.values()),
                "duplicate",
            )
            self.alerts[k] = dict(c, site=shop)
        elif op == "hold":
            new(self.holds, k)
            t = state(self.incidents, r, "active")
            expect(t["Kind"] != "advisory", "excluded")
            expect(1 <= u <= 10000, "invalid")
            expect(u <= self.compliance(r)[1], "excess")
            self.holds[k] = dict(c, state="requested")
        elif op == "isolate":
            x = get(self.holds, k)
            if x["state"] == "held":
                return
            expect(x["state"] == "requested")
            deliver(
                "warehouse",
                "reserve",
                SKU=self.incidents[x["Ref"]]["SKU"],
                Site=x["Site"],
                Units=x["Units"],
            )
            x["state"] = "held"
        elif op == "grade":
            x = state(self.holds, k, "held")
            t = self.incidents[x["Ref"]]
            expect(a not in (t["Actor"], t["lead"]), "forbidden")
            expect(
                kind == "destroy" or (kind == "release" and t["Kind"] != "critical"),
                "invalid",
            )
            x.update(state="graded", decision=kind, inspector=a)
        elif op == "dispose":
            x = get(self.holds, k)
            if x["state"] == "resolved":
                return
            expect(x["state"] == "graded")
            deliver("warehouse", "dispatch" if x["decision"] == "destroy" else "cancel")
            x["state"] = "resolved"
        elif op == "custody":
            x = get(self.holds, k)
            return row(
                k,
                x["Ref"],
                x["Site"],
                x["Units"],
                x["state"],
                x.get("decision", "-"),
                x.get("inspector", "-"),
            )
        elif op == "notice":
            new(self.notices, k)
            incident = get(self.alerts, r)["Ref"]
            state(self.incidents, incident, "active")
            expect(
                all(v["Key"] != key for v in self.notices_for(incident)), "duplicate"
            )
            expect(self.compliance(incident)[1] > 0, "excess")
            device = read("service", "device", key)
            expect(device[5] == "active" and device[0].startswith("S~"), "excluded")
            self.notices[k] = dict(
                c, state="proposed", owner=device[2], sale=device[0][2:], day=self.today
            )
        elif op == "screen":
            x = state(self.notices, k, "proposed")
            s = read("sales", "progress", x["sale"])
            expect(s[2] == "exported", "waiting")
            x.update(state="screening", offer=s[0])
        elif op == "identify":
            x = state(self.notices, k, "screening")
            s = read("sales", "offer", x["offer"])
            if s[1] == self.incidents[self.owner(x)]["SKU"]:
                x.update(state="notified", notified=self.today)
            else:
                x["state"] = "excluded"
        elif op == "acknowledge":
            x = state(self.notices, k, "notified")
            expect(x["owner"] == a, "forbidden")
            x["state"] = "acknowledged"
        elif op == "verify":
            x = state(self.notices, k, "acknowledged")
            expect(
                all(v.get("ticket") != r for v in self.notices_for(self.owner(x))),
                "duplicate",
            )
            t = read("service", "case", r)
            alert = self.alerts[x["Ref"]]
            expect(
                (t[0], t[1], t[2], t[4])
                == (x["Key"], x["owner"], alert["site"], alert["Key"]),
                "mismatch",
            )
            expect(t[6] == "closed", "waiting")
            x.update(state="remedied", ticket=r, close=int(t[-1]))
        elif op == "noticeview":
            x = get(self.notices, k)
            return row(
                k,
                x["Ref"],
                x["Key"],
                x["owner"],
                x["sale"],
                x.get("offer", "-"),
                x["state"],
                x.get("notified", 0),
                x.get("ticket", "-"),
                x.get("close", 0),
            )
        elif op == "escalate":
            x = get(self.notices, k)
            expect(x["state"] in ("notified", "acknowledged"))
            t = self.incidents[self.owner(x)]
            expect(t["lead"] == a, "forbidden")
            expect(self.today > t["deadline"], "early")
            expect("flag" not in x, "duplicate")
            x["flag"] = 1
        elif op == "compliance":
            return row(k, *self.compliance(k))
        elif op == "relief":
            new(self.grants, k)
            x = state(self.notices, r, "remedied")
            t = state(self.incidents, self.owner(x), "active")
            expect(t["Kind"] != "advisory", "excluded")
            expect("grant" not in x, "duplicate")
            expect(a == t["lead"], "forbidden")
            expect(0 < n <= t["cap"], "invalid")
            x["grant"] = k
            self.grants[k] = dict(c, state="proposed")
        elif op == "approve":
            g = state(self.grants, k, "proposed")
            x = self.notices[g["Ref"]]
            t = self.incidents[self.owner(x)]
            expect(a not in (t["lead"], t["Actor"], x["owner"]), "forbidden")
            g.update(state="approved", approver=a)
        elif op == "issue":
            g = get(self.grants, k)
            if g["state"] in ("issued", "paid"):
                return
            expect(g["state"] == "approved")
            deliver("merchant", "payout", Amount=g["Amount"], Actor=g["approver"])
            g["state"] = "issued"
        elif op == "settle":
            g = get(self.grants, k)
            if g["state"] == "paid":
                return
            expect(g["state"] == "issued")
            payment = read("merchant", "payment", "Q~" + k)
            expect(payment[4] == "settled", "waiting")
            expect(
                (payment[0], int(payment[2]), payment[5])
                == ("payout", g["Amount"], g["approver"]),
                "disputed",
            )
            g.update(state="paid", period=int(payment[7]))
        elif op == "grant":
            g = get(self.grants, k)
            return row(
                k,
                g["Ref"],
                g["Amount"],
                g["state"],
                g.get("approver", "-"),
                g.get("period", 0),
            )
        elif op == "cost":
            return row(k, *self.cost(k))
        elif op == "audit":
            new(self.reports, k)
            self.reports[k] = (
                r,
                self.today,
                get(self.incidents, r)["state"],
                *self.compliance(r),
                *self.cost(r),
            )
        elif op == "evidence":
            v = get(self.reports, k)
            return row(k, *(v[:-5] if c.get("Version") == 1 else v))
        elif op == "close":
            t = state(self.incidents, k, "active")
            expect(a not in (t["Actor"], t["lead"]), "forbidden")
            _, free, held, _, _, risk, *_ = self.compliance(k)
            totals = self.cost(k)
            expect(not (held or risk or sum(totals[:3])), "pending")
            expect(t["Kind"] != "critical" or not (free or totals[-1]), "incomplete")
            t["state"] = "closed"
        else:
            raise Reject("unknown")
