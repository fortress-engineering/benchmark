"""Expected lending cashflows and inter-book exception control."""

from types import SimpleNamespace as Fact
from commerce.model import get, new, expect, Reject
from .oracle import fields, row, valid, positive


def status(table, key, states):
    item = get(table, key)
    expect(item.status in states.split())
    return item


class Factor:
    def __init__(self):
        self.today = 1
        self.lines = {}
        self.caps = {}
        self.loans = {}
        self.recoveries = {}

    def committed(self, fn):
        return sum(
            v.due_principal
            for v in self.loans.values()
            if fn(v) and v.status in ("approved", "live", "overdue", "disputed")
        )

    def facility(self, key):
        return self.committed(lambda v: self.caps[v.cap].line == key)

    def exposure(self, key):
        return self.committed(lambda v: v.cap == key)

    def available(self, wire):
        expect(
            all(v.wire != wire for v in self.loans.values())
            and all(e[2] != wire for e in self.recoveries.values()),
            "duplicate",
        )

    def step(self, c, call):
        i, x, k, d, a, n, t, u, o = (
            c.ID,
            c.Ref,
            c.Key,
            c.Day,
            c.Actor,
            c.Amount,
            c.Tax,
            c.Units,
            c.Op,
        )
        if o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d
        elif o == "line":
            new(self.lines, i)
            valid(positive(n) and 1 <= u <= 9000 and 0 <= t <= 100)
            company, _, _, state = call("charter", "unit", ID=c.Site)[c.Site].split(":")
            expect(state == "active")
            self.lines[i] = Fact(
                unit=c.Site,
                company=company,
                owner=a,
                limit=n,
                margin=u,
                rate=t,
                status="available",
            )
        elif o == "freeze":
            status(self.lines, i, "available").status = "frozen"
        elif o == "thaw":
            status(self.lines, i, "frozen").status = "available"

        elif o == "revise":
            f = status(self.lines, i, "available")
            valid(positive(n) and 1 <= u <= 9000 and 0 <= t <= 100)
            expect(self.facility(i) <= n, "limit")
            f.limit, f.margin, f.rate = n, u, t
        elif o == "cap":
            new(self.caps, i)
            status(self.lines, x, "available")
            expect(
                all((v.line, v.buyer) != (x, k) for v in self.caps.values()),
                "duplicate",
            )
            valid(positive(n))
            self.caps[i] = Fact(line=x, buyer=k, limit=n)
        elif o == "adjust":
            v = get(self.caps, i)
            valid(positive(n))
            expect(self.exposure(i) <= n, "exposure")
            v.limit = n
        elif o == "facility":
            f = get(self.lines, i)
            return row(
                i,
                f.unit,
                f.company,
                f.owner,
                f.limit,
                f.margin,
                f.rate,
                f.status,
                self.facility(i),
            )
        elif o == "debtor":
            v = get(self.caps, i)
            return row(i, v.line, v.buyer, v.limit, self.exposure(i))
        elif o == "application":
            new(self.loans, i)
            cap = get(self.caps, x)
            f = status(self.lines, cap.line, "available")
            expect(
                all(
                    v.invoice != k or v.status in ("withdrawn", "declined")
                    for v in self.loans.values()
                ),
                "duplicate",
            )
            expect(a != f.owner, "separation")
            _, buyer, _, base, due, _, paid, _, state = call(
                "sales", "receivable", ID=k
            )[k].split(":")
            expect(buyer == cap.buyer, "mismatch")
            balance = int(base) - int(paid)
            expect(state == "open" and balance > 0, "settled")
            expect(int(due) > self.today, "late")
            valid(positive(balance))
            maximum = balance * f.margin // 10000
            expect(maximum, "small")
            self.loans[i] = Fact(
                cap=x,
                invoice=k,
                actor=a,
                base=int(base),
                paid=int(paid),
                due=int(due),
                margin=f.margin,
                rate=f.rate,
                maximum=maximum,
                status="proposed",
                principal=0,
                wire="",
                start=0,
                due_principal=0,
                observed=int(paid),
                fee=0,
                last=0,
                surplus=0,
                loss=0,
            )

        elif o in ("decline", "withdraw", "approve", "fund", "loan"):
            v = get(self.loans, i)
            cap = self.caps[v.cap]
            f = self.lines[cap.line]
            if o == "loan":
                extra = [] if c.Version == 1 else [v.principal, v.wire, v.start]
                return row(
                    i,
                    v.cap,
                    v.invoice,
                    v.actor,
                    v.base,
                    v.paid,
                    v.due,
                    v.margin,
                    v.rate,
                    v.maximum,
                    v.status,
                    *extra,
                )
            if o == "withdraw":
                expect(v.status in ("proposed", "approved"))
                expect(v.actor == a, "denied")
                v.status = "withdrawn"
            elif o == "fund":
                expect(v.status == "approved")
                self.available(x)
                reply = call("treasury", "wire", ID=x)[x].split(":")
                expect(reply[7] == "final", "waiting")
                expect(int(reply[1]) == v.principal, "mismatch")
                v.start = v.last = self.today
                v.wire, v.status = x, "live"
            else:
                expect(v.status == "proposed")
                expect(a == f.owner, "denied")
                if o == "decline":
                    v.status = "declined"
                    return
                expect(f.status == "available")
                expect(self.today < v.due, "late")
                valid(0 < n <= v.maximum)
                expect(n + self.facility(cap.line) <= f.limit, "limit")
                expect(n + self.exposure(v.cap) <= cap.limit, "exposure")
                call(
                    "charter",
                    "sign",
                    ID=i,
                    Actor=a,
                    Ref=x,
                    Site=f.unit,
                    Key="factor",
                    Kind="release",
                    Amount=n,
                )
                v.status, v.principal, v.due_principal = "approved", n, n
        else:
            return self.collect(c, call)

    def fees(self, v):
        return v.fee + (self.today - v.last) * (
            (v.due_principal * v.rate + 5000) // 10000
        )

    def collect(self, c, call):
        o, i, x, k, a = c.Op, c.ID, c.Ref, c.Key, c.Actor
        if o in ("collect", "recourse"):
            new(self.recoveries, i)
            v = status(self.loans, x, "live overdue" if o == "collect" else "overdue")
            if o == "collect":
                data = call("sales", "receivable", ID=v.invoice)[v.invoice].split(":")
                expect(
                    int(data[3]) == v.base and self.caps[v.cap].buyer == data[1],
                    "mismatch",
                )
                amount = int(data[6]) - v.observed
                expect(amount > 0, "unchanged")
                v.observed += amount
                wire = ""
            else:
                self.available(k)
                data = call("treasury", "wire", ID=k)[k].split(":")
                expect(data[7] == "final", "waiting")
                wire, amount = k, int(data[1])
            accrued = self.fees(v)
            fee = min(amount, accrued)
            principal = min(v.due_principal, amount - fee)
            surplus = amount - fee - principal
            self.recoveries[i] = x, self.today, wire, amount, fee, principal, surplus
            v.due_principal -= principal
            v.fee = accrued - fee
            v.surplus += surplus
            v.last = self.today
            if not (v.due_principal or v.fee):
                v.status = "repaid"
        elif o == "recovery":
            return row(i, *get(self.recoveries, i))
        elif o == "exposure":
            v = get(self.loans, i)
            expect(v.start)
            return row(i, v.due_principal, self.fees(v), v.observed, v.surplus, v.loss)
        elif o == "age":
            v = status(self.loans, i, "live")
            expect(self.today > v.due, "early")
            v.status = "overdue"
        elif o == "release":
            status(self.loans, i, "repaid").status = "released"

        elif o in ("contest", "uphold", "writeoff"):
            v = status(self.loans, i, "overdue" if o == "contest" else "disputed")
            owner = self.lines[self.caps[v.cap].line].owner
            if o == "writeoff":
                expect(a not in (v.actor, owner), "separation")
                expect(self.today > v.due + 30, "early")
                v.loss = v.due_principal + self.fees(v)
                v.fee = v.due_principal = 0
                v.status = "writtenoff"
            else:
                expect(a == (v.actor if o == "contest" else owner), "denied")
                v.status = "disputed" if o == "contest" else "overdue"
        elif o == "portfolio":
            get(self.lines, i)
            return {
                j: fields(
                    self.caps[v.cap].buyer,
                    v.status,
                    v.due_principal,
                    self.fees(v),
                    v.loss,
                )
                for j, v in self.loans.items()
                if self.caps[v.cap].line == i and v.start
            }
        else:
            raise Reject("unknown")


