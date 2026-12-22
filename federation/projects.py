"""Precedence constraints, baseline control and asset subledger reference."""

from graphlib import TopologicalSorter, CycleError
from types import SimpleNamespace as Fact
from commerce.model import get, new, expect, Reject
from .oracle import fields, row, valid, positive


def find(items, key, states):
    item = get(items, key)
    expect(item.status in states.split())
    return item


class Project:
    def __init__(self):
        self.today = 1
        self.jobs = {}
        self.tasks = {}
        self.costs = {}
        self.changes = {}

    def graph(self, project):
        return {i: t.prior for i, t in self.tasks.items() if t.ref == project}

    def dates(self, project, start):
        graph = self.graph(project)
        order = list(TopologicalSorter(graph).static_order())
        finish = {}
        latest = {}
        for i in order:
            finish[i] = (
                max([start - 1] + [finish[j] for j in graph[i]])
                + self.tasks[i].duration
            )
        for i in reversed(order):
            latest[i] = (
                min(
                    [self.jobs[project].due + 1]
                    + [latest[j] for j, edges in graph.items() if i in edges]
                )
                - self.tasks[i].duration
            )
        return {
            i: (
                finish[i] - self.tasks[i].duration + 1,
                finish[i],
                latest[i],
                latest[i] - finish[i] + self.tasks[i].duration - 1,
            )
            for i in order
        }

    def paid(self, activity):
        return sum(cost for ref, _, cost in self.costs.values() if ref == activity)

    def authorized(self, i):
        return sum(self.tasks[j].budget for j in self.jobs[i].dates)

    def step(self, c, call):
        o, i, a, n, x, d, t = c.Op, c.ID, c.Actor, c.Amount, c.Ref, c.Day, c.Kind
        if o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d
        elif o == "charter":
            new(self.jobs, i)
            valid(positive(n) and self.today <= d <= 365000)
            company, _, _, state = call("charter", "unit", ID=c.Site)[c.Site].split(":")
            expect(state == "active")
            self.jobs[i] = Fact(
                company=company,
                unit=c.Site,
                manager=a,
                budget=n,
                due=d,
                status="defining",
                dates={},
            )

        elif o == "task":
            new(self.tasks, i)
            find(self.jobs, x, "defining")
            valid(
                t in ("labor", "materials", "external")
                and 1 <= c.Units <= 3650
                and positive(n)
            )
            self.tasks[i] = Fact(
                ref=x,
                kind=t,
                duration=c.Units,
                original=n,
                budget=n,
                status="unstarted",
                prior=set(),
                percent=0,
                lead="",
                start=0,
                end=0,
            )
        elif o in ("precede", "detach"):
            left, right = (
                find(self.tasks, j, "unstarted")
                if o == "precede"
                else get(self.tasks, j)
                for j in (i, x)
            )
            expect(left.ref == right.ref, "mismatch")
            find(self.jobs, left.ref, "defining")
            if o == "precede":
                new(left.prior, x)
                left.prior.add(x)
                try:
                    TopologicalSorter(self.graph(left.ref)).prepare()
                except CycleError:
                    raise Reject("cycle")
            else:
                expect(x in left.prior, "missing")
                left.prior.remove(x)
        elif o in ("plan", "freeze"):
            v = find(self.jobs, i, "defining")
            valid(self.today <= d <= 365000)
            dates = self.dates(i, d)
            if o == "plan":
                return {key: fields(*values) for key, values in dates.items()}
            expect(dates, "empty")
            expect(sum(self.tasks[j].budget for j in dates) <= v.budget, "budget")
            expect(min(data[-1] for data in dates.values()) >= 0, "late")
            v.status, v.dates, v.start = "scheduled", dates, d
        elif o == "project":
            v = get(self.jobs, i)
            return row(
                i,
                v.unit,
                v.company,
                v.manager,
                v.budget,
                v.due,
                v.status,
                self.authorized(i),
            )
        elif o == "release":
            v = find(self.jobs, i, "scheduled")
            expect(a != v.manager, "separation")
            call(
                "charter",
                "sign",
                ID=i,
                Ref=x,
                Actor=a,
                Site=v.unit,
                Key="project",
                Kind="procure",
                Amount=self.authorized(i),
            )
            v.status = "delivering"

        elif o in ("baseline", "report"):
            v = get(self.jobs, i)
            expect(v.status != "defining")
            if o == "baseline":
                return {key: fields(*values) for key, values in v.dates.items()}
            day = v.end if v.status in ("closed", "archived") else self.today
            planned = sum(
                self.tasks[j].original
                for j, window in v.dates.items()
                if window[1] <= day
            )
            earned = sum(
                self.tasks[j].budget * self.tasks[j].percent // 100 for j in v.dates
            )
            actual = sum(self.paid(j) for j in v.dates)
            return row(i, planned, earned, actual, earned - planned, earned - actual)
        elif o == "start":
            u = find(self.tasks, i, "unstarted")
            v = find(self.jobs, u.ref, "delivering")
            expect(self.today >= v.dates[i][0], "early")
            expect(all(0 < self.tasks[j].end < self.today for j in u.prior), "blocked")
            u.status, u.lead, u.start = "running", a, self.today
        elif o == "update":
            u = find(self.tasks, i, "running")
            expect(a == u.lead, "denied")
            expect(c.Units > u.percent, "stale")
            valid(c.Units <= 100)
            u.percent = c.Units
            if c.Units == 100:
                u.status = "ready"
        elif o == "check":
            u = find(self.tasks, i, "ready")
            expect(a not in (u.lead, self.jobs[u.ref].manager), "separation")
            valid(t in ("pass", "rework"))
            if t == "pass":
                u.status, u.end = "accepted", self.today
            else:
                u.status, u.percent = "running", 50
        elif o == "activity":
            u = get(self.tasks, i)
            return row(
                i,
                u.ref,
                u.kind,
                u.duration,
                u.budget,
                u.status,
                u.lead,
                u.start,
                u.percent,
                u.end,
                self.paid(i),
            )
        else:
            return self.settle(c, call)

    def settle(self, c, call):
        i, x, k, a, o = c.ID, c.Ref, c.Key, c.Actor, c.Op
        if o == "post":
            new(self.costs, i)
            u = find(self.tasks, x, "running ready")
            expect(
                all(
                    key != k or self.tasks[j].kind != u.kind
                    for j, key, _ in self.costs.values()
                ),
                "duplicate",
            )
            peer = {
                "labor": ("roster", "record"),
                "materials": ("plant", "entry"),
                "external": ("treasury", "wire"),
            }[u.kind]
            values = call(*peer, ID=k)[k].split(":")
            if u.kind == "labor":
                expect(values[3] == self.jobs[u.ref].company, "mismatch")
                charge = int(values[7]) * (int(values[6]) - int(values[5]))
            elif u.kind == "materials":
                charge = int(values[5]) + int(values[6])
            else:
                expect(values[7] == "final", "waiting")
                charge = int(values[1]) + int(values[2])
            valid(positive(charge))
            expect(self.paid(x) + charge <= u.budget, "budget")
            self.costs[i] = x, k, charge
        elif o == "cost":
            return row(i, *get(self.costs, i))
        elif o == "change":
            new(self.changes, i)
            u = find(self.tasks, x, "unstarted running")
            v = find(self.jobs, u.ref, "delivering")
            expect(a == v.manager, "denied")
            valid(positive(c.Amount))
            self.changes[i] = Fact(
                ref=x, budget=u.budget, amount=c.Amount, status="proposed"
            )
        elif o == "variation":
            v = get(self.changes, i)
            return row(i, v.ref, v.budget, v.amount, v.status)

        elif o == "decide":
            m = find(self.changes, i, "proposed")
            u = self.tasks[m.ref]
            v = self.jobs[u.ref]
            expect(a != v.manager, "separation")
            valid(c.Kind in ("deny", "accept"))
            if c.Kind == "deny":
                m.status = "denied"
            else:
                expect(
                    u.status in ("unstarted", "running") and v.status == "delivering"
                )
                expect(u.budget == m.budget, "stale")
                expect(self.authorized(u.ref) + m.amount <= v.budget, "budget")
                u.budget += m.amount
                m.status = "approved"
        elif o == "close":
            v = find(self.jobs, i, "delivering")
            expect(
                all(self.tasks[j].status == "accepted" for j in v.dates), "incomplete"
            )
            expect(
                all(
                    m.status != "proposed" or m.ref not in v.dates
                    for m in self.changes.values()
                ),
                "pending",
            )
            v.status, v.end = "closed", self.today
        elif o == "certificate":
            v = find(self.jobs, i, "closed archived")
            return row(
                i,
                v.company,
                v.unit,
                v.start,
                v.end,
                v.budget,
                sum(self.paid(j) for j in v.dates),
                *([] if c.Version == 1 else [v.manager]),
            )
        elif o == "archive":
            find(self.jobs, i, "closed").status = "archived"
        else:
            raise Reject("unknown")


