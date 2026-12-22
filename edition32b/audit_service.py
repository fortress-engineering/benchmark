"""Repair audit. Freeze intake decisions and consent. Reconstruct device
history, receivables and recoveries from the individual transactions.
"""

from .audit import Rejected, existing, fresh, require, row


def quote(total, recall, covered, deductible, remaining):
    """Recall work is outside the regular cap.

    >>> quote(240, False, True, 30, 180)
    (240, 180, 60)
    >>> quote(20, False, True, 30, 180)
    (20, 0, 20)
    >>> quote(240, True, True, 30, 0)
    (240, 240, 0)
    """
    benefit = 0
    if recall:
        benefit = total
    elif covered:
        benefit = min(remaining, max(0, total - deductible))
    return total, benefit, total - benefit


class Service:
    def __init__(self):
        self.today = 1
        self.policies = {}
        self.retired = set()
        self.devices = {}
        self.owners = {}
        self.inactive = set()
        self.recalls = {}
        self.lifted = set()
        self.tickets = {}
        self.eligible = set()
        self.diagnoses = {}
        self.cancelled = set()
        self.lines = {}
        self.parts = {}
        self.withdrawn = set()
        self.signed = {}
        self.benches = {}
        self.visits = {}
        self.held = set()
        self.installed = set()
        self.repaired = set()
        self.outbound = set()
        self.closed = {}
        self.receipts = {}
        self.payments = {}
        self.filings = {}
        self.by_ticket = {}
        self.assessments = {}
        self.appealed = set()
        self.settled = {}
        self.reports = {}

    def open_ticket(self, serial):
        return next(
            (
                i
                for i, t in self.tickets.items()
                if t.ref == serial and i not in self.cancelled and i not in self.closed
            ),
            "-",
        )

    def usage(self, serial):
        policy = self.policies[self.devices[serial].key]
        regular = [
            i
            for i in self.repaired
            if self.tickets[i].ref == serial and not self.tickets[i].key
        ]
        return len(regular), policy.amount - sum(self.signed[i][1] for i in regular)

    def entitlement(self, c, contact, order):
        record = contact(c, "merchant", "entitlement", id=order)[order].split(":")
        enrolled = sum(d.ref == order for d in self.devices.values())
        return record[0], int(record[2]) - enrolled

    def status(self, i):
        for events, state in (
            (self.closed, "closed"),
            (self.outbound, "outbound"),
            (self.repaired, "repaired"),
            (self.visits, "scheduled"),
            (self.signed, "accepted"),
            (self.cancelled, "cancelled"),
            (self.diagnoses, "estimated"),
        ):
            if i in events:
                return state
        return "open"

    def covered(self, ticket):
        if ticket.key:
            return True
        diagnosis = self.diagnoses.get(ticket.id)
        return ticket.id in self.eligible and (
            diagnosis is None or diagnosis.kind != "damage"
        )

    def component(self, i):
        if i in self.withdrawn:
            return "withdrawn"
        if i in self.installed:
            return "installed"
        return "held" if i in self.held else "quoted"

    def estimate(self, ticket):
        i = ticket.id
        if i in self.signed:
            return self.signed[i]
        policy = self.policies[self.devices[ticket.ref].key]
        labor = self.diagnoses[i].amount
        materials = sum(
            p.amount * p.units for p in self.lines[i] if p.id not in self.withdrawn
        )
        return quote(
            labor + materials,
            ticket.key,
            self.covered(ticket),
            policy.tax,
            self.usage(ticket.ref)[1],
        )

    def invoice(self, i):
        total, benefit, due = self.signed[i]
        paid = sum(self.payments[i])
        claim = self.by_ticket.get(i)
        approved = self.settled.get(claim, 0)
        loss = benefit - approved if claim in self.settled else 0
        return total, benefit, paid, due - paid, approved, loss

    def run(self, c, contact):
        op, i, actor = c.op, c.id, c.actor
        if op == "advance":
            require(self.today < c.day, "stale")
            require(c.day <= 365000)
            self.today = c.day
        elif op == "policy":
            fresh(self.policies, i)
            require(
                0 <= c.tax < c.amount <= 10**6
                and 1 <= c.units <= 10**6
                and 1 <= c.day <= 3650
            )
            self.policies[i] = c
        elif op == "retire":
            existing(self.policies, i)
            require(i not in self.retired, "conflict")
            self.retired.add(i)
        elif op == "enroll":
            fresh(self.devices, i)
            policy = existing(self.policies, c.key)
            require(c.key not in self.retired, "conflict")
            sku, free = self.entitlement(c, contact, c.ref)
            require(policy.sku == sku, "mismatch")
            require(free > 0, "shortage")
            self.devices[i] = c._replace(day=self.today)
            self.owners[i] = actor
        elif op in ("device", "transfer", "retiredevice"):
            device = existing(self.devices, i)
            owner = self.owners[i]
            if op == "device":
                expiry = device.day + self.policies[device.key].day
                state = "retired" if i in self.inactive else "active"
                return row(
                    i,
                    device.ref,
                    device.key,
                    owner,
                    device.day,
                    expiry,
                    state,
                    *self.usage(i),
                    self.open_ticket(i),
                )
            require(i not in self.inactive, "conflict")
            require(owner == actor, "forbidden")
            if op == "transfer":
                require(c.ref != actor)
            require(self.open_ticket(i) == "-", "busy")
            if op == "transfer":
                self.owners[i] = c.ref
            else:
                self.inactive.add(i)
        elif op == "recall":
            fresh(self.recalls, i)
            require(self.today <= c.day <= 365000)
            self.recalls[i] = c
        elif op in ("lift", "bulletin"):
            bulletin = existing(self.recalls, i)
            if op == "bulletin":
                count = sum(self.tickets[t].key == i for t in self.repaired)
                return row(
                    i,
                    bulletin.sku,
                    bulletin.site,
                    bulletin.day,
                    "lifted" if i in self.lifted else "active",
                    count,
                )
            require(i not in self.lifted, "conflict")
            self.lifted.add(i)
        elif op == "ticket":
            self.intake(c, contact)
        elif op in ("part", "remove", "component", "reserve", "install"):
            return self.material(c, contact)
        elif op == "bench":
            fresh(self.benches, i)
            require(self.today <= c.day <= 365000 and 1 <= c.units <= 10**6)
            require(
                all((b.actor, b.day) != (actor, c.day) for b in self.benches.values()),
                "duplicate",
            )
            self.benches[i] = c
        elif op == "capacity":
            bench = existing(self.benches, i)
            return row(
                i,
                bench.site,
                bench.day,
                bench.actor,
                bench.units,
                self.available(bench),
            )
        elif op in (
            "case",
            "diagnose",
            "estimate",
            "cancel",
            "consent",
            "schedule",
            "reschedule",
            "complete",
            "release",
            "close",
            "invoice",
        ):
            return self.repair(c, contact)
        elif op == "payment":
            fresh(self.receipts, i)
            ticket = existing(self.tickets, c.ref)
            require(self.status(c.ref) == "repaired", "conflict")
            require(actor not in (ticket.actor, self.visits[c.ref].actor), "forbidden")
            require(0 < c.amount <= min(3 * 10**10, self.invoice(c.ref)[3]))
            self.receipts[i] = c
            self.payments[c.ref].append(c.amount)
        elif op in ("file", "assess", "appeal", "decide", "accept", "claim"):
            return self.recourse(c)
        elif op == "snapshot":
            fresh(self.reports, i)
            invoices = [
                self.invoice(t) for t in self.signed if self.tickets[t].site == c.site
            ]
            totals = [sum(inv[k] for inv in invoices) for k in range(6)]
            unsettled = totals[1] - totals[4] - totals[5]
            self.reports[i] = (
                self.today,
                len(invoices),
                *totals[:4],
                unsettled,
                *totals[4:],
            )
        elif op == "report":
            report = existing(self.reports, i)
            return row(i, *(report[:6] if c.version == 1 else report))
        else:
            raise Rejected("unknown")

    def intake(self, c, contact):
        fresh(self.tickets, c.id)
        device = existing(self.devices, c.ref)
        require(c.ref not in self.inactive, "conflict")
        require(self.owners[c.ref] == c.actor, "forbidden")
        require(self.open_ticket(c.ref) == "-", "busy")
        policy = self.policies[device.key]
        if c.key:
            bulletin = existing(self.recalls, c.key)
            require(c.key not in self.lifted and self.today <= bulletin.day, "expired")
            require((bulletin.sku, bulletin.site) == (policy.sku, c.site), "mismatch")
            require(
                all(
                    (self.tickets[t].ref, self.tickets[t].key) != (c.ref, c.key)
                    for t in self.repaired
                ),
                "duplicate",
            )
        _, free = self.entitlement(c, contact, device.ref)
        require(free >= 0, "review")
        if (
            self.today <= device.day + policy.day
            and self.usage(c.ref)[0] < policy.units
        ):
            self.eligible.add(c.id)
        self.tickets[c.id] = c._replace(day=self.today)
        self.lines[c.id] = []
        self.payments[c.id] = []

    def material(self, c, contact):
        op, i = c.op, c.id
        if op == "part":
            fresh(self.parts, i)
            existing(self.tickets, c.ref)
            require(self.status(c.ref) == "estimated", "conflict")
            require(1 <= c.units <= 10000 and 1 <= c.amount <= 100000)
            require(len(self.lines[c.ref]) < 20, "limit")
            self.parts[i] = c
            self.lines[c.ref].append(c)
            return
        part = existing(self.parts, i)
        state = self.component(i)
        if op == "component":
            return row(i, part.ref, part.sku, part.units, part.amount, state)
        if op == "remove":
            require(
                state == "quoted" and self.status(part.ref) == "estimated", "conflict"
            )
            self.withdrawn.add(i)
        elif op == "reserve":
            if state == "held":
                return
            require(
                state == "quoted" and self.status(part.ref) == "scheduled", "conflict"
            )
            contact(
                c,
                "warehouse",
                "reserve",
                id="R~" + i,
                sku=part.sku,
                site=self.tickets[part.ref].site,
                units=part.units,
                recovery="duplicate",
            )
            self.held.add(i)
        elif state != "installed":
            require(state == "held", "conflict")
            self.check_visit(part.ref, c.actor)
            contact(c, "warehouse", "dispatch", id="R~" + i, recovery="conflict")
            self.installed.add(i)

    def check_visit(self, i, actor):
        bench = self.visits[i]
        require(actor == bench.actor, "forbidden")
        require(self.today >= bench.day, "early")

    def available(self, bench):
        return bench.units - sum(b.id == bench.id for b in self.visits.values())

    def repair(self, c, contact):
        op, i = c.op, c.id
        ticket = existing(self.tickets, i)
        state = self.status(i)
        if op == "case":
            core = (
                ticket.ref,
                ticket.actor,
                ticket.site,
                ticket.day,
                ticket.key or "-",
                int(self.covered(ticket)),
                state,
            )
            if c.version == 1:
                return row(i, *core)
            tech = self.diagnoses[i].actor if i in self.diagnoses else "-"
            visit = self.visits[i].id if i in self.visits else "-"
            return row(i, *core, tech, visit, self.closed.get(i, 0))
        if op == "diagnose":
            require(state == "open", "conflict")
            require(c.actor != ticket.actor, "forbidden")
            require(c.kind in ("wear", "damage", "failure") and 1 <= c.amount <= 10**6)
            self.diagnoses[i] = c
        elif op == "estimate":
            require(state not in ("open", "cancelled"), "conflict")
            return row(i, *self.estimate(ticket))
        elif op == "cancel":
            require(state in ("open", "estimated"), "conflict")
            require(c.actor == ticket.actor, "forbidden")
            self.cancelled.add(i)
        elif op == "consent":
            require(state == "estimated", "conflict")
            require(c.actor == ticket.actor, "forbidden")
            quote_at_consent = self.estimate(ticket)
            require(c.amount == quote_at_consent[2], "mismatch")
            self.signed[i] = quote_at_consent
        elif op in ("schedule", "reschedule"):
            if op == "reschedule":
                require(
                    state == "scheduled"
                    and all(p.id not in self.held for p in self.lines[i]),
                    "conflict",
                )
                require(self.visits[i].id != c.ref)
            else:
                require(state == "accepted", "conflict")
            bench = existing(self.benches, c.ref)
            require(bench.site == ticket.site, "mismatch")
            require(bench.actor != ticket.actor, "forbidden")
            require(bench.day >= self.today, "late")
            require(self.available(bench) > 0, "capacity")
            self.visits[i] = bench
        elif op == "complete":
            require(state == "scheduled", "conflict")
            self.check_visit(i, c.actor)
            require(
                all(
                    p.id in self.withdrawn or p.id in self.installed
                    for p in self.lines[i]
                ),
                "parts",
            )
            self.repaired.add(i)
        elif op == "invoice":
            require(i in self.signed, "conflict")
            return row(i, *self.invoice(i))
        elif op == "release":
            if state in ("outbound", "closed"):
                return
            require(state == "repaired", "conflict")
            require(self.invoice(i)[3] == 0, "balance")
            contact(
                c,
                "carrier",
                "book",
                id="R~" + i,
                ref=ticket.ref,
                site=ticket.site,
                units=1,
            )
            self.outbound.add(i)
        elif op == "close" and state != "closed":
            require(state == "outbound", "conflict")
            contact(c, "carrier", "track", id="R~" + i)
            self.closed[i] = self.today

    def recourse(self, c):
        op, i = c.op, c.id
        if op == "file":
            fresh(self.filings, i)
            existing(self.tickets, c.ref)
            require(c.ref in self.closed, "conflict")
            require(self.signed[c.ref][1] > 0, "excluded")
            fresh(self.by_ticket, c.ref)
            require(self.today <= self.closed[c.ref] + 30, "late")
            require(
                c.actor not in (self.diagnoses[c.ref].actor, self.visits[c.ref].actor),
                "forbidden",
            )
            self.filings[i] = c
            self.by_ticket[c.ref] = i
            return
        filing = existing(self.filings, i)
        benefit = self.signed[filing.ref][1]
        status = "filed"
        if i in self.settled:
            status = "settled"
        elif i in self.appealed:
            status = "appealed"
        elif i in self.assessments:
            status = "challenged"
        initial, assessor = self.assessments.get(i, (0, "-"))
        if op == "claim":
            return row(
                i,
                filing.ref,
                benefit,
                self.settled.get(i, initial),
                status,
                filing.actor,
                assessor,
            )
        if op == "assess":
            require(status == "filed", "conflict")
            require(c.actor != filing.actor, "forbidden")
            require(0 <= c.amount <= benefit)
            self.assessments[i] = c.amount, c.actor
            if c.amount == benefit:
                self.settled[i] = benefit
        elif op == "decide":
            require(status == "appealed", "conflict")
            require(c.actor not in (filing.actor, assessor), "forbidden")
            require(initial <= c.amount <= benefit)
            self.settled[i] = c.amount
        else:
            require(status == "challenged", "conflict")
            require(c.actor == filing.actor, "forbidden")
            if op == "appeal":
                self.appealed.add(i)
            else:
                self.settled[i] = initial
