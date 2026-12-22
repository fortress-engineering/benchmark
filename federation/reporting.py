"""Revenue assurance oracle. Reconstruct values from external immutable historical facts."""

from types import SimpleNamespace as Fact
from commerce.model import get, new, expect, Reject
from .oracle import fields, row, positive, valid


class Recognition:
    def __init__(self):
        self.books = {}
        self.contracts = {}
        self.lines = {}
        self.cuts = {}
        self.entries = {}
        self.proposals = {}
        self.today = 1
        self.close = 0
        self.current = ""
        self.version = 1

    def scope(self, key):
        return {
            i: line
            for i, line in self.lines.items()
            if line.ref == key and line.status not in {"removed", "void"}
        }

    def allocate(self, key, total):
        lines = self.scope(key)
        expect(lines, "empty")
        denom = sum(line.price for line in lines.values())
        portions = {i: divmod(total * line.price, denom) for i, line in lines.items()}
        bonus = total - sum(n for n, r in portions.values())
        portions = {
            i: portions[i][0] + int(rank < bonus)
            for rank, i in enumerate(sorted(lines, key=lambda i: (-portions[i][1], i)))
        }
        expect(min(portions.values()) > 0, "small")
        for i, n in portions.items():
            lines[i].allocated = n

    def accrued(self, line):
        return sum(
            e.delta
            for e in self.entries.values()
            if e.line == line and e.status == "final"
        )

    def step(self, c, call):
        i, x, k, a, d, n, t, o = (
            c.ID,
            c.Ref,
            c.Key,
            c.Actor,
            c.Day,
            c.Amount,
            c.Kind,
            c.Op,
        )
        if o == "book":
            new(self.books, i)
            company, _, _, state = call("charter", "unit", ID=x)[x].split(":")
            expect(state == "active")
            self.books[i] = Fact(unit=x, company=company, controller=a, status="open")
        elif o in ("lock", "unlock", "owner"):
            b = get(self.books, i)
            if o == "owner":
                return row(i, b.unit, b.company, b.controller, b.status)
            expect(b.status == ("open" if o == "lock" else "locked"))
            b.status = "locked" if o == "lock" else "open"
        elif o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d

        elif o == "acquire":
            new(self.contracts, i)
            b = get(self.books, x)
            expect(b.status == "open")
            feeds = {
                "trade": ("sales", "receivable", 3),
                "term": ("subscription", "invoice", 5),
                "transfer": ("treasury", "wire", 1),
            }
            valid(t in feeds)
            expect(
                all(
                    z.status == "void" or (z.kind, z.source) != (t, k)
                    for z in self.contracts.values()
                ),
                "duplicate",
            )
            expect(a != b.controller, "separation")
            svc, op, col = feeds[t]
            values = call(svc, op, ID=k)[k].split(":")
            expect(t != "transfer" or values[7] == "final", "waiting")
            amount = int(values[col])
            valid(positive(amount))
            self.contracts[i] = Fact(
                book=x,
                kind=t,
                source=k,
                maker=a,
                total=amount,
                current=amount,
                revision=1,
                status="draft",
            )
        elif o == "split":
            new(self.lines, i)
            expect(get(self.contracts, x).status == "draft")
            valid(
                positive(n)
                and self.close < d
                and 1 <= c.Units <= 365
                and d + c.Units - 1 <= 365000
                and t in ("straight", "point")
            )
            expect(len(self.scope(x)) < 32, "limit")
            self.lines[i] = Fact(
                ref=x,
                price=n,
                start=d,
                end=d + c.Units - 1,
                kind=t,
                status="planned",
                allocated=0,
                delivery=0,
            )
        elif o in ("deliver", "line", "remove"):
            line = get(self.lines, i)
            if o == "remove":
                expect(
                    line.status == "planned"
                    and self.contracts[line.ref].status == "draft"
                )
                line.status = "removed"
            elif o == "line":
                extra = [] if c.Version == 1 else [line.delivery]
                return row(
                    i,
                    line.ref,
                    line.price,
                    line.start,
                    line.end,
                    line.kind,
                    line.status,
                    line.allocated,
                    *extra,
                )
            else:
                expect(line.status == "live")
                expect(not self.current, "pending")
                expect(line.kind == "point", "mismatch")
                valid(line.start <= d <= line.end and self.close < d <= self.today)
                line.delivery = d
                line.status = "delivered"

        elif o in ("cancel", "submit", "origin", "authorize", "return", "position"):
            z = get(self.contracts, i)
            b = self.books[z.book]
            lines = self.scope(i)
            if o == "origin":
                return row(i, z.book, z.kind, z.source, z.maker, z.total, z.status)
            if o == "position":
                revenue = sum(self.accrued(j) for j in lines)
                return row(i, z.current, revenue, z.current - revenue)
            expect(z.status == ("draft" if o in ("submit", "cancel") else "submitted"))
            if o == "submit":
                self.allocate(i, z.total)
                z.status, status = "submitted", "awaiting"
            elif o == "cancel":
                expect(a == z.maker, "denied")
                z.status, status = "void", "void"
            elif o == "authorize":
                expect(not self.current, "pending")
                expect(a == b.controller, "denied")
                expect(
                    all(line.start > self.close for line in lines.values()), "closed"
                )
                call(
                    "charter",
                    "sign",
                    ID=i,
                    Ref=k,
                    Site=b.unit,
                    Actor=a,
                    Key="recognition",
                    Kind="report",
                    Amount=z.total,
                )
                z.status, status = "active", "live"
            else:
                try:
                    call("charter", "receipt", ID=i, Key="recognition")
                except Reject as e:
                    if str(e) != "missing":
                        raise
                else:
                    raise Reject("signed")
                z.status, status = "draft", "planned"
                for line in lines.values():
                    line.allocated = 0
            for line in lines.values():
                line.status = status
        elif o == "cut":
            new(self.cuts, i)
            expect(not self.current, "pending")
            valid(self.close < d <= self.today)
            expect(
                all(z.status != "submitted" for z in self.contracts.values()), "pending"
            )
            self.current = i
            self.cuts[i] = Fact(
                day=d,
                status="open",
                scope={j for j, z in self.contracts.items() if z.status == "active"},
            )

        elif o == "calculate":
            new(self.entries, i)
            period = get(self.cuts, x)
            expect(period.status == "open")
            line = get(self.lines, k)
            expect(line.status in ("live", "delivered") and line.ref in period.scope)
            expect(
                all((e.cut, e.line) != (x, k) for e in self.entries.values()),
                "duplicate",
            )
            if line.kind == "point":
                target = line.allocated if 0 < line.delivery <= period.day else 0
            else:
                target = (
                    line.allocated
                    * max(0, min(line.end, period.day) - line.start + 1)
                    // (line.end - line.start + 1)
                )
            self.entries[i] = Fact(
                cut=x,
                line=k,
                target=target,
                delta=target - self.accrued(k),
                status="provisional",
            )
        elif o == "movement":
            e = get(self.entries, i)
            return row(i, e.cut, e.line, e.delta, e.target, e.status)
        elif o in ("seal", "abandon", "period"):
            period = get(self.cuts, i)
            entries = [e for e in self.entries.values() if e.cut == i]
            if o == "period":
                return row(
                    i, period.day, period.status, len(period.scope), len(entries)
                )
            expect(period.status == "open")
            if o == "seal":
                expect(
                    {e.line for e in entries}
                    == {j for key in period.scope for j in self.scope(key)},
                    "incomplete",
                )
                period.status = "sealed"
                self.close = period.day
            else:
                period.status = "abandoned"
            for e in entries:
                e.status = "final" if o == "seal" else "discarded"
            self.current = ""
        elif o == "migrate":
            expect(self.version == 1)
            self.version = 2
        elif o == "calendar":
            return row("schema", self.version, self.today, self.close, self.current)
        elif o in ("propose", "reject", "apply", "offer", "revision", "roll"):
            expect(self.version == 2, "upgrade")
            return self.adjust(c)
        else:
            raise Reject("unknown")

    def adjust(self, c):
        i, x, a, n, o = c.ID, c.Ref, c.Actor, c.Amount, c.Op
        if o == "roll":
            expect(get(self.cuts, i).status == "sealed")
            result = {}
            for j, e in self.entries.items():
                if e.cut != i:
                    continue
                key = self.lines[e.line].ref
                result[j] = fields(self.contracts[key].book, key, e.line, e.delta)
            return result
        if o == "revision":
            z = get(self.contracts, i)
            return row(i, z.revision, z.current, z.total)
        if o == "propose":
            new(self.proposals, i)
            z = get(self.contracts, x)
            expect(z.status == "active")
            expect(a != self.books[z.book].controller, "separation")
            valid(0 < n < z.current)
            self.proposals[i] = Fact(
                ref=x, actor=a, price=n, revision=z.revision, status="proposed"
            )
            return
        p = get(self.proposals, i)
        if o == "offer":
            return row(i, p.ref, p.actor, p.price, p.revision, p.status)
        expect(p.status == "proposed")
        z = self.contracts[p.ref]
        if o == "apply":
            expect(not self.current, "pending")
        expect(a == self.books[z.book].controller, "denied")
        if o == "apply":
            expect(z.revision == p.revision, "stale")
            self.allocate(p.ref, p.price)
            z.revision += 1
            z.current = p.price
            p.status = "applied"
        else:
            p.status = "rejected"


