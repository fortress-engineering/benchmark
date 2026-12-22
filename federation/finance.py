"""Independently derive all consumption and settlement values from signatures and wire outcomes."""

from types import SimpleNamespace as Record
from commerce.model import expect, new, get, Reject
from .oracle import valid, positive, fields, row


class Calendar:
    today = 1

    def advance(self, d):
        expect(d > self.today, "stale")
        valid(d <= 365000)
        self.today = d


class Charter(Calendar):
    version = 1
    roles = set(
        "release receive inspect procure report employ ship refund audit".split()
    )

    def __init__(self):
        self.firms = {}
        self.units = {}
        self.permits = {}
        self.receipts = {}

    def charges(self, i):
        return {
            k: r
            for k, r in self.receipts.items()
            if r.permit == i or self.permits[r.permit].parent == i
        }

    def spent(self, i):
        return sum(r.amount for r in self.charges(i).values())

    def step(self, c, call):
        op, i, x, k, a, n, d = c.Op, c.ID, c.Ref, c.Key, c.Actor, c.Amount, c.Day

        def active(index, key):
            item = get(index, key)
            expect(item.status == "active")
            return item

        if op == "company":
            new(self.firms, i)
            self.firms[i] = Record(owner=a, currency=c.Kind, status="active")
        elif op == "branch":
            new(self.units, i)
            firm = active(self.firms, x)
            expect(a != firm.owner, "separation")
            valid(positive(n))
            self.units[i] = Record(company=x, boss=a, cap=n, status="active")
        elif op in ("freeze", "thaw", "firm"):
            f = get(self.firms, i)
            if op == "firm":
                return row(i, f.owner, f.currency, f.status)
            next_state = "active" if op == "thaw" else "frozen"
            expect(f.status != next_state)
            f.status = next_state
        elif op in ("halt", "resume", "unit", "appoint", "cap", "usage"):
            u = get(self.units, i)
            if op == "unit":
                return row(i, u.company, u.boss, u.cap, u.status)
            if op == "usage":
                rs = [r for r in self.receipts.values() if r.unit == i]
                return row(
                    i, len({r.holder for r in rs}), sum(r.amount for r in rs), len(rs)
                )
            expect(u.status == ("halted" if op == "resume" else "active"))
            if op == "appoint":
                f = active(self.firms, u.company)
                expect(a not in (u.boss, f.owner), "separation")
                u.boss = a
            elif op == "cap":
                valid(positive(n))
                u.cap = n
            else:
                u.status = "active" if op == "resume" else "halted"
        elif op == "advance":
            self.advance(d)
        elif op in ("grant", "sponsor"):
            child = op == "sponsor"
            if child:
                expect(self.version == 2, "upgrade")
            new(self.permits, i)
            if child:
                parent = active(self.permits, x)
                expect(not parent.parent)
                expect(self.today <= parent.end, "expired")
            unit = parent.unit if child else x
            u = active(self.units, unit)
            f = active(self.firms, u.company)
            expect(k == (parent.holder if child else u.boss), "denied")
            expect(a not in (k, u.boss, f.owner), "separation")
            role = parent.role if child else c.Kind
            valid(
                role in self.roles
                and positive(n)
                and self.today <= d <= (parent.end if child else 365000)
            )
            if child:
                valid(1 <= c.Units <= 1000)
            self.permits[i] = Record(
                parent=x if child else "",
                unit=unit,
                holder=a,
                role=role,
                budget=n,
                end=d,
                limit=c.Units if child else 0,
                status="active",
            )
        elif op == "upgrade":
            expect(self.version == 1)
            self.version = 2
        elif op == "generation":
            return row("schema", self.version, self.today)
        elif op in ("revoke", "permit", "terms", "audit"):
            if op == "terms":
                expect(self.version == 2, "upgrade")
            p = get(self.permits, i)
            if op == "revoke":
                expect(p.status == "active")
                u = self.units[p.unit]
                expect(a in (u.boss, self.firms[u.company].owner), "denied")
                p.status = "revoked"
            elif op == "permit":
                return row(
                    i,
                    p.unit,
                    p.holder,
                    p.role,
                    p.budget,
                    p.end,
                    p.status,
                    self.spent(i),
                )
            elif op == "terms":
                return row(
                    i, p.parent, p.limit, len(self.charges(i)), p.budget - self.spent(i)
                )
            else:
                return {
                    j + "/" + req: fields(r.permit, r.amount, r.day)
                    for (j, req), r in self.charges(i).items()
                }
        elif op == "sign":
            identity = x, c.Site, a, c.Kind, n
            if (k, i) in self.receipts:
                expect(self.receipts[k, i].identity == identity, "disputed")
                return
            p = get(self.permits, x)
            expect((p.unit, p.holder, p.role) == (c.Site, a, c.Kind), "denied")
            chain = [x] + ([p.parent] if p.parent else [])
            for j in chain:
                active(self.permits, j)
            expect(self.today <= p.end, "expired")
            u = active(self.units, p.unit)
            f = active(self.firms, u.company)
            expect(a not in (u.boss, f.owner), "separation")
            valid(positive(n))
            expect(n <= u.cap, "ceiling")
            expect(not p.limit or len(self.charges(x)) < p.limit, "quota")
            expect(
                all(n + self.spent(j) <= self.permits[j].budget for j in chain),
                "budget",
            )
            self.receipts[k, i] = Record(
                identity=identity,
                permit=x,
                unit=c.Site,
                holder=a,
                amount=n,
                day=self.today,
            )
        elif op == "receipt":
            r = get(self.receipts, (k, i))
            return row(i, *r.identity, r.day)
        else:
            raise Reject("unknown")


