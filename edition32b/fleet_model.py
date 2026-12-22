"""Freight audit. Evaluate schedules from all nominal journeys and allocate costs by lot."""

from .model import expect, new, get, row, Reject
from collections import Counter
from heapq import heappush, heappop


class Fleet:
    def __init__(self):
        self.day = 1
        self.terminal, self.lane, self.vehicle, self.license = {}, {}, {}, {}
        self.run, self.load, self.samples, self.claim, self.books = {}, {}, {}, {}, {}

    def path(self, src, dst, kind):
        get(self.terminal, src)
        get(self.terminal, dst)
        expect(src != dst and kind in ("cold", "dry"), "invalid")
        candidates = [(0, 0, (), 0, src)]
        visited = set()
        while candidates:
            days, toll, path, km, at = heappop(candidates)
            if at in visited or kind == "cold" and self.terminal[at]["Kind"] != "cold":
                continue
            visited.add(at)
            if at == dst:
                return row(src, days, toll, km, ",".join(path))
            for i, v in self.lane.items():
                if v["Site"] == at and v["open"]:
                    heappush(
                        candidates,
                        (
                            days + v["Day"],
                            toll + v["Amount"],
                            path + (i,),
                            km + v["Tax"],
                            v["Ref"],
                        ),
                    )
        raise Reject("unreachable")

    def peak(self, trips):
        distances = Counter()
        for t in trips:
            for day in range(t["Day"] - 6, t["Day"] + 1):
                distances[day] += self.lane[t["Ref"]]["Tax"]
        return max(distances.values(), default=0)

    def pieces(self, k):
        return [
            x for x in self.load.values() if x["Ref"] == k and x["state"] != "cancelled"
        ]

    def climate(self, k):
        values = [x for x in self.samples.values() if x["Ref"] == k]
        readings = [v.get("Amount", 0) for v in values]
        return (
            len(values),
            len({v["Day"] for v in values}),
            sum(not 20 <= n <= 80 for n in readings),
            min(readings, default=0),
            max(readings, default=0),
        )

    def handling(self, site, day):
        t = get(self.terminal, site)
        used = sum(
            x["Units"]
            for x in self.load.values()
            if x.get("discharge") == day and x["dest"] == site
        )
        return t["Units"], used, t["Units"] - used

    def freight(self, k):
        t = self.run[k]
        lane = self.lane[t["Ref"]]
        return lane["Amount"] + lane["Tax"] * self.vehicle[t["Key"]]["Amount"]

    def cost(self, x):
        k = x["Ref"]
        cargo = self.pieces(k)
        total = sum(t["weight"] for t in cargo)
        before = sum(t["weight"] for t in cargo if t["ID"] < x["ID"])
        amount = self.freight(k)
        share = amount * (before + x["weight"]) // total - amount * before // total
        lost = x["Tax"] * (x["Units"] - x["good"])
        delay = max(0, x["discharge"] - x["Day"])
        penalty = x["Tax"] * x["good"] * min(20, delay) // 100
        return share, lost, delay, penalty, lost + penalty

    def economics(self, k):
        claims = [x for x in self.claim.values() if self.load[x["Ref"]]["Ref"] == k]
        cost = self.freight(k)
        exposure = sum(self.cost(x)[-1] for x in self.pieces(k))
        recovered = sum(c.get("paid", 0) for c in claims)
        return (
            cost,
            exposure,
            sum(c["claim"] for c in claims),
            recovered,
            cost + exposure - recovered,
        )

    def execute(self, c, call):
        op, k, r, key, a, site, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor Site Kind".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def state(records, i, expected):
            x = get(records, i)
            expect(x["state"] == expected)
            return x

        def segment(t):
            return self.lane[t["Ref"]]

        def move(x, action, **args):
            try:
                call(c, "warehouse", action, ID="W~" + k, **args)
            except Reject as e:
                if str(e) != ("conflict" if action == "dispatch" else "duplicate"):
                    raise

        if op == "advance":
            expect(self.day < day <= 365000, "stale")
            self.day = day
        elif op == "terminal":
            new(self.terminal, k)
            expect(kind in ("cold", "dry") and u > 0, "invalid")
            self.terminal[k] = c
        elif op == "lane":
            new(self.lane, k)
            get(self.terminal, site)
            get(self.terminal, r)
            expect(
                site != r and 1 <= day <= 60 and n > 0 and 0 < tax <= 10000, "invalid"
            )
            self.lane[k] = dict(c, open=True)
        elif op in ("embargo", "reopen", "ground", "restore"):
            t = get(self.lane if op in ("embargo", "reopen") else self.vehicle, k)
            expect(t["open"] == (op in ("embargo", "ground")))
            t["open"] = not t["open"]
        elif op == "path":
            return self.path(site, r, kind)
        elif op == "vehicle":
            new(self.vehicle, k)
            expect(kind in ("cold", "dry") and u > 0 and n > 0, "invalid")
            self.vehicle[k] = dict(c, open=True)
        elif op == "license":
            new(self.license, k)
            expect(
                kind in ("long", "local") and self.day <= day <= 365000 and u > 0,
                "invalid",
            )
            self.license[k] = c
        elif op == "run":
            new(self.run, k)
            lane = get(self.lane, r)
            expect(lane["open"], "blocked")
            expect(get(self.vehicle, key)["open"], "grounded")
            driver = get(self.license, a)
            expect(day >= self.day, "late")
            due = day + lane["Day"]
            expect(due <= 365000, "invalid")
            expect(
                driver["Day"] >= due
                and (driver["Kind"] == "long" or lane["Tax"] <= 300),
                "license",
            )
            turns = [t for t in self.run.values() if t["state"] != "cancelled"]
            expect(
                all(
                    (t["Key"] != key and t["Actor"] != a)
                    or day > t["due"]
                    or due < t["Day"]
                    for t in turns
                ),
                "busy",
            )
            expect(
                self.peak([t for t in turns if t["Actor"] == a] + [c])
                <= driver["Units"],
                "hours",
            )
            self.run[k] = dict(c, due=due, state="planned")
        elif op == "withdraw":
            t = state(self.run, k, "planned")
            expect(not self.pieces(k), "busy")
            t["state"] = "cancelled"
        elif op == "schedule":
            v = get(self.license, k)
            turns = [
                t
                for t in self.run.values()
                if t["state"] != "cancelled" and t["Actor"] == k
            ]
            nxt = min(
                (
                    t["Day"]
                    for t in turns
                    if t["state"] == "planned" and t["Day"] >= self.day
                ),
                default=0,
            )
            return row(k, v["Kind"], v["Day"], v["Units"], self.peak(turns), nxt)
        elif op == "freight":
            new(self.load, k)
            t = state(self.run, r, "planned")
            lane = segment(t)
            truck = self.vehicle[t["Key"]]
            dst = self.terminal[lane["Ref"]]
            expect(kind in ("cold", "dry"), "invalid")
            if kind == "cold":
                expect(
                    all(
                        v["Kind"] == "cold"
                        for v in (dst, self.terminal[lane["Site"]], truck)
                    ),
                    "temperature",
                )
            expect(
                1 <= u <= 10000
                and 1 <= n <= 1000
                and 1 <= tax <= 100000
                and t["due"] <= day <= 365000,
                "invalid",
            )
            expect(
                u <= dst["Units"]
                and u * n + sum(x["weight"] for x in self.pieces(r)) <= truck["Units"],
                "capacity",
            )
            self.load[k] = dict(c, weight=u * n, state="booked", dest=lane["Ref"])
        elif op == "cancel":
            state(self.load, k, "booked")["state"] = "cancelled"
        elif op in ("commit", "reserve", "load", "receive"):
            x = get(self.load, k)
            old, status = dict(
                commit=("booked", "committed"),
                reserve=("committed", "held"),
                load=("held", "loaded"),
                receive=("inspected", "stocked"),
            )[op]
            if x["state"] == status:
                return
            expect(x["state"] == old)
            if op == "reserve":
                move(
                    x,
                    "reserve",
                    Site=segment(self.run[x["Ref"]])["Site"],
                    SKU=x["SKU"],
                    Units=x["Units"],
                )
            if op == "load":
                move(x, "dispatch")
            if op == "receive":
                move(x, "receive", Site=x["dest"], SKU=x["SKU"], Units=x["good"])
            x["state"] = status
        elif op == "depart":
            t = state(self.run, k, "planned")
            expect(a == t["Actor"], "forbidden")
            expect(self.day >= t["Day"], "early")
            expect(segment(t)["open"], "blocked")
            expect(self.vehicle[t["Key"]]["open"], "grounded")
            expect(
                all(
                    y["state"] != "moving" or (y["Actor"] != a and y["Key"] != t["Key"])
                    for y in self.run.values()
                ),
                "busy",
            )
            cargo = self.pieces(k)
            expect(cargo, "empty")
            expect(all(x["state"] == "loaded" for x in cargo), "waiting")
            t.update(state="moving", depart=self.day)
        elif op == "reading":
            new(self.samples, k)
            t = state(self.run, r, "moving")
            expect(t["depart"] <= day <= self.day and -500 <= n <= 800, "invalid")
            self.samples[k] = c
        elif op == "arrive":
            t = state(self.run, k, "moving")
            expect(a != t["Actor"], "forbidden")
            expect(self.day >= t["depart"] + segment(t)["Day"], "early")
            cargo = self.pieces(k)
            if any(x["Kind"] == "cold" for x in cargo):
                expect(self.climate(k)[1] == 1 + self.day - t["depart"], "gap")
            t.update(state="arrived", arrive=self.day, receiver=a)
            for x in cargo:
                x["state"] = "awaiting"
        elif op == "trip":
            t = get(self.run, k)
            rest = (
                ()
                if c.get("Version") == 1
                else (
                    sum(x["weight"] for x in self.pieces(k)),
                    t.get("depart", 0),
                    t.get("arrive", 0),
                    t.get("receiver", "-"),
                )
            )
            return row(
                k, t["Ref"], t["Key"], t["Actor"], t["Day"], t["due"], t["state"], *rest
            )
        elif op == "climate":
            get(self.run, k)
            return row(k, *self.climate(k))
        elif op == "unload":
            x = state(self.load, k, "awaiting")
            t = self.run[x["Ref"]]
            expect(a not in (t["receiver"], t["Actor"]), "forbidden")
            expect(0 <= u <= x["Units"], "invalid")
            expect(self.handling(x["dest"], self.day)[2] >= x["Units"], "capacity")
            x.update(checker=a, discharge=self.day, damaged=u)
            if x["Kind"] == "cold" and self.climate(t["ID"])[2]:
                x["state"] = "quarantined"
            else:
                x.update(
                    good=x["Units"] - u, state="inspected" if u < x["Units"] else "lost"
                )
        elif op == "handling":
            return row(k, *self.handling(k, day))
        elif op == "test":
            x = state(self.load, k, "quarantined")
            t = self.run[x["Ref"]]
            expect(a not in (x["checker"], t["receiver"], t["Actor"]), "forbidden")
            expect(kind in ("salvage", "destroy"), "invalid")
            qty = x["Units"] - x["damaged"] if kind == "salvage" else 0
            x.update(good=qty, state="inspected" if qty else "lost", decision=kind)
        elif op == "cargo":
            x = get(self.load, k)
            return row(
                k,
                x["Ref"],
                x["SKU"],
                x["Units"],
                x["weight"],
                x["state"],
                x.get("damaged", 0),
                x.get("good", 0),
                x.get("discharge", 0),
                x.get("checker", "-"),
                x.get("decision", "-"),
            )
        elif op == "finish":
            t = state(self.run, k, "arrived")
            expect(
                all(x["state"] in ("lost", "stocked") for x in self.pieces(k)),
                "waiting",
            )
            t["state"] = "complete"
        elif op == "cost":
            x = get(self.load, k)
            state(self.run, x["Ref"], "complete")
            expect(x["state"] != "cancelled")
            return row(k, *self.cost(x))
        elif op == "claim":
            new(self.claim, k)
            x = get(self.load, r)
            expect(x["state"] != "cancelled")
            t = state(self.run, x["Ref"], "complete")
            expect(all(j["Ref"] != r for j in self.claim.values()), "duplicate")
            expect(a not in (t["receiver"], t["Actor"]), "forbidden")
            expect(n >= 0, "invalid")
            excess = self.cost(x)[-1] - n
            expect(excess > 0, "excluded")
            expect(self.day <= x["discharge"] + 30, "late")
            self.claim[k] = dict(c, claim=excess, state="filed")
        elif op == "settle":
            v = state(self.claim, k, "filed")
            expect(a != v["Actor"], "forbidden")
            expect(0 <= n <= v["claim"], "invalid")
            v.update(state="settled", insurer=a, paid=n)
        elif op == "economics":
            state(self.run, k, "complete")
            return row(k, *self.economics(k))
        elif op == "seal":
            new(self.books, k)
            get(self.terminal, r)
            rows = [
                self.economics(i)
                for i, t in self.run.items()
                if t["state"] == "complete" and segment(t)["Ref"] == r
            ]
            self.books[k] = (r, self.day, len(rows), *map(sum, zip((0,) * 5, *rows)))
        elif op == "statement":
            values = get(self.books, k)
            return row(k, *(values[:5] if c.get("Version") == 1 else values))
        else:
            raise Reject("unknown")
