"""Process control truth. Reconstruct availability and cost from individual records."""

from .model import Reject, expect, get, new, row


class Plant:
    def __init__(self):
        self.day = 1
        self.recipes, self.lines, self.shifts, self.jobs = {}, {}, {}, {}
        self.slips, self.tests, self.entries, self.periods = {}, {}, {}, {}

    def need(self, r, u):
        result = {}
        for key, x in self.lines.items():
            if x["Ref"] == r:
                q = (u * x["Units"] * (10000 + x.get("Tax", 0)) + 9999) // 10000
                result[key] = (x["SKU"], q, q * x["Amount"])
        return result

    def free(self, v):
        return v["Units"] - sum(
            t["minutes"]
            for t in self.jobs.values()
            if t["Key"] == v["ID"] and t["state"] != "cancelled"
        )

    def roster(self, t):
        return self.shifts[t["Key"]]

    def inputs(self, k):
        return [s for s in self.slips.values() if s["Ref"] == k]

    def consumed(self, k):
        return [s for s in self.inputs(k) if s["state"] == "consumed"]

    def demands(self, t):
        lines = {}
        k = t["ID"]
        for key, (sku, q, _) in self.need(t["Ref"], t["Units"]).items():

            def qty(rows):
                return sum(s["Units"] for s in rows if s["Key"] == key)

            lines[key] = (sku, q, qty(self.inputs(k)), qty(self.consumed(k)))
        return lines

    def tests_for(self, k):
        return [x for x in self.tests.values() if x["Ref"] == k]

    def checked(self, k):
        tests = self.tests_for(k)
        return sum(x["Units"] for x in tests), sum(x.get("Tax", 0) for x in tests)

    def goods(self, t):
        good = t.get("good", 0)
        return good, good if t["state"] == "stocked" else 0

    def costs(self, t):
        material = sum(s["Amount"] * s["Units"] for s in self.consumed(t["ID"]))
        labor = t["actual"] * self.roster(t)["Amount"]
        return material, labor

    def execute(self, c, call):
        op, k, r, key, a, sku, site, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor SKU Site Kind".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def require(records, k, state):
            t = get(records, k)
            expect(t["state"] == state)
            return t

        def job(state):
            return require(self.jobs, k, state)

        def team(t):
            return self.roster(t)["Actor"]

        if op == "advance":
            expect(self.day < day <= 365000, "stale")
            self.day = day
        elif op == "recipe":
            new(self.recipes, k)
            expect(1 <= u <= 600, "invalid")
            self.recipes[k] = dict(c, state="draft")
        elif op == "ingredient":
            new(self.lines, k)
            v = require(self.recipes, r, "draft")
            items = self.need(r, 1)
            expect(
                sku != v["SKU"] and all(t[0] != sku for t in items.values()), "mismatch"
            )
            expect(1 <= u <= 100 and 1 <= n <= 100000 and 0 <= tax <= 5000, "invalid")
            expect(len(items) < 16, "limit")
            self.lines[k] = c
        elif op == "approve":
            v = require(self.recipes, k, "draft")
            expect(a != v["Actor"], "forbidden")
            expect(self.need(k, 1), "empty")
            for x in self.recipes.values():
                if x["SKU"] == v["SKU"] and x["state"] == "active":
                    x["state"] = "superseded"
            v.update(state="active", approver=a)
        elif op == "standard":
            expect(get(self.recipes, k)["state"] != "draft")
            expect(1 <= u <= 1000, "invalid")
            return {i: row(i, *v)[i] for i, v in self.need(k, u).items()}
        elif op == "revision":
            v = get(self.recipes, k)
            return row(
                k, v["SKU"], v["Units"], v["Actor"], v.get("approver", "-"), v["state"]
            )
        elif op == "shift":
            new(self.shifts, k)
            expect(self.day <= day <= 365000 and u > 0 and n > 0, "invalid")
            expect(
                all((s["Day"], s["Actor"]) != (day, a) for s in self.shifts.values()),
                "duplicate",
            )
            self.shifts[k] = c
        elif op == "plan":
            new(self.jobs, k)
            v = require(self.recipes, r, "active")
            s = get(self.shifts, key)
            expect(s["Day"] >= self.day, "late")
            expect(1 <= u <= 1000 and s["Day"] <= day <= 365000, "invalid")
            minutes = u * v["Units"]
            expect(minutes <= self.free(s), "capacity")
            self.jobs[k] = dict(c, state="planned", minutes=minutes, stops=[])
        elif op == "scrapplan":
            t = job("planned")
            expect(not self.inputs(k))
            expect(a == t["Actor"], "forbidden")
            t["state"] = "cancelled"
        elif op == "load":
            v = get(self.shifts, k)
            return row(
                k,
                v["Site"],
                v["Actor"],
                v["Day"],
                v["Units"],
                self.free(v),
                v["Amount"],
            )
        elif op == "sheet":
            t = get(self.jobs, k)
            end = (
                ()
                if c.get("Version") == 1
                else (t.get("actual", 0), t.get("yielded", 0), t.get("finish", 0))
            )
            return row(
                k,
                t["Ref"],
                t["Key"],
                t["Units"],
                t["Day"],
                t["Actor"],
                t["state"],
                *end,
            )
        elif op == "need":
            return {
                i: row(i, *v)[i] for i, v in self.demands(get(self.jobs, k)).items()
            }
        elif op == "slip":
            new(self.slips, k)
            t = require(self.jobs, r, "planned")
            _, q, drawn, _ = get(self.demands(t), key)
            expect(u > 0 and 1 <= n <= 100000, "invalid")
            expect(u <= q - drawn, "excess")
            self.slips[k] = dict(c, state="issued")
        elif op == "input":
            v = get(self.slips, k)
            return row(
                k, v["Ref"], v["Key"], v["Units"], v["Amount"], v["Actor"], v["state"]
            )
        elif op in ("secure", "consume", "store"):
            args = {}
            if op == "store":
                t = get(self.jobs, k)
                if t["state"] == "stocked":
                    return
                expect(t["state"] == "released")
                args = dict(
                    Site=self.roster(t)["Site"],
                    SKU=self.recipes[t["Ref"]]["SKU"],
                    Units=t["good"],
                )
                target, change, external = t, "stocked", "receive"
            else:
                target = get(self.slips, k)
                if target["state"] == "consumed" or (
                    op == "secure" and target["state"] == "held"
                ):
                    return
                s = self.roster(self.jobs[target["Ref"]])
                if op == "secure":
                    args = dict(
                        Site=s["Site"],
                        SKU=self.lines[target["Key"]]["SKU"],
                        Units=target["Units"],
                    )
                    change, external = "held", "reserve"
                else:
                    expect(target["state"] == "held")
                    expect(self.day >= s["Day"], "early")
                    change, external = "consumed", "dispatch"
            try:
                call(c, "warehouse", external, ID="M~" + k, **args)
            except Reject as e:
                if str(e) != ("conflict" if op == "consume" else "duplicate"):
                    raise
            target["state"] = change
        elif op == "start":
            t = job("planned")
            expect(a == team(t), "forbidden")
            expect(self.day >= self.roster(t)["Day"], "early")
            expect(
                all(needed == used for _, needed, _, used in self.demands(t).values()),
                "materials",
            )
            t["state"] = "running"
        elif op == "pause":
            t = job("running")
            expect(a == team(t), "forbidden")
            expect(kind in ("tool", "safety", "power"), "invalid")
            t["stops"].append([kind, self.day])
            t["state"] = "stopped"
        elif op == "resume":
            t = job("stopped")
            expect(a != team(t), "forbidden")
            t["stops"][-1].append(self.day)
            t["state"] = "running"
        elif op == "disruption":
            stops = get(self.jobs, k)["stops"]
            return row(
                k,
                *(
                    sum(s[0] == reason for s in stops)
                    for reason in ("tool", "safety", "power")
                ),
                sum((s + [self.day])[2] - s[1] for s in stops),
            )
        elif op == "finish":
            t = job("running")
            expect(a == team(t), "forbidden")
            expect(0 <= u <= t["Units"] and n > 0, "invalid")
            t.update(
                state="testing" if u else "waste", yielded=u, actual=n, finish=self.day
            )
        elif op == "sample":
            new(self.tests, k)
            t = require(self.jobs, r, "testing")
            expect(a not in (t["Actor"], team(t)), "forbidden")
            expect(u > 0 and 0 <= tax <= u, "invalid")
            expect(self.checked(r)[0] + u <= t["yielded"], "excess")
            self.tests[k] = c
        elif op == "verdict":
            t = job("testing")
            expect(
                a not in (t["Actor"], team(t))
                and all(x["Actor"] != a for x in self.tests_for(k)),
                "forbidden",
            )
            tested, defects = self.checked(k)
            expect(tested * 4 >= t["yielded"], "sample")
            passed = defects * 50 <= tested
            t.update(
                state="released" if passed else "waste",
                signer=a,
                good=t["yielded"] - defects if passed else 0,
            )
        elif op == "quality":
            t = get(self.jobs, k)
            return row(k, *self.checked(k), t.get("signer", "-"), *self.goods(t))
        elif op == "trace":
            result = {}
            for i, t in self.jobs.items():
                count = sum(s["Units"] for s in self.consumed(i) if s["Actor"] == k)
                if count:
                    result.update(
                        row(
                            i,
                            self.recipes[t["Ref"]]["SKU"],
                            count,
                            t["state"],
                            *self.goods(t),
                        )
                    )
            return result
        elif op == "sources":
            get(self.jobs, k)
            result = {}
            for s in self.consumed(k):
                result.update(
                    row(s["ID"], s["Actor"], self.lines[s["Key"]]["SKU"], s["Units"])
                )
            return result
        elif op == "variance":
            t = get(self.jobs, k)
            expect("finish" in t)
            standard = sum(z[2] for z in self.need(t["Ref"], t["Units"]).values())
            wage = t["minutes"] * self.roster(t)["Amount"]
            mat, lab = self.costs(t)
            total = mat + lab
            cost = divmod(total, t["good"]) if t.get("good") else (0, 0)
            return row(
                k,
                standard + wage,
                mat - standard,
                lab - wage,
                total,
                *cost,
                total if t["state"] == "waste" else 0,
                max(0, t["finish"] - t["Day"]),
            )
        elif op == "post":
            new(self.entries, k)
            t = get(self.jobs, r)
            expect(t["state"] in ("waste", "stocked"))
            expect("journal" not in t, "duplicate")
            expect(a not in (team(t), t["Actor"], t.get("signer")), "forbidden")
            mat, lab = self.costs(t)
            total = mat + lab
            loss = total if t["state"] == "waste" else 0
            self.entries[k] = (r, self.day, a, total - loss, loss, mat, lab)
            t["journal"] = k
        elif op == "entry":
            return row(k, *get(self.entries, k))
        elif op == "books":
            new(self.periods, k)
            jobs = [
                t
                for t in self.jobs.values()
                if self.roster(t)["Site"] == site and "finish" in t
            ]
            posted = [self.entries[t["journal"]][3:] for t in jobs if "journal" in t]
            wip = sum(sum(self.costs(t)) for t in jobs if "journal" not in t)
            self.periods[k] = (site, self.day, *map(sum, zip((0,) * 4, *posted)), wip)
        elif op == "report":
            values = get(self.periods, k)
            return row(k, *(values[:-1] if c.get("Version") == 1 else values))
        else:
            raise Reject("unknown")