class Switch:
    def __init__(self):
        self.embargo = set()
        self.entries = {}

    def step(self, c, call):
        op, i = c.Op, c.ID
        if op in ("embargo", "lift"):
            expect((i in self.embargo) == (op == "lift"))
            self.embargo.symmetric_difference_update({i})
            return
        if op == "statement":
            return {k: fields(*p) for k, p in self.entries.items()}
        if op == "record":
            return row(i, *get(self.entries, i))
        expect(op in ("commit", "reverse", "find"), "unknown")
        req = (c.Ref, c.Key, c.Kind, c.Amount, c.Tax)
        if i not in self.entries:
            expect(op == "commit", "unmatched" if op == "find" else "missing")
            self.entries[i] = (
                *req,
                "rejected" if c.Kind in self.embargo else "committed",
            )
        entry = self.entries[i]
        expect(entry[:-1] == req, "disputed")
        if op == "reverse":
            expect(entry[-1] != "rejected")
            self.entries[i] = (*req, "reversed")
        else:
            expect(entry[-1] != "rejected", "rejected")
            expect(entry[-1] == "committed")


class Treasury(Calendar):
    reserved = {"held", "ready", "pending", "sent"}
    settled = {"posted", "contested", "recalling", "final", "reversed"}
    blocked = {"posted", "contested", "recalling"}

    def __init__(self):
        self.pockets = {}
        self.facilities = {}
        self.wires = {}
        self.funding = {}

    def balances(self, i):
        cash = sum(n for p, n in self.funding.values() if p == i)
        reserve = incoming = blocked = 0
        for w in self.wires.values():
            f = self.facilities[w.facility]
            if w.status in self.reserved:
                reserve += (w.n + w.toll) * (f.source == i)
                incoming += w.n * (f.target == i)
            if w.status in self.settled:
                principal = w.n * (w.status != "reversed")
                cash += principal * (f.target == i) - (principal + w.toll) * (
                    f.source == i
                )
                blocked += w.n * (w.status in self.blocked and f.target == i)
        return cash, reserve, incoming, blocked, cash - reserve - blocked

    def totals(self, i):
        ws = [w for w in self.wires.values() if w.facility == i]
        return sum(w.n for w in ws if w.status in self.reserved), sum(
            w.toll for w in ws if w.status in self.settled
        )

    def step(self, c, call):
        op, i, x, k, a, n, d = c.Op, c.ID, c.Ref, c.Key, c.Actor, c.Amount, c.Day
        if op == "pocket":
            new(self.pockets, i)
            company, _, _, status = call("charter", "unit", ID=x)[x].split(":")
            expect(status == "active")
            self.pockets[i] = Record(
                unit=x, company=company, channel=c.Kind, status="open"
            )
        elif op == "deposit":
            new(self.funding, i)
            expect(get(self.pockets, x).status == "open")
            valid(positive(n))
            self.funding[i] = x, n
        elif op in ("suspend", "reopen", "position"):
            p = get(self.pockets, i)
            if op == "position":
                return row(i, p.unit, p.company, p.channel, p.status, *self.balances(i))
            expect(p.status == ("open" if op == "suspend" else "suspended"))
            p.status = "open" if op == "reopen" else "suspended"
        elif op == "balance":
            return {
                company: fields(
                    *map(
                        sum,
                        zip(
                            *(
                                self.balances(j)[:4]
                                for j, p in self.pockets.items()
                                if p.company == company
                            )
                        ),
                    )
                )
                for company in {p.company for p in self.pockets.values()}
            }
        elif op == "corridor":
            new(self.facilities, i)
            s, t = get(self.pockets, x), get(self.pockets, k)
            expect(s.company != t.company, "domestic")
            expect(s.channel == t.channel, "mismatch")
            expect(
                all((f.source, f.target) != (x, k) for f in self.facilities.values()),
                "duplicate",
            )
            valid(positive(n) and 0 <= c.Tax <= 10000)
            self.facilities[i] = Record(
                source=x, target=k, limit=n, rate=c.Tax, status="active"
            )
        elif op in ("amend", "stop", "start", "route"):
            f = get(self.facilities, i)
            if op == "route":
                return row(
                    i, f.source, f.target, f.limit, f.rate, f.status, *self.totals(i)
                )
            if op == "amend":
                valid(positive(n) and 0 <= c.Tax <= 10000)
                expect(n >= self.totals(i)[0], "exposure")
                f.limit, f.rate = n, c.Tax
            else:
                expect(f.status == ("active" if op == "stop" else "stopped"))
                f.status = "active" if op == "start" else "stopped"
        elif op == "advance":
            self.advance(d)
        elif op == "draft":
            new(self.wires, i)
            f = get(self.facilities, x)
            expect(f.status == "active")
            valid(positive(n) and self.today <= d <= 365000)
            self.wires[i] = Record(
                facility=x,
                n=n,
                toll=(n * f.rate + 5000) // 10000,
                end=d,
                maker=a,
                mandate="",
                approver="",
                status="draft",
            )
        else:
            return self.process(c, call)

    def process(self, c, call):
        i, op, a, k = c.ID, c.Op, c.Actor, c.Key
        states = dict(
            reserve="draft",
            approve="held",
            cancel="draft held ready",
            submit="ready",
            transmit="pending",
            locate="pending",
            settle="sent",
            accept="posted",
            dispute="posted",
            uphold="contested",
            recall="contested",
            compensate="recalling",
            wire="",
            reconcile="",
        )
        expect(op in states, "unknown")
        w = get(self.wires, i)
        expect(not states[op] or w.status in states[op].split())
        f = self.facilities[w.facility]
        s, t = self.pockets[f.source], self.pockets[f.target]
        payment = dict(
            ID=i, Ref=f.source, Key=f.target, Kind=s.channel, Amount=w.n, Tax=w.toll
        )
        if op == "wire":
            return row(
                i,
                w.facility,
                w.n,
                w.toll,
                w.end,
                w.maker,
                w.mandate,
                w.approver,
                w.status,
            )
        if op == "reserve":
            expect(self.today <= w.end, "expired")
            expect(f.status == "active" and s.status == t.status == "open")
            expect(a != w.maker, "separation")
            expect(w.n + w.toll <= self.balances(f.source)[-1], "funds")
            expect(w.n + self.totals(w.facility)[0] <= f.limit, "limit")
            w.mandate, w.approver, w.status = k, a, "held"
        elif op == "approve":
            call(
                "charter",
                "sign",
                ID=i,
                Ref=w.mandate,
                Site=s.unit,
                Actor=w.approver,
                Key="treasury",
                Kind="release",
                Amount=w.n,
            )
            w.status = "ready"
        elif op in ("transmit", "locate"):
            try:
                call("switchboard", "commit" if op == "transmit" else "find", **payment)
                w.status = "sent"
            except Reject as e:
                if str(e) != "rejected":
                    raise
                w.status = "rejected"
        elif op in ("accept", "dispute"):
            expect(a not in (w.maker, w.approver), "separation")
            if op == "accept":
                call(
                    "charter",
                    "sign",
                    ID="a/" + i,
                    Ref=k,
                    Site=t.unit,
                    Actor=a,
                    Key="treasury",
                    Kind="receive",
                    Amount=w.n,
                )
                w.status = "final"
            else:
                w.status = "contested"
        elif op == "compensate":
            call("switchboard", "reverse", **payment)
            w.status = "reversed"

        elif op == "reconcile":
            try:
                remote = call("switchboard", "record", ID=i)[i]
            except Reject as e:
                if str(e) != "missing":
                    raise
                expect(
                    w.status in {"draft", "held", "ready", "pending", "cancelled"},
                    "mismatch",
                )
                return row(i, "absent")
            data, status = remote.rsplit(":", 1)
            expect(
                data == fields(f.source, f.target, s.channel, w.n, w.toll), "mismatch"
            )
            valid_states = {
                "committed": {
                    "pending",
                    "sent",
                    "posted",
                    "final",
                    "contested",
                    "recalling",
                },
                "reversed": {"recalling", "reversed"},
                "rejected": {"rejected", "pending"},
            }
            expect(w.status in valid_states[status], "mismatch")
            return row(i, status)
        else:
            w.status = dict(
                cancel="cancelled",
                submit="pending",
                settle="posted",
                uphold="posted",
                recall="recalling",
            )[op]
