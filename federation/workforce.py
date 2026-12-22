"""Hourly allocation simulation and independent wage calculation."""

from types import SimpleNamespace as Fact
from commerce.model import get, new, expect, Reject
from .oracle import fields, row, valid, positive


def dates(hours, period=24):
    return [(h - 1) // period + 1 for h in hours]


def check_status(table, key, wanted):
    item = get(table, key)
    expect(item.status in wanted.split())
    return item


class Roster:
    def __init__(self):
        self.now = 1
        self.offices = {}
        self.people = {}
        self.skills = {}
        self.holidays = set()
        self.leaves = {}
        self.shifts = {}

    def commitments(self):
        return {
            i: s
            for i, s in self.shifts.items()
            if s.status in {"published", "working", "filed", "approved"}
        }

    def certified(self, s):
        valid_until = dates([s.end - 1])[0]
        expect(
            any(
                k.person == s.person
                and k.kind == s.kind
                and k.end >= valid_until
                and k.status == "current"
                for k in self.skills.values()
            ),
            "credential",
        )

    def peak(self, key, extra=None):
        counts = {}
        visits = list(self.commitments().values())
        if extra:
            visits.append(extra)
        for s in visits:
            if s.office == key:
                for h in range(s.start, s.end):
                    counts[h] = counts.get(h, 0) + 1
        return max(counts.values(), default=0)

    def step(self, c, call):
        o, i, x, a, n, t, d, u = (
            c.Op,
            c.ID,
            c.Ref,
            c.Actor,
            c.Amount,
            c.Kind,
            c.Day,
            c.Units,
        )
        if o == "office":
            new(self.offices, i)
            valid(positive(n))
            company, _, _, status = call("charter", "unit", ID=x)[x].split(":")
            expect(status == "active")
            self.offices[i] = Fact(unit=x, company=company, supervisor=a, limit=n)
        elif o == "limit":
            b = get(self.offices, i)
            valid(positive(n))
            expect(self.peak(i) <= n, "capacity")
            b.limit = n

        elif o == "person":
            new(self.people, i)
            get(self.offices, x)
            expect(all(p.actor != a for p in self.people.values()), "duplicate")
            valid(positive(n) and 1 <= u <= 48)
            self.people[i] = Fact(office=x, actor=a, wage=n, hours=u, status="employed")
        elif o in ("suspend", "restore", "revise", "worker"):
            p = get(self.people, i)
            if o == "worker":
                return row(i, p.office, p.actor, p.wage, p.hours, p.status)
            expect(p.status == ("suspended" if o == "restore" else "employed"))
            if o == "revise":
                valid(positive(n) and 1 <= u <= 48)
                p.wage, p.hours = n, u
            else:
                p.status = "employed" if o == "restore" else "suspended"
        elif o == "advance":
            expect(d > self.now, "stale")
            valid(d <= 1000001)
            self.now = d
        elif o == "skill":
            new(self.skills, i)
            get(self.people, x)
            valid(dates([self.now])[0] <= d <= 365000)
            self.skills[i] = Fact(person=x, kind=t, end=d, status="current")
        elif o == "invalidate":
            check_status(self.skills, i, "current").status = "revoked"
        elif o == "credential":
            j = get(self.skills, i)
            return row(i, j.person, j.kind, j.end, j.status)
        elif o == "holiday":
            get(self.offices, i)
            valid(1 <= d <= 365000)
            new(self.holidays, (i, d))
            self.holidays.add((i, d))
        elif o == "request":
            new(self.leaves, i)
            check_status(self.people, x, "employed")
            valid(self.now <= d and 1 <= u <= 720 and d + u <= 1000001)
            self.leaves[i] = Fact(person=x, start=d, end=d + u, status="requested")

        elif o == "decide":
            v = check_status(self.leaves, i, "requested")
            expect(a == self.offices[self.people[v.person].office].supervisor, "denied")
            valid(t in ("grant", "refuse"))
            if t == "grant":
                overlaps = [s for s in self.leaves.values() if s.status == "granted"]
                overlaps.extend(
                    s for s in self.commitments().values() if s.status != "approved"
                )
                expect(
                    all(
                        s.person != v.person or s.start >= v.end or v.start >= s.end
                        for s in overlaps
                    ),
                    "overlap",
                )
            v.status = "granted" if t == "grant" else "refused"
        elif o == "withdraw":
            v = check_status(self.leaves, i, "requested granted")
            expect(self.now < v.start, "late")
            v.status = "withdrawn"
        elif o == "absence":
            v = get(self.leaves, i)
            return row(i, v.person, v.start, v.end, v.status)
        elif o == "shift":
            new(self.shifts, i)
            get(self.offices, x)
            valid(d >= self.now and 1 <= u <= 12 and d + u <= 1000001)
            self.shifts[i] = Fact(
                office=x,
                kind=t,
                start=d,
                end=d + u,
                person="",
                status="open",
                rate=0,
                hours=0,
                entered=0,
                left=0,
                holidays=set(),
            )
        elif o == "load":
            get(self.offices, i)
            valid(positive(d))
            return {
                key: fields(s.person, s.kind, s.status)
                for key, s in self.commitments().items()
                if s.office == i and s.start <= d < s.end
            }
        elif o == "week":
            get(self.people, i)
            valid(1 <= d <= 5953)
            answer = {}
            for j, s in self.shifts.items():
                if s.person == i and s.status == "approved":
                    hours = {
                        h for h in range(s.entered, s.left) if (h - 1) // 168 + 1 == d
                    }
                    if hours:
                        answer[j] = fields(len(hours), len(hours & s.holidays))
            return answer
        else:
            return self.attend(c, call)

    def attend(self, c, call):
        o, i, a, x, d, u = c.Op, c.ID, c.Actor, c.Ref, c.Day, c.Units
        stages = dict(
            offer="open",
            retract="offered",
            publish="offered",
            cancel="open offered published",
            enter="published",
            miss="published",
            exit="working",
            amend="filed",
            approve="filed",
            record="approved",
            time="",
            duty="",
        )
        expect(o in stages, "unknown")
        s = get(self.shifts, i)
        expect(not stages[o] or s.status in stages[o].split())
        office = self.offices[s.office]
        p = self.people.get(s.person)
        if o == "offer":
            p = check_status(self.people, x, "employed")
            expect(self.offices[p.office].company == office.company, "mismatch")
            expect(self.now <= s.start, "late")
            s.person, s.status = x, "offered"
        elif o == "retract":
            s.person, s.status = "", "open"
        elif o == "publish":
            expect(office.supervisor == a, "denied")
            expect(self.now <= s.start, "late")
            expect(p.status == "employed")
            self.certified(s)
            expect(
                all(
                    v.end <= s.start or s.end <= v.start
                    for v in self.leaves.values()
                    if v.status == "granted" and v.person == s.person
                ),
                "absent",
            )
            others = [r for r in self.commitments().values() if r.person == s.person]
            gaps = [max(s.start - r.end, r.start - s.end) for r in others]
            expect(all(gap >= 0 for gap in gaps), "overlap")
            expect(all(gap >= 10 for gap in gaps), "rest")
            weeks = dates([h for r in others + [s] for h in range(r.start, r.end)], 168)
            expect(all(weeks.count(week) <= 60 for week in set(weeks)), "hours")
            expect(self.peak(s.office, s) <= office.limit, "capacity")
            s.rate, s.hours = p.wage, p.hours
            s.holidays = {
                h
                for h in range(s.start, s.end)
                if (s.office, (h - 1) // 24 + 1) in self.holidays
            }
            s.status = "published"

        elif o == "cancel":
            expect(self.now <= s.start, "late")
            s.status = "cancelled"
        elif o == "duty":
            return row(
                i,
                s.office,
                s.kind,
                s.start,
                s.end,
                s.person,
                s.status,
                *([] if c.Version == 1 else [s.rate, s.hours]),
            )
        elif o == "enter":
            expect(p.actor == a, "denied")
            expect(p.status == "employed")
            expect(s.start <= self.now < s.end, "outside")
            self.certified(s)
            s.entered, s.status = self.now, "working"
        elif o == "miss":
            expect(self.now >= s.end, "early")
            s.status = "absent"
        elif o == "exit":
            expect(a == p.actor, "denied")
            expect(self.now > s.entered, "early")
            s.left, s.status = min(s.end, self.now), "filed"
        elif o == "amend":
            expect(a == p.actor, "denied")
            valid(s.start <= d < d + u <= min(s.end, self.now))
            s.entered, s.left = d, d + u
        elif o == "approve":
            expect(a == office.supervisor and a != p.actor, "denied")
            call(
                "charter",
                "sign",
                ID=i,
                Ref=x,
                Site=office.unit,
                Actor=a,
                Key="roster",
                Kind="employ",
                Amount=s.left - s.entered,
            )
            s.status = "approved"
        elif o == "time":
            shifts = set(range(s.entered, s.left))
            return row(i, s.entered, s.left, len(shifts), len(shifts & s.holidays))
        else:
            flags = "".join(str(int(h in s.holidays)) for h in range(s.entered, s.left))
            return row(
                i,
                s.person,
                s.office,
                office.unit,
                office.company,
                p.actor,
                s.entered,
                s.left,
                s.rate,
                s.hours,
                *([] if c.Version == 1 else [flags]),
            )


class Payroll:
    def __init__(self):
        self.staff = {}
        self.runs = {}
        self.contributions = {}
        self.payments = {}

    def amounts(self, run, key):
        reserved = paid = 0
        for v in self.payments.values():
            if v.run == run and v.key == key:
                paid += v.amount * (v.status == "paid")
                reserved += v.amount * (v.status == "pending")
        return paid, reserved

    def included(self, run):
        return [
            v
            for v in self.contributions.values()
            if v.run == run and v.status == "included"
        ]

    def step(self, c, call):
        i, x, k, d, n, t, o = c.ID, c.Ref, c.Key, c.Day, c.Amount, c.Tax, c.Op
        if o == "enroll":
            new(self.staff, i)
            who = call("roster", "worker", ID=x)[x].split(":")[1]
            expect(i == who, "mismatch")
            valid(0 <= t <= 10000 and 0 <= n <= 1000000)
            self.staff[i] = Fact(worker=x, rate=t, allowance=n, status="active")
        elif o in ("change", "block", "unblock", "profile"):
            p = get(self.staff, i)
            if o == "profile":
                return row(i, p.worker, p.rate, p.allowance, p.status)
            expect(p.status == ("blocked" if o == "unblock" else "active"))
            if o == "change":
                valid(0 <= t <= 10000 and 0 <= n <= 1000000)
                p.rate, p.allowance = t, n
            else:
                p.status = "active" if o == "unblock" else "blocked"
        elif o == "run":
            new(self.runs, i)
            valid(1 <= d <= 5953)
            expect(
                all(
                    r.status == "void" or (r.company, r.week) != (x, d)
                    for r in self.runs.values()
                ),
                "duplicate",
            )
            self.runs[i] = Fact(
                company=x, week=d, actor=c.Actor, status="collecting", slips={}
            )

        elif o == "import":
            new(self.contributions, i)
            r = check_status(self.runs, x, "collecting")
            expect(all(v.shift != k for v in self.included(x)), "duplicate")
            worker, _, _, company, who, start, end, wage, hours, flags = call(
                "roster", "record", ID=k
            )[k].split(":")
            expect(company == r.company, "mismatch")
            begin = max(int(start), (r.week - 1) * 168 + 1)
            stop = min(int(end), r.week * 168 + 1)
            expect(stop > begin, "outside")
            expect(get(self.staff, who).worker == worker, "mismatch")
            self.contributions[i] = Fact(
                run=x,
                shift=k,
                identity=who,
                start=begin,
                end=stop,
                wage=int(wage),
                hours=int(hours),
                flags=flags[begin - int(start) : stop - int(start)],
                status="included",
            )
        elif o == "drop":
            v = check_status(self.contributions, i, "included")
            check_status(self.runs, v.run, "collecting")
            v.status = "removed"
        elif o == "source":
            v = get(self.contributions, i)
            return row(
                i,
                v.run,
                v.shift,
                v.identity,
                v.start,
                v.end,
                v.wage,
                v.hours,
                v.flags,
                v.status,
            )
        elif o == "verify":
            r = check_status(self.runs, i, "collecting")
            p = get(self.staff, x)
            truth = call("roster", "week", ID=p.worker, Day=r.week)
            actual = {
                v.shift: fields(v.end - v.start, v.flags.count("1"))
                for v in self.included(i)
                if v.identity == x
            }
            common = truth.keys() & actual.keys()
            match = sum(truth[j] == actual[j] for j in common)
            return row(
                i,
                match,
                len(truth) - len(common),
                len(actual) - len(common),
                len(common) - match,
            )

        elif o == "calculate":
            r = check_status(self.runs, i, "collecting")
            entries = self.included(i)
            expect(entries, "empty")
            for who in {v.identity for v in entries}:
                p = self.staff[who]
                expect(p.status == "active", "blocked")
                hourly = sorted(
                    (h, s.wage, s.hours, int(s.flags[h - s.start]))
                    for s in entries
                    if s.identity == who
                    for h in range(s.start, s.end)
                )
                gross = extended = holiday = 0
                for j, (_, wage, hours, special) in enumerate(hourly, 1):
                    extended += int(j > hours)
                    holiday += special
                    gross += wage * (1 + special) + ((wage + 1) // 2) * (j > hours)
                tax = (max(0, gross - p.allowance) * p.rate + 5000) // 10000
                r.slips[who] = len(hourly), extended, holiday, gross, tax, gross - tax
            r.status = "calculated"
        elif o == "reopen":
            r = check_status(self.runs, i, "calculated")
            r.status, r.slips = "collecting", {}
        elif o == "void":
            check_status(self.runs, i, "collecting calculated").status = "void"
        elif o == "slip":
            s = get(get(self.runs, i).slips, x)
            paid, _ = self.amounts(i, x)
            return row(x, *s, *([] if c.Version == 1 else [paid, s[-1] - paid]))
        elif o == "submit":
            check_status(self.runs, i, "calculated").status = "submitted"
        elif o == "authorize":
            r = check_status(self.runs, i, "submitted")
            expect(c.Actor != r.actor, "separation")
            call(
                "charter",
                "sign",
                ID=i,
                Ref=x,
                Site=c.Site,
                Actor=c.Actor,
                Key="payroll",
                Kind="release",
                Amount=len(r.slips),
            )
            r.status = "authorized"

        elif o == "release":
            new(self.payments, i)
            r = check_status(self.runs, x, "authorized")
            net = get(r.slips, k)[-1]
            valid(positive(n))
            expect(n + sum(self.amounts(x, k)) <= net, "balance")
            self.payments[i] = Fact(run=x, key=k, amount=n, wire="", status="pending")
        elif o == "cancel":
            check_status(self.payments, i, "pending").status = "cancelled"
        elif o == "confirm":
            v = check_status(self.payments, i, "pending")
            expect(all(j.wire != x for j in self.payments.values()), "duplicate")
            data = call("treasury", "wire", ID=x)[x].split(":")
            expect(data[-1] == "final", "waiting")
            expect(int(data[1]) == v.amount, "mismatch")
            v.wire, v.status = x, "paid"
        elif o == "payment":
            v = get(self.payments, i)
            return row(i, v.run, v.key, v.amount, v.status, v.wire)
        elif o == "close":
            r = check_status(self.runs, i, "authorized")
            expect(
                all(self.amounts(i, j)[0] == s[-1] for j, s in r.slips.items()),
                "balance",
            )
            r.status = "closed"
        elif o == "summary":
            r = get(self.runs, i)
            return row(
                i,
                r.company,
                r.week,
                r.actor,
                r.status,
                len(r.slips),
                sum(s[3] for s in r.slips.values()),
                sum(s[4] for s in r.slips.values()),
                sum(self.amounts(i, j)[0] for j in r.slips),
            )
        elif o == "liability":
            result = {}
            for j, r in self.runs.items():
                if r.company != i or r.status not in ("authorized", "closed"):
                    continue
                result[j] = fields(
                    r.week,
                    sum(
                        s[-1] - self.amounts(j, name)[0] for name, s in r.slips.items()
                    ),
                    sum(self.amounts(j, name)[1] for name in r.slips),
                    sum(s[4] for s in r.slips.values()),
                )
            return result
        else:
            raise Reject("unknown")