class Assets:
    def __init__(self):
        self.month = 1
        self.assets = {}
        self.parts = {}
        self.adjustments = {}
        self.seals = {}

    def parts_of(self, i):
        return [p for p in self.parts.values() if p.ref == i and p.status != "removed"]

    def pending(self, i):
        return any(
            m.ref == i and m.status == "proposed" for m in self.adjustments.values()
        )

    def amount(self, p, elapsed):
        base, prior = p.segment
        return (base - p.residual) * (elapsed - prior) // (p.life - prior)

    def charge(self, p, offset):
        n = len(p.charges) + offset
        return self.amount(p, n + 1) - self.amount(p, n)

    def step(self, c, call):
        o, i, x, n, a, d = c.Op, c.ID, c.Ref, c.Amount, c.Actor, c.Day
        if o == "acquire":
            new(self.assets, i)
            expect(all(v.ref != x for v in self.assets.values()), "duplicate")
            co, unit, _, _, _, cost, manager = call("project", "certificate", ID=x)[
                x
            ].split(":")
            expect(manager != a, "separation")
            expect(int(cost) > 0, "empty")
            self.assets[i] = Fact(
                company=co,
                unit=unit,
                cost=int(cost),
                actor=a,
                ref=x,
                status="building",
                month=0,
            )
        elif o == "component":
            new(self.parts, i)
            v = find(self.assets, x, "building")
            valid(positive(n) and 0 <= c.Tax < n and 1 <= c.Units <= 600)
            expect(n + sum(j.cost for j in self.parts_of(x)) <= v.cost, "excess")
            self.parts[i] = Fact(
                ref=x,
                cost=n,
                residual=c.Tax,
                life=c.Units,
                status="staged",
                book=0,
                charges={},
                segment=(n, 0),
                impaired=0,
            )
        elif o == "remove":
            find(self.parts, i, "staged").status = "removed"

        elif o == "activate":
            v = find(self.assets, i, "building")
            pieces = self.parts_of(i)
            expect(sum(p.cost for p in pieces) == v.cost, "incomplete")
            expect(a != v.actor, "separation")
            call(
                "charter",
                "sign",
                ID=i,
                Ref=c.Key,
                Actor=a,
                Site=v.unit,
                Key="assets",
                Kind="procure",
                Amount=v.cost,
            )
            v.status, v.month = "active", self.month
            for piece in pieces:
                piece.status, piece.book = "service", piece.cost
        elif o == "register":
            v = get(self.assets, i)
            return row(i, v.ref, v.company, v.unit, v.cost, v.actor, v.status, v.month)
        elif o == "part":
            p = get(self.parts, i)
            accumulated = sum(charge for _, charge, _ in p.charges.values())
            return row(
                i,
                p.ref,
                p.cost,
                p.residual,
                p.life,
                p.status,
                p.book,
                len(p.charges),
                *([] if c.Version == 1 else [accumulated, p.impaired]),
            )
        elif o == "charge":
            p = find(self.parts, i, "service")
            expect(self.month not in p.charges)
            expect(not self.pending(i), "pending")
            amount = self.charge(p, 0)
            p.charges[self.month] = p.book, amount, p.book - amount
            p.book -= amount
            if len(p.charges) == p.life:
                p.status = "mature"
        elif o == "detail":
            p = get(self.parts, i)
            valid(1 <= d <= 1200)
            return row(i, *get(p.charges, d))
        elif o == "undo":
            p = find(self.parts, i, "service mature")
            original = get(p.charges, self.month)[0]
            expect(self.assets[p.ref].actor == a, "denied")
            del p.charges[self.month]
            p.status, p.book = "service", original
        elif o == "schedule":
            p = find(self.parts, i, "service mature")
            base = self.month + int(self.month in p.charges)
            return {
                str(base + j): str(self.charge(p, j))
                for j in range(min(1201 - base, p.life - len(p.charges)))
            }
        else:
            return self.reassess(c)

    def reassess(self, c):
        i, x, a, n, o = c.ID, c.Ref, c.Actor, c.Amount, c.Op
        if o == "assess":
            new(self.adjustments, i)
            p = find(self.parts, x, "service")
            expect(self.month not in p.charges, "posted")
            expect(not self.pending(x), "pending")
            expect(self.assets[p.ref].actor == a, "denied")
            valid(p.residual <= n <= p.book and 1 <= c.Units <= 600 - len(p.charges))
            self.adjustments[i] = Fact(
                ref=x, month=self.month, book=n, life=c.Units, status="proposed", loss=0
            )
        elif o == "decide":
            m = find(self.adjustments, i, "proposed")
            p = self.parts[m.ref]
            expect(a != self.assets[p.ref].actor, "separation")
            valid(c.Kind in ("approve", "reject"))
            m.status = "approved" if c.Kind == "approve" else "rejected"
            if m.status == "approved":
                m.loss = p.book - m.book
                p.impaired += m.loss
                p.book = m.book
                p.segment = m.book, len(p.charges)
                p.life = len(p.charges) + m.life
        elif o == "assessment":
            m = get(self.adjustments, i)
            return row(i, m.ref, m.month, m.book, m.life, m.status, m.loss)
        elif o == "dispose":
            p = find(self.parts, i, "service mature")
            expect(self.month not in p.charges, "posted")
            expect(not self.pending(i), "pending")
            v = self.assets[p.ref]
            expect(a != v.actor, "separation")
            valid(0 <= n <= 1000000)
            p.sale = self.month, a, n, n - p.book
            p.status = "disposed"
            if all(j.status == "disposed" for j in self.parts_of(p.ref)):
                v.status = "retired"
        elif o == "sale":
            return row(i, *find(self.parts, i, "disposed").sale)
        elif o == "statement":
            return row(i, *get(self.seals, i))
        elif o == "current":
            return row("month", self.month)

        elif o == "close":
            new(self.seals, i)
            expect(
                all(m.status != "proposed" for m in self.adjustments.values()),
                "pending",
            )
            parts = [
                p for p in self.parts.values() if p.status in ("service", "mature")
            ]
            expect(
                all(p.status == "mature" or self.month in p.charges for p in parts),
                "incomplete",
            )
            expect(self.month < 1200, "limit")
            gross = sum(p.cost for p in parts)
            expense = sum(
                p.charges[self.month][1] for p in parts if self.month in p.charges
            )
            loss = sum(
                m.loss for m in self.adjustments.values() if m.month == self.month
            )
            carrying = sum(p.book for p in parts)
            gain = sum(
                p.sale[-1]
                for p in self.parts.values()
                if p.status == "disposed" and p.sale[0] == self.month
            )
            self.seals[i] = self.month, gross, expense, loss, carrying, gain
            self.month += 1
        else:
            raise Reject("unknown")
