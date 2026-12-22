"""Scenario model for producing sites, unavailability and insured exposure."""

from types import SimpleNamespace as Fact
from collections import deque
from commerce.model import new, get, expect, Reject
from .oracle import fields, row, valid, positive


def require(table, key, states):
    item = get(table, key)
    expect(item.status in states.split())
    return item


class Outage:
    def __init__(self):
        self.sites = {}
        self.incidents = {}
        self.now = 1
        self.links = set()

    def spread(self, i):
        distances = {i: 0}
        pending = deque([i])
        while pending:
            here = pending.popleft()
            for consumer, source in self.links:
                if source == here and consumer not in distances:
                    pending.append(consumer)
                    distances[consumer] = distances[here] + 1
        return distances

    def affected(self):
        result = {}
        for name, e in sorted(self.incidents.items()):
            if e.status != "closed":
                for site in self.spread(e.origin):
                    result.setdefault(site, []).append(name)
        return result

    def direct(self, i):
        return any(
            e.origin == i and e.status != "closed" for e in self.incidents.values()
        )

    def step(self, c, call):
        i, x, o, a, k = c.ID, c.Ref, c.Op, c.Actor, c.Kind
        if o == "advance":
            expect(c.Day > self.now, "stale")
            valid(c.Day <= 1000000)
            for loc in self.affected():
                self.sites[loc].hours += c.Day - self.now
            self.now = c.Day
        elif o == "commission":
            new(self.sites, i)
            expect(all(v.asset != x for v in self.sites.values()), "duplicate")
            valid(positive(c.Amount) and k in ("power", "data"))
            _, _, unit, _, _, status, _ = call("assets", "register", ID=x)[x].split(":")
            expect(status == "active")
            self.sites[i] = Fact(
                asset=x,
                unit=unit,
                actor=a,
                rate=c.Amount,
                kind=k,
                status="operating",
                hours=0,
            )
        elif o in ("suspend", "reopen"):
            v = require(self.sites, i, "operating" if o == "suspend" else "suspended")
            expect(not self.direct(i), "busy")
            expect(all(i not in edge for edge in self.links), "linked")
            v.status = "suspended" if o == "suspend" else "operating"
        elif o == "facility":
            v = get(self.sites, i)
            return row(i, v.asset, v.unit, v.actor, v.rate, v.kind, v.status, v.hours)
        elif o == "depend":
            for site in (i, x):
                require(self.sites, site, "operating")
            new(self.links, (i, x))
            expect(x not in self.spread(i), "cycle")
            expect(not {i, x}.intersection(self.affected()), "busy")
            self.links.add((i, x))
        elif o == "isolate":
            for site in (i, x):
                get(self.sites, site)
            expect((i, x) in self.links, "missing")
            self.links.remove((i, x))
        elif o == "critical":
            require(self.sites, i, "operating")
            return {j: str(d) for j, d in self.spread(i).items() if d}
        elif o == "impact":
            return {j: ",".join(causes) for j, causes in self.affected().items()}
        elif o == "ledger":
            return row(
                "loss",
                self.now,
                sum(v.status == "operating" for v in self.sites.values()),
                len(self.affected()),
                sum(v.hours * v.rate for v in self.sites.values()),
            )
        else:
            return self.incident(c, call)

    def incident(self, c, call):
        i, x, o, a, k = c.ID, c.Ref, c.Op, c.Actor, c.Kind
        if o == "report":
            new(self.incidents, i)
            require(self.sites, x, "operating")
            valid(k in ("outage", "fire"))
            expect(not self.direct(x), "busy")
            self.incidents[i] = Fact(
                origin=x,
                reporter=a,
                opened=self.now,
                status="reported",
                target=0,
                worker="",
                cost=0,
                closed=0,
            )
        elif o == "triage":
            e = require(self.incidents, i, "reported")
            expect(a == self.sites[e.origin].actor, "denied")
            valid(1 <= c.Units <= 720)
            e.target, e.status = c.Units, "assessed"
        elif o == "dispatch":
            e = require(self.incidents, i, "assessed")
            worker, kind, expiry, status = call("roster", "credential", ID=c.Key)[
                c.Key
            ].split(":")
            expect((worker, kind) == (x, self.sites[e.origin].kind), "mismatch")
            expect(status == "current")
            expect(int(expiry) * 24 >= self.now, "expired")
            expect(
                all(
                    other.worker != x or other.status == "closed"
                    for other in self.incidents.values()
                ),
                "busy",
            )
            e.worker, e.status = x, "assigned"
        elif o == "recall":
            e = require(self.incidents, i, "assigned repairing")
            expect(a == self.sites[e.origin].actor, "denied")
            e.status, e.worker = "assessed", ""
        elif o in ("begin", "restore"):
            e = require(self.incidents, i, "assigned" if o == "begin" else "repairing")
            expect(x == e.worker, "denied")
            if o == "begin":
                e.status = "repairing"
            else:
                valid(0 <= c.Amount <= 1000000 - e.cost)
                e.cost += c.Amount
                e.status = "checking"
        elif o == "verify":
            e = require(self.incidents, i, "checking")
            expect(a not in (e.reporter, self.sites[e.origin].actor), "separation")
            valid(k in ("retry", "pass"))
            if k == "retry":
                e.status = "repairing"
            else:
                e.status, e.closed = "closed", self.now
        elif o == "event":
            e = get(self.incidents, i)
            return row(
                i,
                e.origin,
                e.reporter,
                e.opened,
                e.status,
                e.target,
                e.worker,
                e.cost,
                e.closed,
            )
        elif o == "finding":
            e = require(self.incidents, i, "closed")
            v = self.sites[e.origin]
            length = e.closed - e.opened
            return row(
                i,
                v.asset,
                v.unit,
                e.opened,
                e.closed,
                max(0, length - e.target),
                e.cost,
                *([] if c.Version == 1 else [length * v.rate]),
            )
        elif o == "overdue":
            return {
                j: str(self.now - e.opened - e.target)
                for j, e in self.incidents.items()
                if e.status != "closed" and e.target and self.now > e.opened + e.target
            }
        else:
            raise Reject("unknown")


