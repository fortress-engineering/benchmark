"""Independent assurance audit. Preserve peer observations and derive each
status and exposure count from the decisions recorded against that observation.
"""

from collections import Counter
from typing import NamedTuple

from .audit import Rejected, existing, fresh, require, row


class Incident(NamedTuple):
    lot: str
    sku: str
    severity: str
    reporter: str
    opened: int
    jobs: dict
    scope: int


class Alert(NamedTuple):
    incident: str
    bulletin: str
    site: str


class Candidate(NamedTuple):
    alert: str
    device: str
    owner: str
    sale: str
    observed: int


class Assurance:
    def __init__(self):
        self.today = 1
        self.incidents = {}
        self.pairs = set()
        self.mandates = {}
        self.dismissed = {}
        self.closed = {}
        self.alerts = {}
        self.sites = set()
        self.holds = {}
        self.isolated = set()
        self.grades = {}
        self.disposed = set()
        self.notices = {}
        self.devices = set()
        self.offers = {}
        self.excluded = set()
        self.notified = {}
        self.acknowledged = set()
        self.repairs = {}
        self.tickets = set()
        self.escalated = set()
        self.grants = {}
        self.by_notice = {}
        self.approvals = {}
        self.issued = set()
        self.settlements = {}
        self.captures = {}

    def status(self, i):
        if i in self.dismissed:
            return "dismissed"
        if i in self.closed:
            return "closed"
        return "active" if i in self.mandates else "investigating"

    def active(self, i):
        incident = existing(self.incidents, i)
        require(self.status(i) == "active", "conflict")
        return incident

    def authority(self, i):
        return self.mandates.get(i, ("-", 0, 0))

    def custody(self, i):
        if i in self.disposed:
            return "resolved"
        if i in self.grades:
            return "graded"
        return "held" if i in self.isolated else "requested"

    def stage(self, i):
        if i in self.repairs:
            return "remedied"
        if i in self.acknowledged:
            return "acknowledged"
        if i in self.notified:
            return "notified"
        if i in self.excluded:
            return "excluded"
        return "screening" if i in self.offers else "proposed"

    def progress(self, i):
        if i in self.settlements:
            return "paid"
        if i in self.issued:
            return "issued"
        return "approved" if i in self.approvals else "proposed"

    def population(self, i):
        return (
            k
            for k, n in self.notices.items()
            if self.alerts[n.alert].incident == i and k not in self.excluded
        )

    def compliance(self, i):
        """A release still consumes the original candidate allocation.

        >>> from .audit import Command
        >>> a = Assurance()
        >>> def run(op, id, **kw):
        ...     def peer(c, service, operation, **terms):
        ...         if operation == "trace":
        ...             return {"j": "X:4:stocked:3:2", "k": "Y:3:stocked:1:1"}
        ...     return a.run(Command(op=op, id=id, **kw), peer)
        >>> run("incident", "I", ref="L", actor="R", sku="X", kind="major")
        >>> run("authorize", "I", actor="C", day=4, amount=100)
        >>> run("hold", "H", ref="I", units=2, site="S")
        >>> run("audit", "A", ref="I")
        >>> run("isolate", "H")
        >>> run("grade", "H", actor="P", kind="release")
        >>> run("dispose", "H")
        >>> run("close", "I", actor="V")
        >>> run("compliance", "I")
        {'I': '2:0:0:0:2:0:0:0:0'}
        >>> run("evidence", "A", version=1)
        {'A': 'I:1:active:2:0:2:0:0:0:0:0:0'}
        """
        scope = existing(self.incidents, i).scope
        deadline = self.authority(i)[1]
        stock = Counter()
        for k, hold in self.holds.items():
            if hold.ref == i:
                action = self.grades[k][0] if k in self.disposed else "held"
                stock[action] += hold.units

        candidates = set(self.population(i))
        resolved = candidates.intersection(self.repairs)
        risk = len(candidates - resolved)
        late = sum(self.repairs[k][1] > deadline for k in resolved)
        if self.today > deadline:
            late += risk
        free = scope - sum(stock.values()) - len(candidates)
        return (
            scope,
            free,
            stock["held"],
            stock["destroy"],
            stock["release"],
            risk,
            len(resolved),
            late,
            len(candidates & self.escalated),
        )

    def cost(self, i):
        case = existing(self.incidents, i)
        cap = self.authority(i)[2] if case.severity != "advisory" else 0
        totals = Counter()
        for k in self.population(i):
            if k in self.by_notice:
                grant = self.by_notice[k]
                totals[self.progress(grant)] += self.grants[grant].amount
            elif k in self.repairs:
                totals["unprovided"] += cap
        return tuple(
            totals[s] for s in ("proposed", "approved", "issued", "paid", "unprovided")
        )

    def run(self, c, contact):
        op, i, ref = c.op, c.id, c.ref

        def read(service, operation, key):
            data = contact(c, service, operation, id=key, version=2)
            return data[key].split(":")

        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "incident":
            fresh(self.incidents, i)
            require(c.kind in {"advisory", "major", "critical"})
            fresh(self.pairs, (ref, c.sku))
            trace = contact(c, "plant", "trace", id=ref, version=2)
            jobs = {}
            for job, result in trace.items():
                sku, details = result.split(":", 1)
                if sku == c.sku:
                    jobs[job] = details
            scope = sum(int(v.rsplit(":", 1)[1]) for v in jobs.values())
            require(scope, "unexposed")
            self.incidents[i] = Incident(
                ref, c.sku, c.kind, c.actor, self.today, jobs, scope
            )
            self.pairs.add((ref, c.sku))
        elif op in ("scope", "case", "authorize", "dismiss"):
            case = existing(self.incidents, i)
            state = self.status(i)
            if op == "scope":
                return case.jobs.copy()
            if op == "case":
                core = (*case[:4], state, case.opened)
                if c.version == 1:
                    return row(i, *core)
                return row(i, *core, *self.authority(i), case.scope)
            require(state == "investigating", "conflict")
            require(c.actor != case.reporter, "forbidden")
            if op == "dismiss":
                self.dismissed[i] = c.actor
            else:
                require(1 <= c.amount <= 100000 and self.today <= c.day <= 365000)
                self.mandates[i] = c.actor, c.day, c.amount
        elif op == "alert":
            fresh(self.alerts, i)
            case = self.active(ref)
            sku, site, end, status, _ = read("service", "bulletin", c.key)
            require(sku == case.sku, "mismatch")
            require(
                status == "active" and int(end) >= self.authority(ref)[1], "expired"
            )
            fresh(self.sites, (ref, site))
            self.alerts[i] = Alert(ref, c.key, site)
            self.sites.add((ref, site))
        elif op == "hold":
            fresh(self.holds, i)
            case = self.active(ref)
            require(case.severity != "advisory", "excluded")
            require(1 <= c.units <= 10000)
            require(c.units <= self.compliance(ref)[1], "excess")
            self.holds[i] = c
        elif op in ("isolate", "grade", "dispose", "custody"):
            return self.stock(c, contact)
        elif op == "notice":
            fresh(self.notices, i)
            incident = existing(self.alerts, ref).incident
            self.active(incident)
            fresh(self.devices, (incident, c.key))
            require(self.compliance(incident)[1] > 0, "excess")
            device = read("service", "device", c.key)
            require(device[5] == "active" and device[0].startswith("S~"), "excluded")
            self.notices[i] = Candidate(
                ref, c.key, device[2], device[0][2:], self.today
            )
            self.devices.add((incident, c.key))
        elif op in (
            "screen",
            "identify",
            "acknowledge",
            "verify",
            "noticeview",
            "escalate",
        ):
            return self.outreach(c, read)
        elif op == "relief":
            fresh(self.grants, i)
            notice = existing(self.notices, ref)
            require(ref in self.repairs, "conflict")
            incident = self.alerts[notice.alert].incident
            case = self.active(incident)
            require(case.severity != "advisory", "excluded")
            fresh(self.by_notice, ref)
            coordinator, _, cap = self.authority(incident)
            require(c.actor == coordinator, "forbidden")
            require(1 <= c.amount <= cap)
            self.grants[i] = c
            self.by_notice[ref] = i
        elif op in ("approve", "issue", "settle", "grant"):
            return self.relief(c, contact, read)
        elif op == "cost":
            return row(i, *self.cost(i))
        elif op == "compliance":
            return row(i, *self.compliance(i))
        elif op == "audit":
            fresh(self.captures, i)
            existing(self.incidents, ref)
            self.captures[i] = (
                ref,
                self.today,
                self.status(ref),
                *self.compliance(ref),
                *self.cost(ref),
            )
        elif op == "evidence":
            data = existing(self.captures, i)
            return row(i, *(data[:-5] if c.version == 1 else data))
        elif op == "close":
            case = self.active(i)
            require(c.actor not in (case.reporter, self.authority(i)[0]), "forbidden")
            view, cost = self.compliance(i), self.cost(i)
            require(not (view[2] or view[5] or any(cost[:3])), "pending")
            if case.severity == "critical":
                require(view[1] == cost[-1] == 0, "incomplete")
            self.closed[i] = c.actor
        else:
            raise Rejected("unknown")

    def stock(self, c, contact):
        i = c.id
        hold = existing(self.holds, i)
        case = self.incidents[hold.ref]
        state = self.custody(i)
        if c.op == "custody":
            return row(
                i,
                hold.ref,
                hold.site,
                hold.units,
                state,
                *self.grades.get(i, ("-", "-")),
            )
        if c.op == "isolate":
            if state == "held":
                return
            require(state == "requested", "conflict")
            contact(
                c,
                "warehouse",
                "reserve",
                id="Q~" + i,
                site=hold.site,
                sku=case.sku,
                units=hold.units,
                recovery="duplicate",
            )
            self.isolated.add(i)
        elif c.op == "grade":
            require(state == "held", "conflict")
            coordinator = self.authority(hold.ref)[0]
            require(c.actor not in (case.reporter, coordinator), "forbidden")
            require(c.kind in ("destroy", "release"))
            require(case.severity != "critical" or c.kind == "destroy")
            self.grades[i] = c.kind, c.actor
        elif state != "resolved":
            require(state == "graded", "conflict")
            action = "cancel" if self.grades[i][0] == "release" else "dispatch"
            contact(c, "warehouse", action, id="Q~" + i, recovery="conflict")
            self.disposed.add(i)

    def outreach(self, c, read):
        op, i = c.op, c.id
        notice = existing(self.notices, i)
        alert = self.alerts[notice.alert]
        state = self.stage(i)
        if op == "noticeview":
            return row(
                i,
                *notice[:4],
                self.offers.get(i, "-"),
                state,
                self.notified.get(i, 0),
                *self.repairs.get(i, ("-", 0)),
            )
        if op == "screen":
            require(state == "proposed", "conflict")
            sale = read("sales", "progress", notice.sale)
            require(sale[2] == "exported", "waiting")
            self.offers[i] = sale[0]
        elif op == "identify":
            require(state == "screening", "conflict")
            offer = read("sales", "offer", self.offers[i])
            if offer[1] == self.incidents[alert.incident].sku:
                self.notified[i] = self.today
            else:
                self.excluded.add(i)
        elif op == "acknowledge":
            require(state == "notified", "conflict")
            require(c.actor == notice.owner, "forbidden")
            self.acknowledged.add(i)
        elif op == "verify":
            require(state == "acknowledged", "conflict")
            fresh(self.tickets, (alert.incident, c.ref))
            repair = read("service", "case", c.ref)
            require(
                (repair[0], repair[1], repair[4], repair[2])
                == (notice.device, notice.owner, alert.bulletin, alert.site),
                "mismatch",
            )
            require(repair[6] == "closed", "waiting")
            self.repairs[i] = c.ref, int(repair[9])
            self.tickets.add((alert.incident, c.ref))
        else:
            require(state in ("notified", "acknowledged"), "conflict")
            coordinator, deadline, _ = self.authority(alert.incident)
            require(c.actor == coordinator, "forbidden")
            require(self.today > deadline, "early")
            fresh(self.escalated, i)
            self.escalated.add(i)

    def relief(self, c, contact, read):
        i = c.id
        grant = existing(self.grants, i)
        state = self.progress(i)
        if c.op == "grant":
            return row(
                i,
                grant.ref,
                grant.amount,
                state,
                self.approvals.get(i, "-"),
                self.settlements.get(i, 0),
            )
        if c.op == "approve":
            require(state == "proposed", "conflict")
            notice = self.notices[grant.ref]
            incident = self.alerts[notice.alert].incident
            reporter = self.incidents[incident].reporter
            coordinator = self.authority(incident)[0]
            require(c.actor not in (reporter, coordinator, notice.owner), "forbidden")
            self.approvals[i] = c.actor
        elif c.op == "issue":
            if state in ("issued", "paid"):
                return
            require(state == "approved", "conflict")
            contact(
                c,
                "merchant",
                "payout",
                id="Q~" + i,
                amount=grant.amount,
                actor=self.approvals[i],
                recovery="duplicate",
            )
            self.issued.add(i)
        elif state != "paid":
            require(state == "issued", "conflict")
            payment = read("merchant", "payment", "Q~" + i)
            require(payment[4] == "settled", "waiting")
            require(
                (payment[0], int(payment[2]), payment[5])
                == ("payout", grant.amount, self.approvals[i]),
                "disputed",
            )
            self.settlements[i] = int(payment[7])
