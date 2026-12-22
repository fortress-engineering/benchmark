"""Statutory version history with distinct outbound and inbound effects."""

from types import SimpleNamespace as Fact
from commerce.model import get, new, expect, Reject
from .oracle import fields, row, valid


def status(table, key, wanted):
    v = get(table, key)
    expect(v.status in wanted.split())
    return v


class Bureau:
    def __init__(self):
        self.packets = {}

    def step(self, c, call):
        i, o = c.ID, c.Op
        if o == "receive":
            body = c.Ref, c.Amount, c.Version, c.SKU
            if i in self.packets:
                expect(self.packets[i].body == body, "disputed")
            else:
                valid(c.Version in (1, 2))
                expect(
                    all(p.body[:2] != body[:2] for p in self.packets.values()),
                    "duplicate",
                )
                self.packets[i] = Fact(body=body, status="pending", reason="")
        elif o in ("accept", "refuse"):
            p = status(self.packets, i, "pending")
            if o == "refuse":
                p.status, p.reason = "rejected", c.Kind
            else:
                p.status = "accepted"
        elif o == "inspect":
            return row(i, *get(self.packets, i).body)
        elif o == "status":
            p = get(self.packets, i)
            return row(i, p.status, p.reason)
        else:
            raise Reject("unknown")


class Filing:
    def __init__(self):
        self.senders = {}
        self.returns = {}
        self.items = {}

    def parts(self, key):
        return {
            j: r
            for j, r in self.items.items()
            if r.ref == key and r.status == "included"
        }

    def summary(self, key):
        result = {}
        for r in self.parts(key).values():
            count, a, b = result.get(r.kind, (0, 0, 0))
            result[r.kind] = count + 1, a + r.a, b + r.b
        return result

    def payload(self, key):
        f = self.returns[key]
        items = self.parts(key)
        header = [f.protocol, f.sender, f.serial, f.period, f.parent or "-", len(items)]
        lines = [header]
        for j in sorted(items, key=lambda j: (items[j].kind, items[j].key)):
            v = items[j]
            lines.append([v.kind, v.key, v.a, v.b] + ([j] if f.protocol == 2 else []))
        return ";".join(",".join(map(str, line)) for line in lines)

    def step(self, c, call):
        i, x, a, k, t, o = c.ID, c.Ref, c.Actor, c.Key, c.Kind, c.Op
        if o == "enroll":
            new(self.senders, i)
            company, _, _, state = call("charter", "unit", ID=x)[x].split(":")
            expect(state == "active")
            self.senders[i] = Fact(
                unit=x, company=company, officer=a, status="enabled", protocol=1, last=0
            )
        elif o == "suspend":
            status(self.senders, i, "enabled").status = "suspended"
        elif o == "restore":
            status(self.senders, i, "suspended").status = "enabled"
        elif o == "modernize":
            s = get(self.senders, i)
            expect(s.protocol == 1)
            s.protocol = 2
        elif o == "sender":
            s = get(self.senders, i)
            return row(i, s.unit, s.company, s.officer, s.status, s.protocol, s.last)
        elif o in ("open", "amend"):
            new(self.returns, i)
            sender = x if o == "open" else status(self.returns, x, "accepted").sender
            s = status(self.senders, sender, "enabled")
            parent = "" if o == "open" else x
            period = c.Day if not parent else self.returns[x].period
            valid(1 <= period <= 365000)
            expect(s.officer != a, "separation")
            expect(
                all(
                    f.status == "void"
                    or (f.sender, f.period, f.parent) != (sender, period, parent)
                    for f in self.returns.values()
                ),
                "duplicate",
            )
            self.returns[i] = Fact(
                sender=sender,
                period=period,
                actor=a,
                parent=parent,
                status="draft",
                protocol=s.protocol,
                serial=0,
                reason="",
            )

        elif o == "include":
            new(self.items, i)
            f = status(self.returns, x, "draft")
            peers = {
                "wages": ("payroll", "summary"),
                "imports": ("customs", "declaration"),
                "clearing": ("control", "register"),
                "credit": ("factor", "exposure"),
            }
            valid(t in peers)
            expect(
                all((p.kind, p.key) != (t, k) for p in self.parts(x).values()),
                "duplicate",
            )
            data = call(*peers[t], ID=k)[k].split(":")
            if t == "wages":
                expect(data[3] == "closed", "waiting")
                expect(
                    data[0] == self.senders[f.sender].company
                    and int(data[1]) == f.period,
                    "mismatch",
                )
                first, second = map(int, data[5:7])
            elif t == "imports":
                expect(data[3] == "closed", "waiting")
                first, second = int(data[5]) + int(data[6]), int(data[8])
            elif t == "clearing":
                expect(data[5] == "sealed", "waiting")
                expect(int(data[0]) == f.period, "mismatch")
                first, second = int(data[4]), int(data[3])
            else:
                expect(data[:2] == ["0", "0"], "waiting")
                first, second = int(data[2]), int(data[4])
            valid(0 <= min(first, second) and max(first, second) <= 10**12)
            expect(
                f.protocol == 2 or (max(first, second) < 10**9 and t != "credit"),
                "upgrade",
            )
            self.items[i] = Fact(
                ref=x, kind=t, key=k, a=first, b=second, status="included"
            )
        elif o == "remove":
            v = status(self.items, i, "included")
            status(self.returns, v.ref, "draft")
            v.status = "removed"
        elif o == "item":
            v = get(self.items, i)
            return row(i, v.ref, v.kind, v.key, v.a, v.b, v.status)

        elif o == "effective":
            get(self.senders, i)
            for j, f in self.returns.items():
                if f.status == "accepted" and f.period == c.Day and f.sender == i:
                    return row(i, j, f.serial, f.protocol)
            raise Reject("missing")
        elif o in (
            "void",
            "submit",
            "payload",
            "sign",
            "send",
            "poll",
            "filing",
            "delta",
            "chain",
            "totals",
        ):
            f = get(self.returns, i)
            s = self.senders[f.sender]
            if o == "void":
                status(self.returns, i, "draft rejected").status = "void"
            elif o == "submit":
                expect(f.status == "draft")
                count = len(self.parts(i))
                expect(count, "empty")
                expect(count <= 64, "limit")
                s.last += 1
                f.status, f.serial = "submitted", s.last
            elif o == "payload":
                expect(f.serial)
                return row(i, self.payload(i))
            elif o == "sign":
                expect(f.status == "submitted")
                expect(a == s.officer, "denied")
                call(
                    "charter",
                    "sign",
                    ID=i,
                    Ref=x,
                    Actor=a,
                    Site=s.unit,
                    Key="filing",
                    Kind="report",
                    Amount=len(self.parts(i)),
                )
                f.status = "signed"
            elif o == "send":
                expect(f.status == "signed")
                call(
                    "bureau",
                    "receive",
                    ID=i,
                    Ref=f.sender,
                    Amount=f.serial,
                    Version=f.protocol,
                    SKU=self.payload(i),
                )
                f.status = "pending"
            elif o == "poll":
                expect(f.status == "pending")
                state, reason = call("bureau", "status", ID=i)[i].split(":")
                expect(state != "pending", "waiting")
                f.status = state
                if state == "rejected":
                    f.reason = reason
                elif f.parent:
                    self.returns[f.parent].status = "superseded"

            elif o == "filing":
                extra = [] if c.Version == 1 else [f.protocol, f.serial, f.reason]
                return row(i, f.sender, f.period, f.actor, f.parent, f.status, *extra)
            elif o == "totals":
                return {j: fields(*v) for j, v in self.summary(i).items()}
            elif o == "delta":
                expect(f.parent and f.status in ("accepted", "superseded"))
                cur, old = self.summary(i), self.summary(f.parent)
                return {
                    j: fields(
                        *(
                            cur.get(j, (0, 0, 0))[col] - old.get(j, (0, 0, 0))[col]
                            for col in (1, 2)
                        )
                    )
                    for j in cur.keys() | old.keys()
                }
            else:
                return {
                    j: fields(v.parent, v.serial, v.status)
                    for j, v in self.returns.items()
                    if v.sender == f.sender
                    and v.period == f.period
                    and v.status != "void"
                }
        else:
            raise Reject("unknown")


