"""Independent freight audit. Reconstruct custody, driver schedules, dock
use and exposure from bookings, observations and confirmations.
"""

from collections import Counter, defaultdict
from heapq import heappop, heappush
from typing import NamedTuple

from .audit import Rejected, existing, fresh, require, row


def peak(departures):
    """Each departure contributes to seven possible window end dates.

    >>> peak([(8, 150), (1, 200), (5, 110)])
    310
    >>> peak([(7, 150), (1, 200), (5, 110)])
    460
    """
    changes = Counter()
    for day, km in departures:
        changes[day] += km
        changes[day + 7] -= km
    highest = running = 0
    for day in sorted(changes):
        running += changes[day]
        highest = max(highest, running)
    return highest


def weight(cargo):
    return cargo.units * cargo.amount


class Discharge(NamedTuple):
    site: str
    day: int
    checker: str
    damaged: int
    quarantine: bool


class Fleet:
    def __init__(self):
        self.today = 1
        self.terminals = {}
        self.lanes = {}
        self.blocked = set()
        self.trucks = {}
        self.grounded = set()
        self.drivers = {}
        self.runs = {}
        self.withdrawn = set()
        self.departures = {}
        self.arrivals = {}
        self.readings = {}
        self.cargo = {}
        self.manifests = {}
        self.cancelled = set()
        self.committed = set()
        self.reserved = set()
        self.loaded = set()
        self.discharge = {}
        self.tests = {}
        self.stocked = set()
        self.charges = {}
        self.claims = {}
        self.filings = {}
        self.settled = {}
        self.statements = {}

    def run(self, c, contact):
        op, i, ref = c.op, c.id, c.ref
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op in ("terminal", "vehicle"):
            index = self.terminals if op == "terminal" else self.trucks
            fresh(index, i)
            require(c.kind in ("dry", "cold") and 1 <= c.units <= 10**6)
            if op == "vehicle":
                require(1 <= c.amount <= 10**6)
            index[i] = c
        elif op == "lane":
            fresh(self.lanes, i)
            existing(self.terminals, c.site)
            existing(self.terminals, ref)
            require(
                c.site != ref
                and 1 <= c.day <= 60
                and 1 <= c.amount <= 10**6
                and 1 <= c.tax <= 10000
            )
            self.lanes[i] = c
        elif op in ("embargo", "reopen", "ground", "restore"):
            if op in ("embargo", "reopen"):
                existing(self.lanes, i)
                disabled = self.blocked
            else:
                existing(self.trucks, i)
                disabled = self.grounded
            require((i in disabled) == (op in ("reopen", "restore")), "conflict")
            disabled.symmetric_difference_update({i})
        elif op == "path":
            return self.path(c)
        elif op == "license":
            fresh(self.drivers, i)
            require(
                c.kind in ("local", "long")
                and self.today <= c.day <= 365000
                and 1 <= c.units <= 10**6
            )
            self.drivers[i] = c
        elif op == "run":
            self.plan(c)
        elif op == "schedule":
            driver = existing(self.drivers, i)
            slots = [
                t
                for t in self.runs.values()
                if t.actor == i and t.id not in self.withdrawn
            ]
            maximum = peak((t.day, self.lanes[t.ref].tax) for t in slots)
            future = (
                t.day
                for t in slots
                if t.day >= self.today and t.id not in self.departures
            )
            return row(
                i,
                driver.kind,
                driver.day,
                driver.units,
                maximum,
                min(future, default=0),
            )
        elif op == "freight":
            self.book(c)
        elif op == "handling":
            terminal = existing(self.terminals, i)
            require(1 <= c.day <= 365000)
            used = self.handled(i, c.day)
            return row(i, terminal.units, used, terminal.units - used)
        elif op == "reading":
            fresh(self.readings, i)
            self.trip(ref, "moving")
            require(
                self.departures[ref] <= c.day <= self.today and -500 <= c.amount <= 800
            )
            self.readings[i] = c
        elif op in ("withdraw", "depart", "arrive", "trip", "climate", "finish"):
            return self.journey(c)
        elif op in (
            "cancel",
            "commit",
            "reserve",
            "load",
            "unload",
            "test",
            "receive",
            "cargo",
        ):
            return self.custody(c, contact)
        elif op in ("cost", "claim", "settle", "economics", "seal", "statement"):
            return self.insurance(c)
        else:
            raise Rejected("unknown")

    def path(self, c):
        existing(self.terminals, c.site)
        existing(self.terminals, c.ref)
        require(c.site != c.ref and c.kind in ("dry", "cold"))
        allowed = {
            s
            for s, depot in self.terminals.items()
            if c.kind == "dry" or depot.kind == "cold"
        }
        inbound = defaultdict(list)
        for lane in self.lanes.values():
            if (
                lane.id not in self.blocked
                and lane.site in allowed
                and lane.ref in allowed
            ):
                inbound[lane.ref].append(lane)
        # Search backwards. Transit days are strictly positive, so each optimal
        # suffix is known before its predecessor. Only the first lane can
        # break ties between two distinct outgoing choices at one terminal.
        queue = [(0, 0, "", c.ref)]
        best = {}
        while queue:
            days, toll, first, site = heappop(queue)
            if site in best:
                continue
            best[site] = days, toll, first
            if site == c.site:
                break
            for lane in inbound[site]:
                heappush(
                    queue, (days + lane.day, toll + lane.amount, lane.id, lane.site)
                )
        require(c.site in best, "unreachable")
        route = []
        site = c.site
        distance = 0
        while site != c.ref:
            lane = self.lanes[best[site][2]]
            route.append(lane.id)
            distance += lane.tax
            site = lane.ref
        return row(c.site, *best[c.site][:2], distance, ",".join(route))

    def due(self, trip):
        return trip.day + self.lanes[trip.ref].day

    def plan(self, c):
        fresh(self.runs, c.id)
        lane = existing(self.lanes, c.ref)
        require(c.ref not in self.blocked, "blocked")
        existing(self.trucks, c.key)
        require(c.key not in self.grounded, "grounded")
        driver = existing(self.drivers, c.actor)
        require(c.day >= self.today, "late")
        end = self.due(c)
        require(end <= 365000)
        require(
            driver.day >= end and (driver.kind == "long" or lane.tax <= 300), "license"
        )
        distances = [(c.day, lane.tax)]
        for t in self.runs.values():
            if t.id in self.withdrawn:
                continue
            if t.actor == c.actor or t.key == c.key:
                require(t.day > end or self.due(t) < c.day, "busy")
            if t.actor == c.actor:
                distances.append((t.day, self.lanes[t.ref].tax))
        require(peak(distances) <= driver.units, "hours")
        self.runs[c.id] = c
        self.manifests[c.id] = []

    def status(self, i):
        if i in self.withdrawn:
            return "cancelled"
        if i in self.charges:
            return "complete"
        if i in self.arrivals:
            return "arrived"
        return "moving" if i in self.departures else "planned"

    def trip(self, i, expected):
        trip = existing(self.runs, i)
        require(self.status(i) == expected, "conflict")
        return trip

    def manifest(self, i):
        return [self.cargo[k] for k in self.manifests[i] if k not in self.cancelled]

    def book(self, c):
        fresh(self.cargo, c.id)
        trip = self.trip(c.ref, "planned")
        lane = self.lanes[trip.ref]
        truck = self.trucks[trip.key]
        dest = self.terminals[lane.ref]
        require(c.kind in ("dry", "cold"))
        if c.kind == "cold":
            require(
                truck.kind == dest.kind == self.terminals[lane.site].kind == "cold",
                "temperature",
            )
        require(
            1 <= c.units <= 10000
            and 1 <= c.amount <= 1000
            and 1 <= c.tax <= 100000
            and self.due(trip) <= c.day <= 365000
        )
        total = weight(c) + sum(map(weight, self.manifest(c.ref)))
        require(c.units <= dest.units and total <= truck.units, "capacity")
        self.cargo[c.id] = c
        self.manifests[c.ref].append(c.id)

    def climate(self, trip):
        samples = [s for s in self.readings.values() if s.ref == trip]
        values = [s.amount for s in samples]
        excursions = sum(v < 20 or v > 80 for v in values)
        return (
            len(samples),
            len({s.day for s in samples}),
            excursions,
            min(values, default=0),
            max(values, default=0),
        )

    def journey(self, c):
        i = c.id
        t = existing(self.runs, i)
        if c.op == "climate":
            return row(i, *self.climate(i))
        lane = self.lanes[t.ref]
        loads = self.manifest(i)
        total = sum(map(weight, loads))
        if c.op == "trip":
            main = t.ref, t.key, t.actor, t.day, self.due(t), self.status(i)
            if c.version == 1:
                return row(i, *main)
            return row(
                i,
                *main,
                total,
                self.departures.get(i, 0),
                *self.arrivals.get(i, (0, "-")),
            )
        if c.op == "withdraw":
            self.trip(i, "planned")
            require(not loads, "busy")
            self.withdrawn.add(i)
        elif c.op == "depart":
            self.trip(i, "planned")
            require(t.actor == c.actor, "forbidden")
            require(self.today >= t.day, "early")
            require(t.ref not in self.blocked, "blocked")
            require(t.key not in self.grounded, "grounded")
            for k in self.departures.keys() - self.arrivals.keys():
                other = self.runs[k]
                require(other.key != t.key and other.actor != t.actor, "busy")
            require(loads, "empty")
            require(all(x.id in self.loaded for x in loads), "waiting")
            self.departures[i] = self.today
        elif c.op == "arrive":
            self.trip(i, "moving")
            require(t.actor != c.actor, "forbidden")
            elapsed = self.today - self.departures[i]
            require(elapsed >= lane.day, "early")
            if any(x.kind == "cold" for x in loads):
                require(self.climate(i)[1] == elapsed + 1, "gap")
            self.arrivals[i] = self.today, c.actor
        elif c.op == "finish":
            self.trip(i, "arrived")
            require(all(self.stage(x) in ("lost", "stocked") for x in loads), "waiting")
            freight = lane.amount + lane.tax * self.trucks[t.key].amount
            allocations = {}
            cumulative = paid = 0
            for item in sorted(loads, key=lambda x: x.id):
                cumulative += weight(item)
                subtotal = freight * cumulative // total
                allocations[item.id] = subtotal - paid
                paid = subtotal
            self.charges[i] = allocations

    def handled(self, site, day):
        return sum(
            self.cargo[i].units
            for i, event in self.discharge.items()
            if event.day == day and event.site == site
        )

    def accepted(self, x):
        event = self.discharge.get(x.id)
        if event is None:
            return 0
        if event.quarantine and (
            x.id not in self.tests or self.tests[x.id].kind == "destroy"
        ):
            return 0
        return x.units - event.damaged

    def stage(self, x):
        i = x.id
        if i in self.cancelled:
            return "cancelled"
        if i in self.stocked:
            return "stocked"
        if i in self.discharge:
            if i not in self.tests and self.discharge[i].quarantine:
                return "quarantined"
            return "inspected" if self.accepted(x) else "lost"
        if x.ref in self.arrivals:
            return "awaiting"
        if i in self.loaded:
            return "loaded"
        if i in self.reserved:
            return "held"
        return "committed" if i in self.committed else "booked"

    def custody(self, c, contact):
        op, i = c.op, c.id
        x = existing(self.cargo, i)
        t = self.runs[x.ref]
        lane = self.lanes[t.ref]
        state = self.stage(x)
        event = self.discharge.get(i, Discharge("-", 0, "-", 0, False))
        if op == "cargo":
            decision = self.tests[i].kind if i in self.tests else "-"
            return row(
                i,
                x.ref,
                x.sku,
                x.units,
                weight(x),
                state,
                event.damaged,
                self.accepted(x),
                event.day,
                event.checker,
                decision,
            )
        if op == "cancel":
            require(state == "booked", "conflict")
            self.cancelled.add(i)
        elif op == "commit":
            require(state in ("booked", "committed"), "conflict")
            self.committed.add(i)
        elif op == "reserve":
            if state == "held":
                return
            require(state == "committed", "conflict")
            contact(
                c,
                "warehouse",
                "reserve",
                id="W~" + i,
                site=lane.site,
                sku=x.sku,
                units=x.units,
                recovery="duplicate",
            )
            self.reserved.add(i)
        elif op == "load":
            if state == "loaded":
                return
            require(state == "held", "conflict")
            contact(c, "warehouse", "dispatch", id="W~" + i, recovery="conflict")
            self.loaded.add(i)
        elif op in ("unload", "test"):
            require(
                state == ("awaiting" if op == "unload" else "quarantined"), "conflict"
            )
            receiver = self.arrivals[t.id][1]
            require(c.actor not in (receiver, t.actor, event.checker), "forbidden")
            if op == "unload":
                require(0 <= c.units <= x.units)
                require(
                    self.handled(lane.ref, self.today) + x.units
                    <= self.terminals[lane.ref].units,
                    "capacity",
                )
                quarantine = x.kind == "cold" and self.climate(x.ref)[2] > 0
                self.discharge[i] = Discharge(
                    lane.ref, self.today, c.actor, c.units, quarantine
                )
            else:
                require(c.kind in ("salvage", "destroy"))
                self.tests[i] = c
        elif op == "receive":
            if state == "stocked":
                return
            require(state == "inspected", "conflict")
            contact(
                c,
                "warehouse",
                "receive",
                id="W~" + i,
                site=lane.ref,
                sku=x.sku,
                units=self.accepted(x),
                recovery="duplicate",
            )
            self.stocked.add(i)

    def cost(self, i):
        x = existing(self.cargo, i)
        require(i not in self.cancelled and x.ref in self.charges, "conflict")
        accepted = self.accepted(x)
        lost = (x.units - accepted) * x.tax
        late = max(0, self.discharge[i].day - x.day)
        penalty = accepted * x.tax * min(20, late) // 100
        return self.charges[x.ref][i], lost, late, penalty, lost + penalty

    def economics(self, i):
        self.trip(i, "complete")
        charges = self.charges[i]
        freight = sum(charges.values())
        exposure = sum(self.cost(k)[-1] for k in charges)
        claims = [self.filings[k] for k in charges if k in self.filings]
        filed = sum(self.claims[k][1] for k in claims)
        recovered = sum(self.settled[k].amount for k in claims if k in self.settled)
        return freight, exposure, filed, recovered, freight + exposure - recovered

    def insurance(self, c):
        op, i, ref = c.op, c.id, c.ref
        if op == "cost":
            return row(i, *self.cost(i))
        if op == "claim":
            fresh(self.claims, i)
            exposure = self.cost(ref)[-1]
            fresh(self.filings, ref)
            t = self.runs[self.cargo[ref].ref]
            require(c.actor not in (t.actor, self.arrivals[t.id][1]), "forbidden")
            require(0 <= c.amount <= 10**6)
            require(exposure > c.amount, "excluded")
            require(self.today <= self.discharge[ref].day + 30, "late")
            self.claims[i] = c, exposure - c.amount
            self.filings[ref] = i
        elif op == "settle":
            claim, size = existing(self.claims, i)
            require(i not in self.settled, "conflict")
            require(c.actor != claim.actor, "forbidden")
            require(0 <= c.amount <= size)
            self.settled[i] = c
        elif op == "economics":
            return row(i, *self.economics(i))
        elif op == "seal":
            fresh(self.statements, i)
            existing(self.terminals, ref)
            reports = [
                self.economics(k)
                for k in self.charges
                if self.lanes[self.runs[k].ref].ref == ref
            ]
            totals = tuple(sum(report[n] for report in reports) for n in range(5))
            self.statements[i] = ref, self.today, len(reports), *totals
        elif op == "statement":
            report = existing(self.statements, i)
            return row(i, *(report[:5] if c.version == 1 else report))
