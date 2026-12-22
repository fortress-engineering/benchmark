"""Factory audit. Reconstruct production and costs from plans, material
issues, custody acknowledgements, test records and journal bookings.
"""

from collections import Counter

from .audit import Rejected, existing, fields, fresh, require, row


def quantity(line, output):
    """Round up once per production run, including shrinkage.

    >>> from .audit import Command
    >>> flour = Command(units=3, tax=500)
    >>> quantity(flour, 2), quantity(flour, 20), quantity(flour, 21)
    (7, 63, 67)
    """
    return -(-(line.units * output * (10000 + line.tax)) // 10000)


class Plant:
    def __init__(self):
        self.today = 1
        self.recipes = {}
        self.ingredients = {}
        self.formula = {}
        self.approvers = {}
        self.active = {}
        self.shifts = {}
        self.jobs = {}
        self.cancelled = set()
        self.slips = {}
        self.issues = {}
        self.held = set()
        self.consumed = set()
        self.stops = {}
        self.restarts = {}
        self.finished = {}
        self.samples = {}
        self.tests = {}
        self.signers = {}
        self.stocked = set()
        self.entries = {}
        self.booked = set()
        self.books = {}

    def revision(self, i):
        recipe = existing(self.recipes, i)
        if i not in self.approvers:
            return "draft"
        return "active" if self.active[recipe.sku] == i else "superseded"

    def minutes(self, job):
        return self.recipes[job.ref].units * job.units

    def available(self, shift):
        used = sum(
            self.minutes(j)
            for i, j in self.jobs.items()
            if j.key == shift.id and i not in self.cancelled
        )
        return shift.units - used

    def need(self, job):
        drawn, used = Counter(), Counter()
        for slip in self.issues[job.id]:
            drawn[slip.key] += slip.units
            if slip.id in self.consumed:
                used[slip.key] += slip.units
        return {
            key: (line.sku, quantity(line, job.units), drawn[key], used[key])
            for key, line in self.formula[job.ref].items()
        }

    def quality(self, i):
        tested = sum(s.units for s in self.tests[i])
        defects = sum(s.tax for s in self.tests[i])
        good = 0
        if i in self.signers and defects * 50 <= tested:
            good = self.finished[i].units - defects
        return (
            tested,
            defects,
            self.signers.get(i, "-"),
            good,
            good if i in self.stocked else 0,
        )

    def status(self, i):
        if i in self.stocked:
            return "stocked"
        if i in self.signers:
            return "released" if self.quality(i)[3] else "waste"
        if i in self.finished:
            return "testing" if self.finished[i].units else "waste"
        if i in self.stops:
            return (
                "stopped" if len(self.stops[i]) > len(self.restarts[i]) else "running"
            )
        return "cancelled" if i in self.cancelled else "planned"

    def actual(self, job):
        materials = sum(
            s.units * s.amount for s in self.issues[job.id] if s.id in self.consumed
        )
        labor = self.finished[job.id].amount * self.shifts[job.key].amount
        return materials, labor

    def variance(self, job):
        # Recipe lines and shifts are immutable once a job can reference them.
        standard = sum(
            quantity(line, job.units) * line.amount
            for line in self.formula[job.ref].values()
        )
        budget = self.minutes(job) * self.shifts[job.key].amount
        materials, labor = self.actual(job)
        cost = materials + labor
        good = self.quality(job.id)[3]
        unit, remainder = divmod(cost, good) if good else (0, 0)
        loss = cost if self.status(job.id) == "waste" else 0
        late = max(0, self.finished[job.id].day - job.day)
        return (
            standard + budget,
            materials - standard,
            labor - budget,
            cost,
            unit,
            remainder,
            loss,
            late,
        )

    def run(self, c, contact):
        op, i, ref, n = c.op, c.id, c.ref, c.units
        if op == "advance":
            require(self.today < c.day <= 365000, "stale")
            self.today = c.day
        elif op == "recipe":
            fresh(self.recipes, i)
            require(1 <= n <= 600)
            self.recipes[i] = c
            self.formula[i] = {}
        elif op == "ingredient":
            fresh(self.ingredients, i)
            require(self.revision(ref) == "draft", "conflict")
            lines = self.formula[ref]
            require(
                c.sku != self.recipes[ref].sku
                and all(line.sku != c.sku for line in lines.values()),
                "mismatch",
            )
            require(1 <= n <= 100 and 1 <= c.amount <= 100000 and 0 <= c.tax <= 5000)
            require(len(lines) < 16, "limit")
            self.ingredients[i] = lines[i] = c
        elif op == "approve":
            require(self.revision(i) == "draft", "conflict")
            recipe = self.recipes[i]
            require(recipe.actor != c.actor, "forbidden")
            require(self.formula[i], "empty")
            self.approvers[i] = c.actor
            self.active[recipe.sku] = i
        elif op == "revision":
            recipe = existing(self.recipes, i)
            return row(
                i,
                recipe.sku,
                recipe.units,
                recipe.actor,
                self.approvers.get(i, "-"),
                self.revision(i),
            )
        elif op == "standard":
            require(self.revision(i) != "draft", "conflict")
            require(1 <= n <= 1000)
            result = {}
            for key, line in self.formula[i].items():
                needed = quantity(line, n)
                result[key] = fields(line.sku, needed, needed * line.amount)
            return result
        elif op == "shift":
            fresh(self.shifts, i)
            require(
                self.today <= c.day <= 365000
                and 0 < n <= 10**6
                and 0 < c.amount <= 10**6
            )
            require(
                all((s.actor, s.day) != (c.actor, c.day) for s in self.shifts.values()),
                "duplicate",
            )
            self.shifts[i] = c
        elif op == "load":
            shift = existing(self.shifts, i)
            return row(
                i,
                shift.site,
                shift.actor,
                shift.day,
                shift.units,
                self.available(shift),
                shift.amount,
            )
        elif op == "plan":
            fresh(self.jobs, i)
            require(self.revision(ref) == "active", "conflict")
            shift = existing(self.shifts, c.key)
            require(shift.day >= self.today, "late")
            require(1 <= n <= 1000 and shift.day <= c.day <= 365000)
            require(self.minutes(c) <= self.available(shift), "capacity")
            self.jobs[i] = c
            self.issues[i] = []
            self.tests[i] = []
        elif op in ("slip", "secure", "consume", "input", "trace"):
            return self.material(c, contact)
        elif op in ("post", "entry", "books", "report"):
            return self.journal(c)
        elif op in (
            "sheet",
            "need",
            "sources",
            "scrapplan",
            "start",
            "pause",
            "resume",
            "disruption",
            "finish",
            "sample",
            "verdict",
            "quality",
            "store",
            "variance",
        ):
            return self.production(c, contact)
        else:
            raise Rejected("unknown")

    def material(self, c, contact):
        op, i = c.op, c.id
        if op == "slip":
            fresh(self.slips, i)
            job = existing(self.jobs, c.ref)
            require(self.status(job.id) == "planned", "conflict")
            _, required, drawn, _ = existing(self.need(job), c.key)
            require(c.units > 0 and 1 <= c.amount <= 100000)
            require(c.units <= required - drawn, "excess")
            self.slips[i] = c
            self.issues[job.id].append(c)
        elif op == "trace":
            totals = Counter()
            for key in self.consumed:
                slip = self.slips[key]
                if slip.actor == i:
                    totals[slip.ref] += slip.units
            return {
                j: fields(
                    self.recipes[self.jobs[j].ref].sku,
                    n,
                    self.status(j),
                    *self.quality(j)[3:],
                )
                for j, n in totals.items()
            }
        else:
            slip = existing(self.slips, i)
            shift = self.shifts[self.jobs[slip.ref].key]
            if op == "input":
                status = "held" if i in self.held else "issued"
                return row(
                    i,
                    slip.ref,
                    slip.key,
                    slip.units,
                    slip.amount,
                    slip.actor,
                    "consumed" if i in self.consumed else status,
                )
            if op == "secure":
                if i not in self.held:
                    contact(
                        c,
                        "warehouse",
                        "reserve",
                        id="M~" + i,
                        site=shift.site,
                        sku=self.ingredients[slip.key].sku,
                        units=slip.units,
                        recovery="duplicate",
                    )
                    self.held.add(i)
            elif i not in self.consumed:
                require(i in self.held, "conflict")
                require(self.today >= shift.day, "early")
                contact(c, "warehouse", "dispatch", id="M~" + i, recovery="conflict")
                self.consumed.add(i)

    def production(self, c, contact):
        op, i = c.op, c.id
        if op == "sample":
            fresh(self.samples, i)
            i = c.ref
        job = existing(self.jobs, i)
        shift = self.shifts[job.key]
        state = self.status(i)
        if op == "sheet":
            core = job.ref, job.key, job.units, job.day, job.actor, state
            if c.version == 1:
                return row(i, *core)
            end = self.finished.get(i)
            return row(
                i, *core, *((end.amount, end.units, end.day) if end else (0, 0, 0))
            )
        if op == "need":
            return {k: fields(*v) for k, v in self.need(job).items()}
        if op == "sources":
            return {
                s.id: fields(s.actor, self.ingredients[s.key].sku, s.units)
                for s in self.issues[i]
                if s.id in self.consumed
            }
        if op == "disruption":
            stops = self.stops.get(i, [])
            counts = Counter(reason for reason, _ in stops)
            ends = self.restarts.get(i, []) + [self.today]
            lost = sum(end - start for (_, start), end in zip(stops, ends))
            return row(i, counts["tool"], counts["safety"], counts["power"], lost)
        if op == "quality":
            return row(i, *self.quality(i))
        if op == "variance":
            require(i in self.finished, "conflict")
            return row(i, *self.variance(job))
        if op == "scrapplan":
            require(state == "planned" and not self.issues[i], "conflict")
            require(c.actor == job.actor, "forbidden")
            self.cancelled.add(i)
        elif op == "start":
            require(state == "planned", "conflict")
            require(c.actor == shift.actor, "forbidden")
            require(self.today >= shift.day, "early")
            require(
                all(needed == used for _, needed, _, used in self.need(job).values()),
                "materials",
            )
            self.stops[i] = []
            self.restarts[i] = []
        elif op == "resume":
            require(state == "stopped", "conflict")
            require(c.actor != shift.actor, "forbidden")
            self.restarts[i].append(self.today)
        elif op in ("pause", "finish"):
            require(state == "running", "conflict")
            require(c.actor == shift.actor, "forbidden")
            if op == "pause":
                require(c.kind in ("tool", "safety", "power"))
                self.stops[i].append((c.kind, self.today))
            else:
                require(0 <= c.units <= job.units and 0 < c.amount <= 10**6)
                self.finished[i] = c._replace(day=self.today)
        elif op in ("sample", "verdict"):
            require(state == "testing", "conflict")
            require(c.actor not in (job.actor, shift.actor), "forbidden")
            tested = self.quality(i)[0]
            if op == "sample":
                require(0 <= c.tax <= c.units and c.units > 0)
                require(tested + c.units <= self.finished[i].units, "excess")
                self.samples[c.id] = c
                self.tests[i].append(c)
            else:
                require(all(s.actor != c.actor for s in self.tests[i]), "forbidden")
                require(tested * 4 >= self.finished[i].units, "sample")
                self.signers[i] = c.actor
        elif op == "store" and state != "stocked":
            require(state == "released", "conflict")
            contact(
                c,
                "warehouse",
                "receive",
                id="M~" + i,
                site=shift.site,
                sku=self.recipes[job.ref].sku,
                units=self.quality(i)[3],
                recovery="duplicate",
            )
            self.stocked.add(i)

    def journal(self, c):
        i = c.id
        if c.op == "post":
            fresh(self.entries, i)
            job = existing(self.jobs, c.ref)
            state = self.status(job.id)
            require(state in ("waste", "stocked"), "conflict")
            fresh(self.booked, job.id)
            require(
                c.actor
                not in (
                    job.actor,
                    self.shifts[job.key].actor,
                    self.signers.get(job.id),
                ),
                "forbidden",
            )
            materials, labor = self.actual(job)
            cost = materials + labor
            inventory = cost if state == "stocked" else 0
            self.entries[i] = (
                job.id,
                self.today,
                c.actor,
                inventory,
                cost - inventory,
                materials,
                labor,
            )
            self.booked.add(job.id)
        elif c.op == "entry":
            return row(i, *existing(self.entries, i))
        elif c.op == "books":
            fresh(self.books, i)
            jobs = {
                j for j in self.finished if self.shifts[self.jobs[j].key].site == c.site
            }
            entries = [e for e in self.entries.values() if e[0] in jobs]
            totals = tuple(sum(e[k] for e in entries) for k in range(3, 7))
            pending = sum(sum(self.actual(self.jobs[j])) for j in jobs - self.booked)
            self.books[i] = c.site, self.today, *totals, pending
        else:
            report = existing(self.books, i)
            return row(i, *(report[:-1] if c.version == 1 else report))
