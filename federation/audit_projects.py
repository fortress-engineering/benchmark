"""In-memory, independent review of project delivery and component accounting."""

from dataclasses import dataclass, field


class Rejection(Exception):
    """A command failed a guard before committing any local change."""


def require(condition, code="conflict"):
    if not condition:
        raise Rejection(code)


def existing(records, key):
    require(key in records, "missing")
    return records[key]


def row(*fields):
    return ":".join(str(value) if value != "" else "-" for value in fields)


@dataclass
class Activity:
    project: str
    kind: str
    duration: int
    budget: int
    state: str = "unstarted"
    lead: str = ""
    start: int = 0
    percent: int = 0
    accepted: int = 0
    actual: int = 0
    predecessors: set = field(default_factory=set)


@dataclass
class Variation:
    task: str
    captured: int
    increase: int
    state: str = "proposed"


@dataclass
class Project:
    unit: str
    company: str
    manager: str
    budget: int
    promise: int
    state: str = "defining"
    authorized: int = 0
    start: int = 0
    closed: int = 0
    tasks: dict = field(default_factory=dict)
    baseline: dict = field(default_factory=dict)

    def plan(self, day):
        # Order by predecessor count, then propagate latest starts backwards.
        waiting = {k: len(t.predecessors) for k, t in self.tasks.items()}
        successors = {k: [] for k in self.tasks}
        for k, task in self.tasks.items():
            for parent in task.predecessors:
                successors[parent].append(k)
        ready = [k for k in waiting if not waiting[k]]
        finish = {}
        while ready:
            k = ready.pop()
            task = self.tasks[k]
            prior = max((finish[p] for p in task.predecessors), default=day - 1)
            finish[k] = prior + task.duration
            for child in successors[k]:
                waiting[child] -= 1
                if not waiting[child]:
                    ready.append(child)
        require(len(finish) == len(self.tasks), "cycle")
        dates = {}
        for k in reversed(finish):
            task = self.tasks[k]
            first = finish[k] - task.duration + 1
            limit = min((dates[c][2] for c in successors[k]), default=self.promise + 1)
            latest = limit - task.duration
            dates[k] = first, finish[k], latest, latest - first
        return dates

    def performance(self, day):
        cutoff = self.closed or day
        planned = sum(
            cost for dates, cost in self.baseline.values() if dates[1] <= cutoff
        )
        earned = sum(t.budget * t.percent // 100 for t in self.tasks.values())
        actual = sum(t.actual for t in self.tasks.values())
        return planned, earned, actual, earned - planned, earned - actual


@dataclass
class Asset:
    project: str
    company: str
    unit: str
    cost: int
    controller: str
    state: str = "building"
    commission: int = 0
    parts: dict = field(default_factory=dict)


@dataclass
class Component:
    asset: str
    cost: int
    residual: int
    life: int
    state: str = "staged"
    base: int = 0
    offset: int = 0
    impaired: int = 0
    entries: dict = field(default_factory=dict)
    sale: tuple | None = None
    pending: bool = False

    def value_at(self, elapsed):
        # Only the open segment is needed. Each past posting stores both books.
        span = self.life - self.offset
        return self.base - (self.base - self.residual) * (elapsed - self.offset) // span

    @property
    def book(self):
        return self.value_at(len(self.entries))

    def schedule(self, month):
        start = month + int(month in self.entries)
        elapsed = len(self.entries)
        count = min(self.life - elapsed, 1201 - start)
        return {
            str(start + i): str(
                self.value_at(elapsed + i) - self.value_at(elapsed + i + 1)
            )
            for i in range(count)
        }


@dataclass
class Assessment:
    component: str
    month: int
    value: int
    remaining: int
    state: str = "proposed"
    loss: int = 0


class Review:
    def __init__(self, peer):
        self.peer = peer
        self.day = self.month = 1
        self.projects = {}
        self.tasks = {}
        self.changes = {}
        self.costs = {}
        self.sources = set()
        self.assets = {}
        self.parts = {}
        self.assessments = {}
        self.seals = {}

    def execute(self, command: dict):
        try:
            service = command.get("Service")
            if service == "project":
                rows = self.project(command)
            elif service == "assets":
                rows = self.account(command)
            else:
                raise Rejection("unknown")
            return {"Code": "ok", "Rows": rows}
        except Rejection as error:
            return {"Code": str(error), "Rows": None}

    def contact(self, caller, service, operation, identifier, **fields):
        fault = caller.get("Fault")
        require(fault != "offline", "deferred")
        request = dict(Service=service, Op=operation, ID=identifier, **fields)
        if service == "project":
            reply = self.execute(request)
        else:
            reply = self.peer(request, caller["Service"])
        require(
            fault != "lost" and reply["Code"] not in ("offline", "lost"), "deferred"
        )
        require(reply["Code"] == "ok", reply["Code"])
        if reply["Rows"] is not None:
            return reply["Rows"][identifier].split(":")

    def sign(self, c, mandate, unit, amount):
        self.contact(
            c,
            "charter",
            "sign",
            c["ID"],
            Ref=mandate,
            Site=unit,
            Actor=c["Actor"],
            Key=c["Service"],
            Kind="procure",
            Amount=amount,
        )

    def source_cost(self, c, kind, company):
        key = c["Key"]
        require((kind, key) not in self.sources, "duplicate")
        if kind == "labor":
            shift = self.contact(c, "roster", "record", key)
            require(shift[3] == company, "mismatch")
            charge = int(shift[7]) * int(shift[8])
        elif kind == "materials":
            entry = self.contact(c, "plant", "entry", key)
            charge = int(entry[5]) + int(entry[6])
        else:
            wire = self.contact(c, "treasury", "wire", key)
            require(wire[7] == "final", "waiting")
            charge = int(wire[1]) + int(wire[2])
        require(1 <= charge <= 1_000_000, "invalid")
        return charge

    def dependency(self, op, k, ref):
        task = existing(self.tasks, k)
        if op == "precede":
            require(task.state == "unstarted")
        prior = existing(self.tasks, ref)
        if op == "precede":
            require(prior.state == "unstarted")
        require(task.project == prior.project, "mismatch")
        require(self.projects[task.project].state == "defining")
        if op == "detach":
            require(ref in task.predecessors, "missing")
            task.predecessors.remove(ref)
            return
        require(ref not in task.predecessors, "duplicate")
        stack, seen = [ref], set()
        while stack:
            node = stack.pop()
            require(node != k, "cycle")
            if node not in seen:
                seen.add(node)
                stack.extend(self.tasks[node].predecessors)
        task.predecessors.add(ref)

    def project(self, c):
        op, k, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, kind = c.get("Actor", ""), c.get("Kind", "")
        day, units, amount = c.get("Day", 0), c.get("Units", 0), c.get("Amount", 0)
        if op == "advance":
            require(day > self.day, "stale")
            require(day <= 365000, "invalid")
            self.day = day
        elif op == "charter":
            require(k not in self.projects, "duplicate")
            require(1 <= amount <= 1_000_000 and self.day <= day <= 365000, "invalid")
            unit = self.contact(c, "charter", "unit", c["Site"])
            require(unit[3] == "active")
            self.projects[k] = Project(c["Site"], unit[0], actor, amount, day)
        elif op == "task":
            require(k not in self.tasks, "duplicate")
            p = existing(self.projects, ref)
            require(p.state == "defining")
            require(kind in ("labor", "materials", "external"), "invalid")
            require(1 <= units <= 3650 and 1 <= amount <= 1_000_000, "invalid")
            self.tasks[k] = p.tasks[k] = Activity(ref, kind, units, amount)
        elif op in ("precede", "detach"):
            self.dependency(op, k, ref)
        elif op in ("plan", "freeze"):
            p = existing(self.projects, k)
            require(p.state == "defining")
            require(self.day <= day <= 365000, "invalid")
            dates = p.plan(day)
            if op == "plan":
                return {name: row(*values) for name, values in dates.items()}
            require(p.tasks, "empty")
            total = sum(t.budget for t in p.tasks.values())
            require(total <= p.budget, "budget")
            require(all(values[3] >= 0 for values in dates.values()), "late")
            p.baseline = {name: (dates[name], t.budget) for name, t in p.tasks.items()}
            p.authorized, p.start, p.state = total, day, "scheduled"
        elif op in ("baseline", "report"):
            p = existing(self.projects, k)
            require(p.state != "defining")
            if op == "baseline":
                return {name: row(*values) for name, (values, _) in p.baseline.items()}
            return {k: row(*p.performance(self.day))}
        elif op == "project":
            p = existing(self.projects, k)
            return {
                k: row(
                    p.unit,
                    p.company,
                    p.manager,
                    p.budget,
                    p.promise,
                    p.state,
                    p.authorized,
                )
            }
        elif op == "release":
            p = existing(self.projects, k)
            require(p.state == "scheduled")
            require(actor != p.manager, "separation")
            self.sign(c, ref, p.unit, p.authorized)
            p.state = "delivering"
        elif op == "start":
            t = existing(self.tasks, k)
            p = self.projects[t.project]
            require(t.state == "unstarted" and p.state == "delivering")
            require(self.day >= p.baseline[k][0][0], "early")
            require(
                all(0 < self.tasks[j].accepted < self.day for j in t.predecessors),
                "blocked",
            )
            t.lead, t.start, t.state = actor, self.day, "running"
        elif op == "update":
            t = existing(self.tasks, k)
            require(t.state == "running")
            require(actor == t.lead, "denied")
            require(units > t.percent, "stale")
            require(units <= 100, "invalid")
            t.percent = units
            if units == 100:
                t.state = "ready"
        elif op == "check":
            t = existing(self.tasks, k)
            require(t.state == "ready")
            require(
                actor not in (t.lead, self.projects[t.project].manager), "separation"
            )
            require(kind in ("pass", "rework"), "invalid")
            if kind == "pass":
                t.state, t.accepted = "accepted", self.day
            else:
                t.state, t.percent = "running", 50
        elif op == "post":
            require(k not in self.costs, "duplicate")
            t = existing(self.tasks, ref)
            require(t.state in ("running", "ready"))
            charge = self.source_cost(c, t.kind, self.projects[t.project].company)
            require(t.actual + charge <= t.budget, "budget")
            self.sources.add((t.kind, c["Key"]))
            self.costs[k] = ref, c["Key"], charge
            t.actual += charge
        elif op == "cost":
            return {k: row(*existing(self.costs, k))}
        elif op == "activity":
            t = existing(self.tasks, k)
            return {
                k: row(
                    t.project,
                    t.kind,
                    t.duration,
                    t.budget,
                    t.state,
                    t.lead,
                    t.start,
                    t.percent,
                    t.accepted,
                    t.actual,
                )
            }
        elif op == "change":
            require(k not in self.changes, "duplicate")
            t = existing(self.tasks, ref)
            p = self.projects[t.project]
            require(t.state in ("unstarted", "running") and p.state == "delivering")
            require(actor == p.manager, "denied")
            require(1 <= amount <= 1_000_000, "invalid")
            self.changes[k] = Variation(ref, t.budget, amount)
        elif op == "decide":
            change = existing(self.changes, k)
            require(change.state == "proposed")
            t = self.tasks[change.task]
            p = self.projects[t.project]
            require(actor != p.manager, "separation")
            require(kind in ("deny", "accept"), "invalid")
            if kind == "deny":
                change.state = "denied"
            else:
                require(t.state in ("unstarted", "running") and p.state == "delivering")
                require(t.budget == change.captured, "stale")
                require(p.authorized + change.increase <= p.budget, "budget")
                t.budget += change.increase
                p.authorized += change.increase
                change.state = "approved"
        elif op == "variation":
            change = existing(self.changes, k)
            return {k: row(change.task, change.captured, change.increase, change.state)}
        elif op == "close":
            p = existing(self.projects, k)
            require(p.state == "delivering")
            require(all(t.state == "accepted" for t in p.tasks.values()), "incomplete")
            require(
                not any(
                    ch.task in p.tasks and ch.state == "proposed"
                    for ch in self.changes.values()
                ),
                "pending",
            )
            p.closed, p.state = self.day, "closed"
        elif op == "certificate":
            p = existing(self.projects, k)
            require(p.state in ("closed", "archived"))
            fields = (
                p.company,
                p.unit,
                p.start,
                p.closed,
                p.budget,
                p.performance(self.day)[2],
            )
            if c.get("Version") != 1:
                fields += (p.manager,)
            return {k: row(*fields)}
        elif op == "archive":
            p = existing(self.projects, k)
            require(p.state == "closed")
            p.state = "archived"
        else:
            raise Rejection("unknown")

    def seal(self, k):
        require(k not in self.seals, "duplicate")
        month = self.month
        parts = self.parts.values()
        require(not any(t.pending for t in parts), "pending")
        require(
            all(t.state != "service" or month in t.entries for t in parts), "incomplete"
        )
        require(month < 1200, "limit")
        held = [t for t in parts if t.state in ("service", "mature")]
        gross = sum(t.cost for t in held)
        expense = sum(t.entries[month][1] for t in parts if month in t.entries)
        loss = sum(a.loss for a in self.assessments.values() if a.month == month)
        carrying = sum(t.book for t in held)
        gain = sum(t.sale[3] for t in parts if t.sale and t.sale[0] == month)
        self.seals[k] = row(month, gross, expense, loss, carrying, gain)
        self.month += 1

    def account(self, c):
        op, k, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, kind = c.get("Actor", ""), c.get("Kind", "")
        amount, tax, units = c.get("Amount", 0), c.get("Tax", 0), c.get("Units", 0)
        month = self.month
        if op == "acquire":
            require(k not in self.assets, "duplicate")
            require(all(a.project != ref for a in self.assets.values()), "duplicate")
            cert = self.contact(c, "project", "certificate", ref)
            require(actor != cert[6], "separation")
            cost = int(cert[5])
            require(cost > 0, "empty")
            self.assets[k] = Asset(ref, cert[0], cert[1], cost, actor)
        elif op == "component":
            require(k not in self.parts, "duplicate")
            a = existing(self.assets, ref)
            require(a.state == "building")
            require(
                1 <= amount <= 1_000_000 and 0 <= tax < amount and 1 <= units <= 600,
                "invalid",
            )
            require(sum(t.cost for t in a.parts.values()) + amount <= a.cost, "excess")
            self.parts[k] = a.parts[k] = Component(ref, amount, tax, units)
        elif op == "remove":
            t = existing(self.parts, k)
            require(t.state == "staged")
            t.state = "removed"
            del self.assets[t.asset].parts[k]
        elif op == "activate":
            a = existing(self.assets, k)
            require(a.state == "building")
            require(sum(t.cost for t in a.parts.values()) == a.cost, "incomplete")
            require(actor != a.controller, "separation")
            self.sign(c, c["Key"], a.unit, a.cost)
            a.state, a.commission = "active", month
            for t in a.parts.values():
                t.base, t.state = t.cost, "service"
        elif op == "register":
            a = existing(self.assets, k)
            return {
                k: row(
                    a.project,
                    a.company,
                    a.unit,
                    a.cost,
                    a.controller,
                    a.state,
                    a.commission,
                )
            }
        elif op == "part":
            t = existing(self.parts, k)
            fields = (
                t.asset,
                t.cost,
                t.residual,
                t.life,
                t.state,
                t.book,
                len(t.entries),
            )
            if c.get("Version") != 1:
                accumulated = sum(entry[1] for entry in t.entries.values())
                fields += (accumulated, t.impaired)
            return {k: row(*fields)}
        elif op == "charge":
            t = existing(self.parts, k)
            require(t.state == "service" and month not in t.entries)
            require(not t.pending, "pending")
            opening, closing = t.book, t.value_at(len(t.entries) + 1)
            t.entries[month] = opening, opening - closing, closing
            if len(t.entries) == t.life:
                t.state = "mature"
        elif op == "detail":
            t = existing(self.parts, k)
            require(1 <= c.get("Day", 0) <= 1200, "invalid")
            return {k: row(*existing(t.entries, c["Day"]))}
        elif op == "undo":
            t = existing(self.parts, k)
            require(t.state in ("service", "mature"))
            require(month in t.entries, "missing")
            require(actor == self.assets[t.asset].controller, "denied")
            del t.entries[month]
            t.state = "service"
        elif op == "close":
            self.seal(k)
        elif op == "statement":
            return {k: existing(self.seals, k)}
        elif op == "current":
            return {"month": str(month)}
        elif op == "assess":
            require(k not in self.assessments, "duplicate")
            t = existing(self.parts, ref)
            require(t.state == "service")
            require(month not in t.entries, "posted")
            require(not t.pending, "pending")
            require(actor == self.assets[t.asset].controller, "denied")
            require(
                t.residual <= amount <= t.book and 1 <= units <= 600 - len(t.entries),
                "invalid",
            )
            self.assessments[k] = Assessment(ref, month, amount, units)
            t.pending = True
        elif op == "decide":
            proposal = existing(self.assessments, k)
            require(proposal.state == "proposed")
            t = self.parts[proposal.component]
            require(actor != self.assets[t.asset].controller, "separation")
            require(kind in ("approve", "reject"), "invalid")
            t.pending = False
            if kind == "reject":
                proposal.state = "rejected"
            else:
                proposal.loss = t.book - proposal.value
                proposal.state = "approved"
                t.impaired += proposal.loss
                t.offset, t.base = len(t.entries), proposal.value
                t.life = t.offset + proposal.remaining
        elif op == "assessment":
            q = existing(self.assessments, k)
            return {k: row(q.component, q.month, q.value, q.remaining, q.state, q.loss)}
        elif op == "dispose":
            t = existing(self.parts, k)
            require(t.state in ("service", "mature"))
            require(month not in t.entries, "posted")
            require(not t.pending, "pending")
            a = self.assets[t.asset]
            require(actor != a.controller, "separation")
            require(0 <= amount <= 1_000_000, "invalid")
            t.sale = month, actor, amount, amount - t.book
            t.state = "disposed"
            if all(part.state == "disposed" for part in a.parts.values()):
                a.state = "retired"
        elif op == "sale":
            t = existing(self.parts, k)
            require(t.state == "disposed")
            return {k: row(*t.sale)}
        elif op == "schedule":
            t = existing(self.parts, k)
            require(t.state in ("service", "mature"))
            return t.schedule(month)
        else:
            raise Rejection("unknown")