class Disclosure:
    def __init__(self):
        self.day = 1
        self.vaults = {}
        self.docs = {}
        self.holds = {}
        self.requests = {}
        self.tickets = {}

    def holds_on(self, i):
        return sum(v.ref == i and v.status == "active" for v in self.holds.values())

    def step(self, c, call):
        i, x, a, k, t, o, d = c.ID, c.Ref, c.Actor, c.Key, c.Kind, c.Op, c.Day
        if o == "advance":
            expect(d > self.day, "stale")
            valid(d <= 365000)
            self.day = d
        elif o == "collection":
            new(self.vaults, i)
            valid(1 <= d <= 3650)
            expect(call("charter", "unit", ID=c.Site)[c.Site].split(":")[3] == "active")
            self.vaults[i] = Fact(unit=c.Site, keeper=a, retention=d, status="open")
        elif o == "lock":
            status(self.vaults, i, "open").status = "locked"
        elif o == "unlock":
            status(self.vaults, i, "locked").status = "open"
        elif o == "capture":
            new(self.docs, i)
            status(self.vaults, x, "open")
            expect(all(r.filing != k for r in self.docs.values()), "duplicate")
            sender, period, _, _, state, protocol, *_ = call("filing", "filing", ID=k)[
                k
            ].split(":")
            expect(state in ("accepted", "superseded"), "waiting")
            self.docs[i] = Fact(
                vault=x,
                filing=k,
                sender=sender,
                period=period,
                protocol=protocol,
                status="indexed",
                until=0,
                data="",
            )

        elif o == "fetch":
            r = status(self.docs, i, "indexed")
            data = call("filing", "payload", ID=r.filing)[r.filing]
            header, *body = data.split(";")
            info = header.split(",")
            expect(
                len(info) == 6
                and info[:2] == [r.protocol, r.sender]
                and info[3] == r.period
                and body
                and str(len(body)) == info[-1],
                "corrupt",
            )
            r.status, r.until, r.data = (
                "stored",
                self.day + self.vaults[r.vault].retention,
                data,
            )
        elif o == "document":
            r = get(self.docs, i)
            return row(
                i,
                r.vault,
                r.filing,
                r.sender,
                r.period,
                r.protocol,
                r.status,
                r.until,
                self.holds_on(i),
            )
        elif o == "hold":
            new(self.holds, i)
            r = status(self.docs, x, "stored")
            expect(a != self.vaults[r.vault].keeper, "separation")
            self.holds[i] = Fact(ref=x, actor=a, status="active")
        elif o == "release":
            v = status(self.holds, i, "active")
            expect(a == v.actor, "denied")
            v.status = "released"
        elif o == "restriction":
            v = get(self.holds, i)
            return row(i, v.ref, v.actor, v.status)
        elif o == "extend":
            r = status(self.docs, i, "stored")
            valid(1 <= d <= 365000)
            expect(d > r.until, "stale")
            r.until = d
        elif o == "request":
            new(self.requests, i)
            r = status(self.docs, x, "stored")
            v = status(self.vaults, r.vault, "open")
            expect(a != v.keeper, "separation")
            valid(
                t in ("full", "summary")
                and self.day <= d <= min(365000, r.until)
                and 1 <= c.Units <= 10
            )
            self.requests[i] = Fact(
                ref=x, actor=a, kind=t, end=d, count=c.Units, status="requested"
            )
        else:
            return self.access(c, call)

    def used(self, key):
        return sum(ref == key for ref, _ in self.tickets.values())

    def access(self, c, call):
        i, x, a, o = c.ID, c.Ref, c.Actor, c.Op
        if o in ("reject", "review", "sign", "revoke", "expire", "access"):
            v = get(self.requests, i)
            b = self.vaults[self.docs[v.ref].vault]
            if o == "access":
                return row(
                    i, v.ref, v.actor, v.kind, v.end, v.count, self.used(i), v.status
                )
            expect(
                v.status
                in {
                    "reject": ["requested"],
                    "review": ["requested"],
                    "sign": ["reviewed"],
                    "revoke": ["active"],
                    "expire": ["active", "requested", "reviewed"],
                }[o]
            )
            if o == "expire":
                expect(self.day > v.end, "early")
                v.status = "expired"
            elif o == "sign":
                expect(self.day <= v.end, "expired")
                expect(a not in (v.actor, b.keeper), "separation")
                call(
                    "charter",
                    "sign",
                    ID=i,
                    Actor=a,
                    Ref=x,
                    Site=b.unit,
                    Key="disclosure",
                    Kind="audit",
                    Amount=v.count,
                )
                v.status = "active"
            else:
                expect(a == b.keeper, "denied")
                if o == "review":
                    expect(self.day <= v.end, "expired")
                v.status = dict(reject="rejected", review="reviewed", revoke="revoked")[
                    o
                ]
        elif o == "view":
            new(self.tickets, i)
            v = status(self.requests, x, "active")
            expect(a == v.actor, "denied")
            expect(self.day <= v.end, "expired")
            self.tickets[i] = x, self.day
            if self.used(x) == v.count:
                v.status = "spent"

        elif o == "read":
            ref, day = get(self.tickets, i)
            v = self.requests[ref]
            expect(a == v.actor, "denied")
            expect(day == self.day, "expired")
            expect(v.status in ("active", "spent"))
            data = self.docs[v.ref].data
            if v.kind == "full":
                return row(i, data)
            summary = {}
            for segment in data.split(";")[1:]:
                kind, _, num, other, *_ = segment.split(",")
                count, first, second = summary.get(kind, (0, 0, 0))
                summary[kind] = count + 1, first + int(num), second + int(other)
            return {j: fields(*value) for j, value in summary.items()}
        elif o == "audit":
            get(self.docs, i)
            return {
                j: fields(key, self.requests[key].actor, self.requests[key].kind, day)
                for j, (key, day) in self.tickets.items()
                if self.requests[key].ref == i
            }
        elif o == "inventory":
            b = get(self.vaults, i)
            docs = [r for r in self.docs.values() if r.vault == i]
            return row(
                i,
                b.unit,
                b.keeper,
                b.retention,
                b.status,
                sum(bool(v.data) for v in docs),
                sum(v.status == "erased" for v in docs),
            )
        elif o == "nominate":
            r = status(self.docs, i, "stored")
            expect(a == self.vaults[r.vault].keeper, "denied")
            expect(self.day > r.until, "early")
            expect(not self.holds_on(i), "held")
            expect(
                all(
                    v.ref != i or v.status not in ("requested", "reviewed", "active")
                    for v in self.requests.values()
                ),
                "pending",
            )
            r.status = "retiring"
        elif o in ("rescue", "erase"):
            r = status(self.docs, i, "retiring")
            expect(a != self.vaults[r.vault].keeper, "separation")
            if o == "erase":
                r.status, r.data = "erased", ""
            else:
                r.status = "stored"
        else:
            raise Reject("unknown")