class Cover:
    def __init__(self):
        self.today = 1
        self.policies = {}
        self.claims = {}

    def balances(self, i):
        p = self.policies[i]
        policies = [v for v in self.claims.values() if v.policy == i]
        reserved = sum(v.held for v in policies)
        paid = sum(sum(v.payments.values()) for v in policies)
        return reserved, paid, p.limit - reserved - paid

    def step(self, c, call):
        o, i, x, a, d = c.Op, c.ID, c.Ref, c.Actor, c.Day
        if o == "advance":
            expect(d > self.today, "stale")
            valid(d <= 365000)
            self.today = d
        elif o == "quote":
            new(self.policies, i)
            valid(
                positive(c.Amount) and 1 <= c.Tax <= 10000 and 0 <= c.Units < c.Amount
            )
            expect(call("charter", "unit", ID=c.Site)[c.Site].split(":")[3] == "active")
            self.policies[i] = Fact(
                site=c.Site,
                actor=a,
                limit=c.Amount,
                share=c.Tax,
                deductible=c.Units,
                status="quoted",
                start=0,
                end=0,
            )
        elif o == "bind":
            p = require(self.policies, i, "quoted")
            expect(a != p.actor, "separation")
            valid(self.today <= d <= 365000)
            call(
                "charter",
                "sign",
                ID=i,
                Actor=a,
                Ref=x,
                Site=p.site,
                Key="cover",
                Kind="procure",
                Amount=p.limit,
            )
            p.status, p.start, p.end = "bound", self.today, d
        elif o == "lapse":
            p = require(self.policies, i, "bound")
            expect(self.today > p.end, "early")
            p.status = "expired"
        elif o == "policy":
            p = get(self.policies, i)
            return row(
                i,
                p.site,
                p.actor,
                p.limit,
                p.share,
                p.deductible,
                p.status,
                p.start,
                p.end,
            )
        elif o == "exposure":
            get(self.policies, i)
            return row(i, *self.balances(i))
        elif o in ("close", "statement"):
            p = require(self.policies, i, "expired" if o == "close" else "closed")
            claims = [v for v in self.claims.values() if v.policy == i]
            if o == "close":
                expect(self.today > p.end + 30, "early")
                expect(
                    all(v.status in ("settled", "denied", "withdrawn") for v in claims),
                    "pending",
                )
                p.status = "closed"
            else:
                _, paid, unused = self.balances(i)
                return row(
                    i,
                    len(claims),
                    sum(v.status == "denied" for v in claims),
                    paid,
                    unused,
                    sum(v.cost + v.loss for v in claims),
                )
        else:
            return self.claim(c, call)

    def claim(self, c, call):
        o, i, x, k, a = c.Op, c.ID, c.Ref, c.Kind, c.Actor
        if o == "notify":
            new(self.claims, i)
            p = require(self.policies, x, "bound expired")
            expect(all(v.event != c.Key for v in self.claims.values()), "duplicate")
            expect(a != p.actor, "separation")
            asset, site, opened, closed, _, cost, loss = call(
                "outage", "finding", ID=c.Key
            )[c.Key].split(":")
            expect(site == p.site, "mismatch")
            expect(p.start <= (int(opened) + 23) // 24 <= p.end, "uncovered")
            lag = self.today - (int(closed) + 23) // 24
            expect(lag >= 0, "early")
            expect(lag <= 30, "late")
            self.claims[i] = Fact(
                policy=x,
                event=c.Key,
                actor=a,
                asset=asset,
                opened=opened,
                closed=closed,
                cost=int(cost),
                loss=int(loss),
                status="notified",
                adjuster="",
                held=0,
                history={},
                payments={},
            )
        elif o == "adjust":
            v = require(self.claims, i, "notified reopened")
            p = self.policies[v.policy]
            expect(a not in (v.actor, p.actor), "separation")
            valid(0 <= c.Amount <= min(v.loss, 1000000))
            share = (max(0, c.Amount + v.cost - p.deductible) * p.share + 5000) // 10000
            v.held = min(self.balances(v.policy)[2], share)
            v.history[str(len(v.history) + 1)] = fields(a, c.Amount, share, v.held)
            v.adjuster, v.status = a, "assessed"
        elif o == "respond":
            v = require(self.claims, i, "assessed")
            expect(v.actor == a, "denied")
            valid(k in ("agree", "object"))
            v.status = "agreed" if k == "agree" else "disputed"
        elif o == "withdraw":
            v = require(self.claims, i, "notified assessed reopened")
            expect(v.actor == a, "denied")
            v.status, v.held = "withdrawn", 0
        elif o in ("arbitrate", "authorize"):
            v = require(self.claims, i, "disputed" if o == "arbitrate" else "agreed")
            p = self.policies[v.policy]
            expect(a not in (v.actor, v.adjuster, p.actor), "separation")
            if o == "arbitrate":
                valid(k in ("uphold", "revise", "deny"))
                if k != "uphold":
                    v.held = 0
                v.status = {"uphold": "agreed", "revise": "reopened", "deny": "denied"}[
                    k
                ]
            else:
                expect(v.held, "empty")
                call(
                    "charter",
                    "sign",
                    ID="p/" + i,
                    Actor=a,
                    Ref=x,
                    Site=p.site,
                    Key="cover",
                    Kind="receive",
                    Amount=v.held,
                )
                v.status = "authorized"
        elif o == "claim":
            v = get(self.claims, i)
            return row(
                i,
                v.policy,
                v.event,
                v.actor,
                v.status,
                v.adjuster,
                v.held,
                sum(v.payments.values()),
                len(v.history),
            )
        elif o == "history":
            return get(self.claims, i).history
        elif o == "loss":
            v = get(self.claims, i)
            return row(i, v.asset, v.opened, v.closed, v.cost, v.loss)
        elif o == "clear":
            v = require(self.claims, i, "agreed")
            expect(v.held == 0)
            v.status = "settled"
        elif o == "apply":
            v = require(self.claims, i, "authorized partial")
            expect(
                all(x not in other.payments for other in self.claims.values()),
                "duplicate",
            )
            wire = call("treasury", "wire", ID=x)[x].split(":")
            expect(wire[7] == "final", "waiting")
            n = int(wire[1])
            expect(n <= v.held, "excess")
            v.held -= n
            v.payments[x] = n
            v.status = "partial" if v.held else "settled"
        elif o == "payments":
            return {j: str(n) for j, n in get(self.claims, i).payments.items()}
        else:
            raise Reject("unknown")
