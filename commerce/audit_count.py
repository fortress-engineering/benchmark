"""Reconstruct cycle count evidence from bin readings and decision records."""

from collections import Counter
from typing import NamedTuple

from .audit import Rejected, existing, fields, fresh, require, row


class Sheet(NamedTuple):
    line: str
    planner: str
    opened: int
    before: int
    reserved: int


class Count:
    def __init__(self):
        self.today = 1
        self.policies = {}
        self.lines = {}
        self.sheets = {}
        self.bins = {}
        self.readings = {}
        self.submissions = {}
        self.findings = {}
        self.approvals = {}
        self.postings = {}
        self.stale = set()
        self.abandoned = set()
        self.reports = {}
        self.by_line = {}
        self.by_sheet = {}

    def state(self, i):
        if i in self.abandoned:
            return "abandoned"
        if i in self.stale:
            return "obsolete"
        if i in self.postings:
            return "applied"
        if i in self.approvals:
            return "approved"
        if i not in self.submissions:
            return "counting"
        if i in self.findings or self.within(i):
            return "submitted"
        return "exceptional"

    def within(self, i):
        sheet = self.sheets[i]
        policy = self.policies[self.lines[sheet.line].ref]
        diff = abs(self.submissions[i][1])
        return diff <= policy.units and diff * 10000 <= sheet.before * policy.tax

    def line_history(self, line):
        due = self.lines[line].day
        current = "-"
        changes = []
        for i in self.by_line[line]:
            if i in self.postings:
                changes.append(self.submissions[i][1])
                due = self.postings[i] + self.policies[self.lines[line].ref].day
            elif i not in self.abandoned:
                current = i
        return due, current, changes

    def due(self, site):
        result = {}
        for i, line in self.lines.items():
            if line.site == site:
                due, current, _ = self.line_history(i)
                if current == "-" and self.today >= due:
                    late = self.today - due
                    policy = self.policies[line.ref]
                    result[i] = fields(
                        policy.sku, due, late, (late + 1) * policy.amount
                    )
        return result

    def tally(self, i):
        readings = self.readings[i]
        (first, a), (second, b), (final, d) = readings + [(0, "-")] * (
            3 - len(readings)
        )
        status = ("empty", "blind", "contested", "resolved")[len(readings)]
        if status == "contested" and first == second:
            status, final = "agreed", first
        return status, first, second, final, a, b, d

    def exposure(self, i):
        tallies = [self.tally(b) for b in self.by_sheet[i]]
        counts = Counter(t[0] for t in tallies)
        pending = len(tallies) - counts["agreed"] - counts["resolved"]
        return (
            len(tallies),
            pending,
            counts["contested"],
            counts["resolved"],
            sum(t[3] for t in tallies),
        )

    def run(self, c, contact):
        op, i, ref, actor, n = c.op, c.id, c.ref, c.actor, c.units
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "policy":
            fresh(self.policies, i)
            require(0 <= n <= 10000 and 1 <= c.amount <= 100000)
            require(1 <= c.day <= 365 and 0 <= c.tax <= 10000)
            self.policies[i] = c
        elif op == "register":
            fresh(self.lines, i)
            rule = existing(self.policies, ref)
            require(
                all(
                    line.site != c.site or self.policies[line.ref].sku != rule.sku
                    for line in self.lines.values()
                ),
                "duplicate",
            )
            self.lines[i] = c._replace(day=self.today)
            self.by_line[i] = []
        elif op == "due":
            return self.due(c.site)
        elif op == "classify":
            line = existing(self.lines, i)
            due, current, changes = self.line_history(i)
            return row(
                i,
                line.site,
                self.policies[line.ref].sku,
                due,
                current,
                len(changes),
                changes.count(0),
                -sum(min(x, 0) for x in changes),
                sum(max(x, 0) for x in changes),
            )
        elif op == "open":
            fresh(self.sheets, i)
            line = existing(self.lines, ref)
            require(self.line_history(ref)[1] == "-", "busy")
            sku = self.policies[line.ref].sku
            stock = contact(c, "warehouse", "stock", site=line.site, sku=sku)[
                sku
            ].split(":")
            require(stock[-1] == "open", "frozen")
            self.sheets[i] = Sheet(ref, actor, self.today, int(stock[0]), int(stock[1]))
            self.by_line[ref].append(i)
            self.by_sheet[i] = []
        elif op == "zone":
            fresh(self.bins, i)
            existing(self.sheets, ref)
            bins = self.by_sheet[ref]
            require(
                self.state(ref) == "counting"
                and not any(self.readings[b] for b in bins),
                "conflict",
            )
            require(all(self.bins[b][1] != c.key for b in bins), "duplicate")
            require(len(bins) < 100, "limit")
            self.bins[i] = ref, c.key
            self.readings[i] = []
            bins.append(i)
        elif op in ("tally", "observe", "check", "resolve"):
            sheet, key = existing(self.bins, i)
            if op == "tally":
                return row(i, sheet, key, *self.tally(i))
            required = {"observe": "empty", "check": "blind", "resolve": "contested"}
            require(
                self.tally(i)[0] == required[op] and self.state(sheet) == "counting",
                "conflict",
            )
            require(actor != self.sheets[sheet].planner, "forbidden")
            require(all(actor != a for _, a in self.readings[i]), "forbidden")
            require(0 <= n <= 10**6)
            self.readings[i].append((n, actor))
        elif op == "seal":
            fresh(self.reports, i)
            self.reports[i] = self.summary(c.site)
        elif op == "report":
            record = existing(self.reports, i)
            return row(i, *(record[:6] if c.version == 1 else record))
        elif op in (
            "sheet",
            "exposure",
            "submit",
            "investigate",
            "approve",
            "post",
            "abandon",
        ):
            return self.review(c, contact)
        else:
            raise Rejected("unknown")

    def review(self, c, contact):
        op, i, actor = c.op, c.id, c.actor
        sheet = existing(self.sheets, i)
        line = self.lines[sheet.line]
        policy = self.policies[line.ref]
        state = self.state(i)
        if op == "sheet":
            core = *sheet, state
            if c.version == 1:
                return row(i, *core)
            return row(
                i,
                *core,
                *self.submissions.get(i, (0, 0, 0)),
                *self.findings.get(i, ("-", "-")),
                self.approvals.get(i, "-"),
                self.postings.get(i, 0),
            )
        if op == "exposure":
            return row(i, *self.exposure(i))
        if op == "submit":
            require(state == "counting", "conflict")
            require(actor == sheet.planner, "forbidden")
            size, pending, _, _, actual = self.exposure(i)
            require(size, "empty")
            require(not pending, "pending")
            require(actual <= 10**6)
            require(actual >= sheet.reserved, "shortage")
            delta = actual - sheet.before
            self.submissions[i] = actual, delta, delta * policy.amount
        elif op in ("investigate", "approve"):
            require(
                state == ("exceptional" if op == "investigate" else "submitted"),
                "conflict",
            )
            participants = {a for b in self.by_sheet[i] for _, a in self.readings[b]}
            require(actor != sheet.planner and actor not in participants, "forbidden")
            if op == "investigate":
                require(c.kind in ("loss", "surplus", "mispick"))
                delta = self.submissions[i][1]
                require(c.kind != "loss" or delta < 0, "mismatch")
                require(c.kind != "surplus" or delta > 0, "mismatch")
                self.findings[i] = c.kind, actor
            else:
                require(
                    i not in self.findings or actor != self.findings[i][1], "forbidden"
                )
                self.approvals[i] = actor
        elif op == "post":
            if state == "applied":
                return
            require(state == "approved", "conflict")
            try:
                contact(
                    c,
                    "warehouse",
                    "adjust",
                    site=line.site,
                    sku=policy.sku,
                    units=self.submissions[i][0],
                    amount=sheet.before,
                    tax=sheet.reserved,
                    actor=self.approvals[i],
                )
            except Rejected as error:
                if str(error) != "stale":
                    raise
                self.stale.add(i)
            else:
                self.postings[i] = self.today
        elif op == "abandon":
            require(
                state in ("counting", "submitted", "exceptional", "obsolete"),
                "conflict",
            )
            require(actor == sheet.planner, "forbidden")
            self.abandoned.add(i)

    def summary(self, site):
        ids = [i for i, s in self.sheets.items() if self.lines[s.line].site == site]
        states = Counter(self.state(i) for i in ids)
        applied = [i for i in ids if i in self.postings]
        values = [self.submissions[i][2] for i in applied]
        return (
            site,
            self.today,
            len(applied),
            states["obsolete"],
            states["abandoned"],
            sum(self.within(i) for i in applied),
            sum(values),
            sum(map(abs, values)),
            -min([0, *values]),
            len(self.due(site)),
        )