class Consolidation:
    def __init__(self):
        self.groups = {}
        self.members = {}
        self.packs = {}

    def statement(self, p):
        table = {company: [0, 0, 0, 0] for book, company, share in p.roster.values()}
        for e in p.lines.values():
            data = table[p.roster[e.member][1]]
            data[0] += e.gross
            data[1] += e.net
            data[2] += e.net * (e.state == "matched")
            data[3] = data[1] - data[2]
        return table

    def step(self, c, call):
        i, x, k, a, n, o = c.ID, c.Ref, c.Key, c.Actor, c.Amount, c.Op
        if o == "group":
            new(self.groups, i)
            self.groups[i] = Fact(actor=a, kind=c.Kind, releases=[])
        elif o == "member":
            new(self.members, i)
            get(self.groups, x)
            expect(
                all((m.group, m.book) != (x, k) for m in self.members.values()),
                "duplicate",
            )
            valid(1 <= n <= 10000)
            unit, company, *_ = call("recognition", "owner", ID=k)[k].split(":")
            self.members[i] = Fact(
                group=x, book=k, unit=unit, company=company, share=n, status="active"
            )
        elif o in ("exclude", "reinstate", "stake", "affiliation"):
            m = get(self.members, i)
            if o == "affiliation":
                return row(i, m.group, m.book, m.unit, m.company, m.share, m.status)
            if o == "stake":
                valid(1 <= n <= 10000)
                m.share = n
            else:
                expect(m.status == ("excluded" if o == "reinstate" else "active"))
                m.status = "active" if o == "reinstate" else "excluded"
        elif o == "archive":
            return {
                str(j + 1): fields(key, self.packs[key].cut, self.packs[key].day)
                for j, key in enumerate(get(self.groups, i).releases)
            }
        elif o == "open":
            new(self.packs, i)
            g = get(self.groups, x)
            expect(
                all(
                    p.status == "void" or (p.group, p.cut) != (x, k)
                    for p in self.packs.values()
                ),
                "duplicate",
            )
            expect(a != g.actor, "separation")
            roster = {
                j: (m.book, m.company, m.share)
                for j, m in self.members.items()
                if m.group == x and m.status == "active"
            }
            expect(roster, "empty")
            self.packs[i] = Fact(
                group=x,
                cut=k,
                actor=a,
                roster=roster,
                rates={},
                lines={},
                status="collecting",
                day=0,
                number=0,
            )
        else:
            return self.pack(c, call)

    def pack(self, c, call):
        i, x, k, a, n, d, o = c.ID, c.Ref, c.Key, c.Actor, c.Amount, c.Day, c.Op
        required = {
            "rate": "collecting",
            "gather": "collecting",
            "classify": "gathered",
            "match": "gathered",
            "contest": "gathered",
            "resolve": "gathered",
            "submit": "gathered",
            "report": "submitted signed released",
            "void": "collecting gathered",
            "certify": "submitted",
            "release": "signed",
            "variance": "released",
            "pack": "",
            "imports": "",
            "perimeter": "",
            "pair": "",
        }
        expect(o in required, "unknown")
        p = get(self.packs, i)
        g = self.groups[p.group]
        expect(not required[o] or p.status in required[o].split())
        if o == "rate":
            get(p.roster, x)
            valid(1 <= n <= 50000)
            p.rates[x] = n
        elif o == "perimeter":
            return {
                key: fields(*value, p.rates.get(key, 0))
                for key, value in p.roster.items()
            }
        elif o == "gather":
            expect(p.rates.keys() == p.roster.keys(), "rate")

            def convert(value, rate):
                return ((abs(value) * rate + 5000) // 10000) * (-1 if value < 0 else 1)

            books = {book: j for j, (book, company, share) in p.roster.items()}
            for j, line in call("recognition", "roll", ID=p.cut).items():
                book, agreement, ref, amt = line.split(":")
                if book not in books:
                    continue
                delta = int(amt)
                valid(abs(delta) <= 1000000)
                member = books[book]
                gross = convert(delta, p.rates[member])
                net = convert(gross, p.roster[member][2])
                p.lines[j] = Fact(
                    member=member,
                    contract=agreement,
                    line=ref,
                    delta=delta,
                    gross=gross,
                    net=net,
                    state="pending",
                    source="",
                    party="",
                    signer="",
                )
            p.status = "gathered"
        elif o == "imports":
            return {
                j: fields(e.member, e.contract, e.line, e.delta, e.gross, e.net)
                for j, e in p.lines.items()
            }

        elif o in ("classify", "match", "contest", "resolve", "pair"):
            e = get(p.lines, x)
            if o == "classify":
                expect(e.state == "pending", "duplicate")
                _, kind, e.source, *_ = call("recognition", "origin", ID=e.contract)[
                    e.contract
                ].split(":")
                e.state = "internal" if kind == "transfer" else "external"
            elif o == "match":
                expect(e.state == "internal")
                expect(get(p.roster, k)[1] != p.roster[e.member][1], "domestic")
                expect(a not in (p.actor, g.actor), "separation")
                expect(n == e.gross, "mismatch")
                e.party, e.signer, e.state = k, a, "matched"
            elif o == "contest":
                expect(e.state == "matched")
                e.state = "disputed"
            elif o == "resolve":
                expect(e.state == "disputed")
                expect(a == g.actor, "denied")
                e.state = "matched"
            else:
                return row(x, e.state, e.source, e.party, e.signer)
        elif o == "submit":
            expect(
                all(e.state in ("matched", "external") for e in p.lines.values()),
                "incomplete",
            )
            p.status = "submitted"
        elif o == "report":
            return {j: fields(*v) for j, v in self.statement(p).items()}
        elif o == "void":
            p.status = "void"
        elif o == "certify":
            expect(a == g.actor, "denied")
            call(
                "charter",
                "sign",
                ID=i,
                Ref=x,
                Site=self.members[min(p.roster)].unit,
                Actor=a,
                Key="consolidation",
                Kind="audit",
                Amount=max(1, len(p.lines)),
            )
            p.status = "signed"
        elif o == "release":
            valid(1 <= d <= 365000)
            expect(not g.releases or self.packs[g.releases[-1]].day < d, "stale")
            g.releases.append(i)
            p.status, p.day, p.number = "released", d, len(g.releases)
        elif o == "pack":
            extra = [] if c.Version == 1 else [p.day, p.number]
            return row(i, p.group, p.cut, p.actor, p.status, *extra)
        else:
            q = get(self.packs, x)
            expect(q.status == "released")
            expect(q.group == p.group, "mismatch")
            expect(q.number < p.number, "stale")
            u, v = self.statement(p), self.statement(q)
            return {
                j: str(u.get(j, [0])[-1] - v.get(j, [0])[-1])
                for j in u.keys() | v.keys()
            }