class Control:
    def __init__(self):
        self.day = 1
        self.period = 1
        self.pending = ""
        self.statements = {}
        self.proofs = {}
        self.cases = {}
        self.tickets = {}
        self.periods = {}

    def amounts(self, i):
        values = [
            v.amount
            for v in self.proofs.values()
            if v.status == "accepted" and v.ref == i
        ]
        return len(values), sum(values), sum(values) - self.statements[i].principal

    def matched(self, i):
        count, _, variance = self.amounts(i)
        return count == 1 and variance == 0

    def step(self, c, call):
        i, x, k, a, t, o, d = c.ID, c.Ref, c.Key, c.Actor, c.Kind, c.Op, c.Day
        if o == "import":
            new(self.statements, i)
            expect(not self.pending, "pending")
            wire = call("treasury", "wire", ID=i)[i].split(":")
            expect(wire[7] == "final", "waiting")
            self.statements[i] = Fact(
                period=self.period,
                facility=wire[0],
                principal=int(wire[1]),
                maker=wire[4],
                actor=a,
                status="unmatched",
            )
        elif o == "evidence":
            new(self.proofs, i)
            s = status(self.statements, x, "unmatched matched flagged investigating")
            expect(s.actor == a, "denied")
            feeds = {
                "payroll": ("payroll", "payment"),
                "duty": ("customs", "payment"),
                "advance": ("factor", "loan"),
                "recourse": ("factor", "recovery"),
            }
            valid(t in feeds)
            expect(
                all((v.kind, v.key) != (t, k) for v in self.proofs.values()),
                "duplicate",
            )
            data = call(*feeds[t], ID=k)[k].split(":")

            if t == "payroll":
                expect(data[3] == "paid", "waiting")
                wire, amount = data[4], data[2]
            elif t == "duty":
                wire, amount = data[1:3]
            elif t == "advance":
                expect(data[11] != "-", "waiting")
                wire, amount = data[11], data[10]
            else:
                wire, amount = data[2:4]
            expect(wire == x, "mismatch")
            self.proofs[i] = Fact(
                ref=x, kind=t, key=k, amount=int(amount), status="accepted", reviewer=""
            )
            if s.status != "investigating":
                s.status = "matched" if self.matched(x) else "flagged"
        elif o == "statement":
            s = get(self.statements, i)
            return row(
                i,
                s.period,
                s.facility,
                s.principal,
                s.maker,
                s.actor,
                s.status,
                *self.amounts(i),
            )
        elif o == "proof":
            v = get(self.proofs, i)
            return row(i, v.ref, v.kind, v.key, v.amount, v.status, v.reviewer)
        elif o == "open":
            new(self.cases, i)
            s = status(self.statements, x, "flagged unmatched")
            expect(a not in (s.maker, s.actor), "separation")
            valid(1 <= d <= 30)
            self.cases[i] = Fact(
                ref=x, actor=a, due=self.day + d, status="open", past=[a]
            )
            s.status = "investigating"
        elif o == "advance":
            expect(d > self.day, "stale")
            valid(d <= 365000)
            self.day = d
        elif o == "escalate":
            v = status(self.cases, i, "open")
            s = self.statements[v.ref]
            expect(self.day > v.due, "early")
            expect(a not in (s.maker, s.actor, v.actor), "separation")
            v.past.append(a)
            v.actor, v.status = a, "escalated"

        elif o in ("reject", "resolve"):
            v = status(self.cases, i, "open escalated")
            expect(a == v.actor, "denied")
            if o == "reject":
                p = status(self.proofs, x, "accepted")
                expect(p.ref == v.ref, "mismatch")
                p.status, p.reviewer = "rejected", a
            else:
                expect(self.matched(v.ref), "variance")
                v.status = "resolved"
                self.statements[v.ref].status = "matched"
        elif o == "case":
            v = get(self.cases, i)
            return row(i, v.ref, v.actor, v.due, v.status)
        elif o == "action":
            p = status(self.proofs, i, "rejected")
            s = self.statements[p.ref]
            expect(a not in (p.reviewer, s.actor), "separation")
            new(self.tickets, x)
            self.tickets[x] = i, a, s.period
            p.status = "referred"
        elif o == "ticket":
            return row(i, *get(self.tickets, i))
        elif o == "approve":
            s = status(self.statements, i, "matched")
            expect(
                a not in (s.maker, s.actor)
                and all(a not in v.past for v in self.cases.values() if v.ref == i),
                "separation",
            )
            expect(
                all(p.status != "rejected" for p in self.proofs.values() if p.ref == i),
                "remedy",
            )
            s.status = "verified"
        elif o == "queue":
            return {
                j: fields(v.ref, v.due, max(0, self.day - v.due))
                for j, v in self.cases.items()
                if v.status != "resolved"
            }
        else:
            return self.close(c, call)

    def close(self, c, call):
        i, o, a = c.ID, c.Op, c.Actor
        current = [s for s in self.statements.values() if s.period == self.period]
        if o == "propose":
            new(self.periods, i)
            expect(not self.pending, "pending")
            expect(current, "empty")
            expect(all(s.status == "verified" for s in current), "incomplete")
            self.periods[i] = Fact(
                period=self.period,
                actor=a,
                count=len(current),
                corrections=sum(d == self.period for _, _, d in self.tickets.values()),
                gross=sum(s.principal for s in current),
                status="proposed",
            )
            self.pending = i
        elif o == "abandon":
            p = status(self.periods, i, "proposed")
            expect(a == p.actor, "denied")
            p.status = "abandoned"
            self.pending = ""
        elif o == "seal":
            p = status(self.periods, i, "proposed")
            expect(a != p.actor and all(a != s.actor for s in current), "separation")
            call(
                "charter",
                "sign",
                ID=i,
                Actor=a,
                Ref=c.Ref,
                Site=c.Site,
                Key="control",
                Kind="audit",
                Amount=p.count,
            )
            p.status = "sealed"
            self.period += 1
            self.pending = ""
        elif o == "register":
            p = get(self.periods, i)
            return row(i, p.period, p.actor, p.count, p.corrections, p.gross, p.status)
        elif o == "period":
            return row("current", self.period, self.day, self.pending)
        elif o == "history":
            p = status(self.periods, i, "sealed")
            return {
                j: fields(v.ref, v.kind, v.amount, v.status)
                for j, v in self.proofs.items()
                if self.statements[v.ref].period == p.period
            }
        else:
            raise Reject("unknown")
