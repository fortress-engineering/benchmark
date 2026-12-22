"""Independent ledger audit. Derive historical views from immutable postings
and the creation period of each account. Keep drafts separate from postings.
"""

from collections import Counter
from typing import NamedTuple

from .audit import Rejected, existing, fields, fresh, require, row


class Account(NamedTuple):
    kind: str
    groups: tuple
    created: int
    posting: bool


class Journal(NamedTuple):
    center: str
    period: int
    preparer: str
    reason: str = "ordinary"
    original: str = "-"


class Line(NamedTuple):
    journal: str
    account: str
    amount: int


def shares(weights, amount):
    """Allocate the magnitude before applying the sign.

    >>> shares({"C": 1, "B": 1, "A": 1}, -5)
    {'C': -1, 'B': -2, 'A': -2}
    >>> shares({"A": 3, "B": 2}, 7)
    {'A': 4, 'B': 3}
    """
    total = sum(weights.values())
    quotient = {}
    priority = []
    for account, weight in weights.items():
        quotient[account], remainder = divmod(abs(amount) * weight, total)
        priority.append((-remainder, account))
    pennies = abs(amount) - sum(quotient.values())
    for _, account in sorted(priority)[:pennies]:
        quotient[account] += 1
    require(all(quotient.values()), "dust")
    sign = -1 if amount < 0 else 1
    return {a: sign * n for a, n in quotient.items()}


