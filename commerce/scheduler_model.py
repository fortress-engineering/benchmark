"""Readiness via graph closure. Recompute occupancy from lease evidence."""

from .model import expect, get, new, row, Reject
from collections import Counter

ROUTES = dict(
    payment=("merchant", "send"),
    dock=("merchant", "collect"),
    label=("merchant", "tender"),
    payVendor=("supply", "remit"),
    restock=("supply", "putaway"),
    sale=("sales", "export"),
    repair=("service", "release"),
    produce=("plant", "store"),
    freight=("fleet", "receive"),
    receipt=("subscription", "export"),
    relief=("assurance", "issue"),
    hire=("rental", "settle"),
)


class Scheduler:
    def __init__(self):
        self.today = 1
        self.lanes, self.runs, self.jobs, self.needs = {}, {}, {}, {}
        self.workers, self.leases, self.snapshots = {}, {}, {}

    def lane(self, x):
        return self.runs[x["Ref"]]["Ref"]

    def jobs_in(self, r):
        return [i for i, x in self.jobs.items() if x["Ref"] == r]

    def ancestors(self, i):
        todo = [i]
        seen = set()
        while todo:
            v = todo.pop()
            for key in self.needs[v] - seen:
                seen.add(key)
                todo.append(key)
        return seen

    def plan(self, r):
        remain = set(self.jobs_in(r))
        ancestors = {}
        depth = {}
        successors = Counter()
        while remain:
            batch = [i for i in remain if self.needs[i].isdisjoint(remain)]
            expect(batch, "cycle")
            for i in batch:
                ancestors[i] = self.ancestors(i)
                successors.update(ancestors[i])
                depth[i] = 1 + max((depth[d] for d in self.needs[i]), default=-1)
                remain.remove(i)
        return {
            i: (len(self.needs[i]), len(ancestors[i]), depth[i], successors[i])
            for i in depth
        }

    def blocked(self, i):
        return sum(self.jobs[j]["state"] != "succeeded" for j in self.needs[i])

    def choose(self, a):
        w = get(self.workers, a)
        expect(w["active"] and w["Day"] >= self.today, "forbidden")
        lane = self.lanes[w["Ref"]]
        expect(lane["open"], "paused")
        held = [
            v
            for v in self.leases.values()
            if v["state"] == "active" and self.workers[v["Actor"]]["Ref"] == w["Ref"]
        ]
        expect(all(v["Actor"] != a for v in held), "busy")
        expect(len(held) < lane["Units"], "capacity")
        options = []
        for i, j in self.jobs.items():
            if (
                j["state"] != "waiting"
                or self.lane(j) != w["Ref"]
                or self.runs[j["Ref"]]["state"] != "active"
            ):
                continue
            if (
                w["Kind"] not in ("all", j["Kind"])
                or j["ready"] > self.today
                or self.blocked(i)
            ):
                continue
            score = j["Amount"] + (self.today - j["ready"]) // 3
            options.append((-score, j["ready"], i))
        expect(options, "empty")
        minus, ready, i = min(options)
        return i, -minus, ready

    def execute(self, c, call):
        op, k, r, key, a, kind = [
            c.get(f, "") for f in "Op ID Ref Key Actor Kind".split()
        ]
        u, n, day, tax = [c.get(f, 0) for f in "Units Amount Day Tax".split()]

        def state(records, i, s):
            v = get(records, i)
            expect(v["state"] == s)
            return v

        if op == "advance":
            expect(self.today < day <= 365000, "stale")
            self.today = day
        elif op == "lane":
            new(self.lanes, k)
            expect(
                1 <= u <= 100 and 1 <= day <= 30 and 1 <= n <= 12 and 1 <= tax <= 1000,
                "invalid",
            )
            self.lanes[k] = dict(c, open=True)
        elif op in ("pause", "resume"):
            x = get(self.lanes, k)
            expect(x["open"] == (op == "pause"))
            x["open"] = not x["open"]
        elif op == "run":
            new(self.runs, k)
            get(self.lanes, r)
            self.runs[k] = dict(c, state="draft")
        elif op == "task":
            new(self.jobs, k)
            run = state(self.runs, r, "draft")
            expect(
                kind in ROUTES and 1 <= n <= 100 and self.today <= day <= 365000,
                "invalid",
            )
            jobs = self.jobs_in(r)
            expect(
                all(
                    (self.jobs[i]["Kind"], self.jobs[i]["Key"]) != (kind, key)
                    for i in jobs
                ),
                "duplicate",
            )
            expect(len(jobs) < self.lanes[run["Ref"]]["Tax"], "limit")
            self.jobs[k] = dict(c, state="waiting", ready=day, attempts=0, redrives=0)
            self.needs[k] = set()
        elif op in ("depend", "detach"):
            x, y = get(self.jobs, k), get(self.jobs, r)
            state(self.runs, x["Ref"], "draft")
            expect(x["Ref"] == y["Ref"], "mismatch")
            if op == "depend":
                new(self.needs[k], r)
                expect(k != r and k not in self.ancestors(r), "cycle")
                self.needs[k].add(r)
            else:
                expect(r in self.needs[k], "missing")
                self.needs[k].remove(r)
        elif op == "plan":
            get(self.runs, k)
            return {i: row(i, *data)[i] for i, data in self.plan(k).items()}
        elif op == "publish":
            v = state(self.runs, k, "draft")
            expect(a == v["Actor"], "forbidden")
            expect(self.jobs_in(k), "empty")
            v["state"] = "active"
        elif op == "cancel":
            t = get(self.runs, k)
            expect(t["state"] in ("draft", "active"))
            expect(a == t["Actor"], "forbidden")
            jobs = [self.jobs[i] for i in self.jobs_in(k)]
            expect(all(j["state"] != "leased" for j in jobs), "busy")
            for j in jobs:
                if j["state"] != "succeeded":
                    j["state"] = "cancelled"
            t["state"] = "cancelled"
        elif op == "progress":
            v = get(self.runs, k)
            stats = Counter(self.jobs[i]["state"] for i in self.jobs_in(k))
            extra = (
                ()
                if c.get("Version") == 1
                else tuple(
                    stats[x]
                    for x in ("waiting", "leased", "dead", "succeeded", "cancelled")
                )
            )
            return row(k, v["Ref"], v["Actor"], v["state"], *extra)
        elif op == "register":
            new(self.workers, k)
            get(self.lanes, r)
            expect(
                (kind in ROUTES or kind == "all") and self.today <= day <= 365000,
                "invalid",
            )
            self.workers[k] = dict(c, active=True)
        elif op in ("suspend", "reinstate"):
            w = get(self.workers, k)
            expect(w["active"] == (op == "suspend"))
            w["active"] = not w["active"]
        elif op == "next":
            return row(k, *self.choose(k))
        elif op == "claim":
            new(self.leases, k)
            j = get(self.jobs, r)
            expect(self.choose(a)[0] == r, "priority")
            end = min(
                self.today + self.lanes[self.lane(j)]["Day"] - 1, self.workers[a]["Day"]
            )
            self.leases[k] = dict(
                c, state="active", start=self.today, end=end, renewed=0
            )
            j.update(state="leased", attempts=j["attempts"] + 1, lease=k, worker=a)
        elif op in ("renew", "deliver", "fail", "reap"):
            x = get(self.leases, k)
            if op == "deliver" and x["state"] == "done" and a == x["Actor"]:
                return
            expect(x["state"] == "active")
            j = self.jobs[x["Ref"]]
            lane = self.lanes[self.lane(j)]
            worker = self.workers[x["Actor"]]
            if op == "reap":
                expect(self.today > x["end"], "early")
            else:
                expect(a == x["Actor"], "forbidden")
                expect(self.today <= x["end"], "expired")
                expect(worker["active"], "forbidden")
            if op == "renew":
                expect(not x["renewed"], "limit")
                end = min(worker["Day"], x["end"] + lane["Day"])
                expect(end > x["end"], "horizon")
                x.update(end=end, renewed=1)
                return
            if op == "deliver":
                call(c, *ROUTES[j["Kind"]], ID=j["Key"])
                j["state"] = "succeeded"
                if all(
                    self.jobs[i]["state"] == "succeeded" for i in self.jobs_in(j["Ref"])
                ):
                    self.runs[j["Ref"]]["state"] = "complete"
                result = "done"
            else:
                if op == "fail":
                    expect(kind in ("transient", "permanent"), "invalid")
                result = "expired" if op == "reap" else kind
                if result == "permanent" or j["attempts"] >= lane["Amount"]:
                    j["state"] = "dead"
                else:
                    j.update(
                        state="waiting",
                        ready=self.today + min(30, 2 ** (j["attempts"] - 1)),
                    )
            j.pop("lease")
            x.update(state=result, finish=self.today)
        elif op == "redrive":
            j = state(self.jobs, k, "dead")
            t = state(self.runs, j["Ref"], "active")
            expect(a not in (t["Actor"], j["worker"]), "forbidden")
            expect(self.today <= day <= 365000, "invalid")
            j.update(state="waiting", ready=day, attempts=0, redrives=j["redrives"] + 1)
        elif op == "job":
            j = get(self.jobs, k)
            extra = (
                ()
                if c.get("Version") == 1
                else (j["ready"], j["attempts"], j["redrives"], j.get("lease", "-"))
            )
            return row(
                k, j["Ref"], j["Kind"], j["Key"].replace("P:", "P~"), j["state"], *extra
            )
        elif op == "lease":
            lease = get(self.leases, k)
            return row(
                k,
                lease["Ref"],
                lease["Actor"],
                lease["start"],
                lease["end"],
                lease["renewed"],
                lease["state"],
                lease.get("finish", 0),
            )
        elif op == "impact":
            j = get(self.jobs, k)
            return {
                i: row(i, self.jobs[i]["state"], data[2], self.blocked(i))[i]
                for i, data in self.plan(j["Ref"]).items()
                if k in self.ancestors(i)
            }
        elif op == "snapshot":
            new(self.snapshots, k)
            get(self.lanes, r)
            leases = [
                v for v in self.leases.values() if self.workers[v["Actor"]]["Ref"] == r
            ]
            statuses = Counter(v["state"] for v in leases)
            occupied = sum(
                v["finish"] - v["start"] + 1 for v in leases if "finish" in v
            )
            dead = sum(
                v["state"] == "dead" and self.lane(v) == r for v in self.jobs.values()
            )
            self.snapshots[k] = (
                r,
                self.today,
                len(leases),
                statuses["active"],
                statuses["expired"],
                statuses["permanent"] + statuses["transient"],
                statuses["done"],
                occupied,
                dead,
            )
        elif op == "history":
            v = get(self.snapshots, k)
            return row(k, *(v[:7] if c.get("Version") == 1 else v))
        else:
            raise Reject("unknown")
