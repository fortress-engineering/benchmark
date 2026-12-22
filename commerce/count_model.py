"""Cycle-count decisions and variance reconciliation."""

from .model import expect, get, new, row, Reject


class Count:
    def __init__(self):
        self.day = 1
        self.policy, self.lines, self.sheets, self.bins, self.audit = {}, {}, {}, {}, {}

    def records(self, line):
        return [s for s in self.sheets.values() if s["Ref"] == line]

    def opened(self, line):
        return next(
            (
                s["ID"]
                for s in self.records(line)
                if s["state"] not in ("applied", "abandoned")
            ),
            "-",
        )

    def rule(self, line):
        return self.policy[self.lines[line]["Ref"]]

    def zones(self, i):
        return [x for x in self.bins.values() if x["Ref"] == i]

    def due(self, site):
        result = {}
        for k, lane in self.lines.items():
            overdue = self.day - lane["due"]
            if overdue >= 0 and lane["Site"] == site and self.opened(k) == "-":
                p = self.rule(k)
                result.update(
                    row(k, p["SKU"], lane["due"], overdue, (overdue + 1) * p["Amount"])
                )
        return result

    def exposure(self, k):
        zs = self.zones(k)
        return (
            len(zs),
            sum("final" not in z for z in zs),
            sum(z["state"] == "contested" for z in zs),
            sum(z["state"] == "resolved" for z in zs),
            sum(z.get("final", 0) for z in zs),
        )

    def execute(self, c, call):
        op, k, r, key, a, site, kind, sku = [
            c.get(f, "") for f in "Op ID Ref Key Actor Site Kind SKU".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def sheet(i, status):
            s = get(self.sheets, i)
            expect(s["state"] == status)
            return s

        if op == "advance":
            expect(self.day < day <= 365000, "stale")
            self.day = day
        elif op == "policy":
            new(self.policy, k)
            expect(
                0 <= u <= 10000
                and 0 < n <= 100000
                and 0 < day <= 365
                and 0 <= tax <= 10000,
                "invalid",
            )
            self.policy[k] = c
        elif op == "register":
            new(self.lines, k)
            p = get(self.policy, r)
            expect(
                all(
                    v["Site"] != site or self.rule(i)["SKU"] != p["SKU"]
                    for i, v in self.lines.items()
                ),
                "duplicate",
            )
            self.lines[k] = dict(c, due=self.day)
        elif op == "due":
            return self.due(site)
        elif op == "open":
            new(self.sheets, k)
            line = get(self.lines, r)
            expect(self.opened(r) == "-", "busy")
            sku = self.rule(r)["SKU"]
            snapshot = call(c, "warehouse", "stock", Site=line["Site"], SKU=sku)[
                sku
            ].split(":")
            expect(snapshot[-1] == "open", "frozen")
            self.sheets[k] = dict(
                c,
                state="counting",
                opened=self.day,
                before=int(snapshot[0]),
                reserved=int(snapshot[1]),
            )
        elif op == "zone":
            new(self.bins, k)
            sheet(r, "counting")
            zones = self.zones(r)
            expect(all(x["state"] == "empty" for x in zones))
            expect(all(x["Key"] != key for x in zones), "duplicate")
            expect(len(zones) < 100, "limit")
            self.bins[k] = dict(c, state="empty")
        elif op in ("observe", "check", "resolve"):
            z = get(self.bins, k)
            expect(
                z["state"]
                == dict(observe="empty", check="blind", resolve="contested")[op]
            )
            s = sheet(z["Ref"], "counting")
            expect(
                a not in (s["Actor"], z.get("recorder"), z.get("checker")), "forbidden"
            )
            expect(0 <= u <= 1000000, "invalid")
            if op == "observe":
                z.update(state="blind", first=u, recorder=a)
            if op == "check":
                z.update(state="contested", second=u, checker=a)
                if u == z["first"]:
                    z.update(state="agreed", final=u)
            if op == "resolve":
                z.update(state="resolved", final=u, resolver=a)
        elif op == "tally":
            z = get(self.bins, k)
            return row(
                k,
                z["Ref"],
                z["Key"],
                z["state"],
                z.get("first", 0),
                z.get("second", 0),
                z.get("final", 0),
                z.get("recorder", "-"),
                z.get("checker", "-"),
                z.get("resolver", "-"),
            )
        elif op == "exposure":
            get(self.sheets, k)
            return row(k, *self.exposure(k))
        elif op == "submit":
            s = sheet(k, "counting")
            expect(s["Actor"] == a, "forbidden")
            count, unfinished, _, _, actual = self.exposure(k)
            expect(count > 0, "empty")
            expect(not unfinished, "pending")
            expect(actual <= 1000000, "invalid")
            expect(actual >= s["reserved"], "shortage")
            diff = actual - s["before"]
            policy = self.rule(s["Ref"])
            within = abs(diff) <= policy.get("Units", 0) and abs(diff) * 10000 <= s[
                "before"
            ] * policy.get("Tax", 0)
            s.update(
                actual=actual,
                delta=diff,
                value=diff * policy["Amount"],
                state="submitted" if within else "exceptional",
                within=within,
            )
        elif op in ("investigate", "approve"):
            s = sheet(k, "exceptional" if op == "investigate" else "submitted")
            expect(
                a not in (s["Actor"], s.get("analyst"))
                and all(
                    a not in (v.get("recorder"), v.get("checker"), v.get("resolver"))
                    for v in self.zones(k)
                ),
                "forbidden",
            )
            if op == "investigate":
                expect(kind in ("loss", "surplus", "mispick"), "invalid")
                expect(
                    kind == "mispick"
                    or (kind == "loss" and s["delta"] < 0)
                    or (kind == "surplus" and s["delta"] > 0),
                    "mismatch",
                )
                s.update(state="submitted", cause=kind, analyst=a)
            else:
                s.update(state="approved", supervisor=a)
        elif op == "post":
            s = get(self.sheets, k)
            if s["state"] == "applied":
                return
            expect(s["state"] == "approved")
            line = self.lines[s["Ref"]]
            p = self.rule(s["Ref"])
            try:
                call(
                    c,
                    "warehouse",
                    "adjust",
                    ID=k,
                    Site=line["Site"],
                    SKU=p["SKU"],
                    Units=s["actual"],
                    Amount=s["before"],
                    Tax=s["reserved"],
                    Actor=s["supervisor"],
                )
            except Reject as e:
                if str(e) != "stale":
                    raise
                s["state"] = "obsolete"
                return
            s.update(state="applied", posted=self.day)
            line["due"] = self.day + p["Day"]
        elif op == "abandon":
            s = get(self.sheets, k)
            expect(s["state"] in ("counting", "submitted", "exceptional", "obsolete"))
            expect(s["Actor"] == a, "forbidden")
            s["state"] = "abandoned"
        elif op == "sheet":
            s = get(self.sheets, k)
            more = (
                ()
                if c.get("Version") == 1
                else (
                    s.get("actual", 0),
                    s.get("delta", 0),
                    s.get("value", 0),
                    s.get("cause", "-"),
                    s.get("analyst", "-"),
                    s.get("supervisor", "-"),
                    s.get("posted", 0),
                )
            )
            return row(
                k,
                s["Ref"],
                s["Actor"],
                s["opened"],
                s["before"],
                s["reserved"],
                s["state"],
                *more,
            )
        elif op == "classify":
            line = get(self.lines, k)
            changes = [x["delta"] for x in self.records(k) if x["state"] == "applied"]
            return row(
                k,
                line["Site"],
                self.rule(k)["SKU"],
                line["due"],
                self.opened(k),
                len(changes),
                changes.count(0),
                sum(-v for v in changes if v < 0),
                sum(v for v in changes if v > 0),
            )
        elif op == "seal":
            new(self.audit, k)
            all_at_site = [
                s for s in self.sheets.values() if self.lines[s["Ref"]]["Site"] == site
            ]
            states = [s["state"] for s in all_at_site]
            posted = [s for s in all_at_site if s["state"] == "applied"]
            values = [s["value"] for s in posted]
            self.audit[k] = (
                site,
                self.day,
                len(posted),
                states.count("obsolete"),
                states.count("abandoned"),
                sum(s["within"] for s in posted),
                sum(values),
                sum(map(abs, values)),
                max([0] + [-v for v in values]),
                len(self.due(site)),
            )
        elif op == "report":
            values = get(self.audit, k)
            return row(k, *(values[:6] if c.get("Version") == 1 else values))
        else:
            raise Reject("unknown")