class Ledger:
    def __init__(self):
        self.accounts = {}
        self.frozen = set()
        self.managers = {}
        self.grants = {}
        self.revoked = set()
        self.limits = {}
        self.weight_ids = set()
        self.templates = {}
        self.distributions = {}
        self.journals = {}
        self.lines = {}
        self.by_journal = {}
        self.removed = set()
        self.submitted = set()
        self.voided = set()
        self.bindings = {}
        self.approved = {}
        self.closed = {}

    @property
    def period(self):
        return len(self.closed) + 1

    def mandate(self, actor, role):
        require(
            any(
                g.ref == actor
                and g.kind == role
                and g.day >= self.period
                and g.id not in self.revoked
                for g in self.grants.values()
            ),
            "forbidden",
        )

    def account(self, key, posting):
        account = existing(self.accounts, key)
        require(account.posting == posting, "mismatch")
        return account

    def stage(self, i):
        if i in self.approved:
            return "posted"
        if i in self.voided:
            return "void"
        return "submitted" if i in self.submitted else "draft"

    def journal(self, i, *allowed):
        j = existing(self.journals, i)
        require(not allowed or self.stage(i) in allowed, "conflict")
        return j

    def active(self, i):
        return (self.lines[k] for k in self.by_journal[i] if k not in self.removed)

    def preview(self, i):
        totals = Counter()
        for line in self.active(i):
            totals[line.account] += line.amount
        return totals

    def append(self, i, additions):
        require(len(self.by_journal[i]) + len(additions) <= 32, "limit")
        self.lines.update(additions)
        self.by_journal[i].extend(additions)

    def expense(self, i):
        return sum(
            line.amount
            for line in self.active(i)
            if self.accounts[line.account].kind == "expense"
        )

    def spent(self, center):
        return sum(
            self.expense(i)
            for i in self.approved
            if self.journals[i].period == self.period
            and self.journals[i].center == center
        )

    def run(self, c, contact):
        op, i, ref, kind = c.op, c.id, c.ref, c.kind
        if op in ("group", "account"):
            fresh(self.accounts, i)
            parents = ()
            if op == "group":
                require(kind in ("asset", "expense", "equity", "debt", "income"))
            if ref or op == "account":
                parent = self.account(ref, False)
                if op == "group":
                    require(parent.kind == kind, "mismatch")
                    require(len(parent.groups) < 5, "limit")
                kind = parent.kind
                parents = parent.groups + (ref,)
            self.accounts[i] = Account(kind, parents, self.period, op == "account")
        elif op in ("freeze", "restore"):
            self.account(i, True)
            require((i in self.frozen) == (op == "restore"), "conflict")
            self.frozen.symmetric_difference_update({i})
        elif op == "center":
            fresh(self.managers, i)
            self.managers[i] = c.actor
        elif op == "grant":
            fresh(self.grants, i)
            require(kind in ("prepare", "approve", "audit") and c.day >= self.period)
            self.grants[i] = c
        elif op == "revoke":
            existing(self.grants, i)
            require(i not in self.revoked, "conflict")
            self.revoked.add(i)
        elif op in ("budget", "allowance"):
            manager = existing(self.managers, i)
            if op == "allowance":
                limit = self.limits.get((self.period, i), 0)
                spent = self.spent(i)
                return row(i, self.period, manager, limit, spent, limit - spent)
            require(c.day == self.period, "stale")
            require(c.actor == manager, "forbidden")
            require(0 < c.amount <= 10**12)
            require(c.amount >= self.spent(i), "exposure")
            self.limits[self.period, i] = c.amount
        elif op in ("journal", "correction", "reverse"):
            self.create(c)
        elif op in ("weights", "line", "redact", "distribute", "split", "detail"):
            return self.entries(c)
        elif op in (
            "submit",
            "void",
            "approve",
            "attach",
            "preview",
            "status",
            "source",
            "chain",
        ):
            return self.review(c, contact)
        elif op in ("close", "historical", "income", "trial"):
            return self.reporting(c)
        else:
            raise Rejected("unknown")

    def create(self, c):
        i, ref = c.id, c.ref
        fresh(self.journals, i)
        if c.op == "journal":
            existing(self.managers, ref)
            require(c.day == self.period, "stale")
            self.mandate(c.actor, "prepare")
            journal = Journal(ref, self.period, c.actor)
        else:
            prior = self.journal(ref, "posted")
            require(prior.reason == "ordinary", "conflict")
            require(prior.period < self.period, "open")
            if c.op == "reverse":
                require(
                    all(
                        j.original != ref or j.reason != "reversal" or k in self.voided
                        for k, j in self.journals.items()
                    ),
                    "duplicate",
                )
            self.mandate(c.actor, "prepare")
            require(self.approved[ref] != c.actor, "forbidden")
            reason = "reversal" if c.op == "reverse" else "correction"
            journal = Journal(prior.center, self.period, c.actor, reason, ref)
        self.journals[i] = journal
        self.by_journal[i] = []
        if c.op == "reverse":
            originals = sorted(set(self.by_journal[ref]) - self.removed)
            for index, key in enumerate(originals, 1):
                line = self.lines[key]
                self.append(i, {f"V~{i}~{index}": Line(i, line.account, -line.amount)})
            self.submitted.add(i)

    def entries(self, c):
        op, i, ref, key = c.op, c.id, c.ref, c.key
        if op == "weights":
            fresh(self.weight_ids, i)
            self.account(key, True)
            template = self.templates.get(ref, {})
            fresh(template, key)
            require(1 <= c.units <= 10000)
            require(len(template) < 16, "limit")
            self.weight_ids.add(i)
            self.templates.setdefault(ref, {})[key] = c.units
        elif op == "split":
            return {k: str(n) for k, n in existing(self.distributions, i).items()}
        elif op in ("redact", "detail"):
            line = existing(self.lines, i)
            if op == "detail":
                return row(i, *line, "removed" if i in self.removed else "active")
            self.journal(line.journal, "draft")
            require(i not in self.removed, "conflict")
            self.removed.add(i)
        else:
            fresh(self.lines if op == "line" else self.distributions, i)
            self.journal(ref, "draft")
            if op == "line":
                self.account(key, True)
                require(0 < abs(c.amount) <= 10**12)
                self.append(ref, {i: Line(ref, key, c.amount)})
            else:
                template = existing(self.templates, key)
                require(len(template) >= 2 and 0 < abs(c.amount) <= 10**12)
                portions = shares(template, c.amount)
                self.append(
                    ref, {f"D~{i}~{a}": Line(ref, a, n) for a, n in portions.items()}
                )
                self.distributions[i] = portions

    def review(self, c, contact):
        op, i, actor = c.op, c.id, c.actor
        j = self.journal(i)
        if op == "preview":
            return {a: str(n) for a, n in self.preview(i).items()}
        if op == "status":
            base = (
                j.center,
                j.period,
                j.preparer,
                self.stage(i),
                self.approved.get(i, "-"),
            )
            if c.version == 1:
                return row(i, *base)
            return row(i, *base, j.reason, j.original)
        if op == "chain":
            require(j.reason == "ordinary", "conflict")
            return {
                k: fields(adj.reason, adj.period, self.approved[k])
                for k, adj in self.journals.items()
                if adj.original == i and k in self.approved
            }
        if op == "source":
            kind, ref, amount = self.bindings.get(i, ("-", "-", 0))
            return row(i, kind, ref.replace("P:", "P~"), amount)
        if op == "void":
            self.journal(i, "draft", "submitted")
            require(actor == j.preparer, "forbidden")
            self.voided.add(i)
            self.bindings.pop(i, None)
        elif op == "submit":
            self.journal(i, "draft")
            require(actor == j.preparer, "forbidden")
            self.mandate(actor, "prepare")
            totals = self.preview(i)
            require(sum(totals.values()) == 0, "unbalanced")
            require(sum(n != 0 for n in totals.values()) >= 2, "empty")
            self.submitted.add(i)
        elif op == "attach":
            self.journal(i, "submitted")
            require(j.reason == "ordinary" and i not in self.bindings, "conflict")
            self.attach(c, contact)
        elif op == "approve":
            self.journal(i, "submitted")
            self.mandate(actor, "approve")
            require(actor not in (j.preparer, self.managers[j.center]), "forbidden")
            require(self.frozen.isdisjoint(self.preview(i)), "frozen")
            limit = self.limits.get((self.period, j.center), 0)
            require(self.spent(j.center) + self.expense(i) <= limit, "budget")
            self.approved[i] = actor

    def attach(self, c, contact):
        routes = {
            "build": ("plant", "entry"),
            "sale": ("sales", "receivable"),
            "service": ("service", "invoice"),
            "payout": ("merchant", "payment"),
            "refund": ("merchant", "payment"),
        }
        require(c.kind in routes)
        route = routes[c.kind]
        require(
            all(routes[k] != route or r != c.ref for k, r, _ in self.bindings.values()),
            "duplicate",
        )
        data = contact(c, *route, id=c.ref)[c.ref].split(":")
        if c.kind == "build":
            amount = int(data[5]) + int(data[6])
        elif c.kind == "sale":
            amount = int(data[3])
        elif c.kind == "service":
            amount = int(data[0])
        else:
            require(data[0] == c.kind, "mismatch")
            require(data[4] in ("settled", "reversed"), "waiting")
            amount = int(data[2])
        require(
            sum(n for n in self.preview(c.id).values() if n > 0) == amount, "mismatch"
        )
        self.bindings[c.id] = c.kind, c.ref, amount

    def reporting(self, c):
        period = self.period if c.op == "trial" else c.day
        if c.op == "close":
            require(period == self.period, "stale")
            self.mandate(c.actor, "audit")
            require(
                len(self.approved) + len(self.voided) == len(self.journals), "pending"
            )
            require(
                all(
                    c.actor not in (self.journals[i].preparer, approver)
                    for i, approver in self.approved.items()
                    if self.journals[i].period == period
                ),
                "forbidden",
            )
            self.closed[period] = c.actor
            return
        if c.op != "trial":
            closer = existing(self.closed, period)
        if c.op == "income":
            net = Counter()
            count = 0
            for i in self.approved:
                if self.journals[i].period == period:
                    count += 1
                    for line in self.active(i):
                        net[self.accounts[line.account].kind] += line.amount
            revenue, expense = -net["income"], net["expense"]
            return row(period, revenue, expense, revenue - expense, closer, count)
        account = existing(self.accounts, c.id)
        require(account.created <= period, "missing")
        opening = debit = credit = 0
        for i in self.approved:
            booked = self.journals[i].period
            if booked > period:
                continue
            for line in self.active(i):
                if (
                    c.id != line.account
                    and c.id not in self.accounts[line.account].groups
                ):
                    continue
                if booked < period:
                    opening += line.amount
                elif line.amount > 0:
                    debit += line.amount
                else:
                    credit -= line.amount
        if c.op == "historical" and c.version == 1:
            return row(c.id, account.kind, opening, debit, credit)
        return row(c.id, account.kind, opening, debit, credit, opening + debit - credit)
