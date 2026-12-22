"""Independent, in-memory interpretation of the roster and payroll contracts.

All peer interactions precede local writes. A caller simulating a cut can
discard its local snapshot while retaining the independently recorded signature.
"""

from collections import Counter, defaultdict
from dataclasses import dataclass, field


class _Rejected(Exception):
    """A contract rejection, distinct from an internal consistency failure."""


def _require(condition, code="invalid"):
    if not condition:
        raise _Rejected(code)


def _new(records, name):
    _require(name not in records, "duplicate")


def _get(records, name, *statuses):
    _require(name in records, "missing")
    result = records[name]
    if statuses:
        _require(result.status in statuses, "conflict")
    return result


def _encode(*values):
    return ":".join("-" if x == "" else str(x) for x in values)


def _row(name, *values):
    return {name: _encode(*values)}


def _day(hour):
    return 1 + (hour - 1) // 24


def _week(hour):
    return 1 + (hour - 1) // 168


def _intersects(left, right):
    return max(left.start, right.start) < min(left.stop, right.stop)


@dataclass
class _Office:
    unit: str
    company: str
    supervisor: str
    capacity: int
    holidays: set[int] = field(default_factory=set)


@dataclass
class _Worker:
    office: str
    identity: str
    wage: int
    hours: int
    status: str = "employed"


@dataclass
class _Certificate:
    worker: str
    activity: str
    expiry: int
    status: str = "current"


@dataclass
class _Leave:
    worker: str
    start: int
    stop: int
    status: str = "requested"


@dataclass
class _Shift:
    office: str
    activity: str
    start: int
    stop: int
    worker: str = ""
    status: str = "open"
    wage: int = 0
    hours: int = 0
    holidays: frozenset[int] = frozenset()
    arrival: int = 0
    departure: int = 0

    def worked(self):
        return range(self.arrival, self.departure)

    def scheduled(self):
        return range(self.start, self.stop)

    def committed(self):
        return self.status in ("published", "working", "filed", "approved")


@dataclass
class _Profile:
    worker: str
    rate: int
    allowance: int
    status: str = "active"


@dataclass
class _Contribution:
    run: str
    shift: str
    identity: str
    start: int
    stop: int
    wage: int
    hours: int
    flags: str
    status: str = "included"


@dataclass(frozen=True)
class _Slip:
    hours: int
    overtime: int
    holidays: int
    gross: int
    withheld: int

    @property
    def net(self):
        return self.gross - self.withheld


@dataclass
class _Run:
    company: str
    week: int
    preparer: str
    status: str = "collecting"
    slips: dict[str, _Slip] = field(default_factory=dict)


@dataclass
class _Payment:
    run: str
    identity: str
    amount: int
    status: str = "pending"
    wire: str = ""


class Review:
    """Evaluate a command against the current history, using peer(command, origin)."""

    def __init__(self, peer):
        self.peer = peer
        self.now = 1
        self.offices = {}
        self.workers = {}
        self.certificates = {}
        self.leaves = {}
        self.shifts = {}
        self.profiles = {}
        self.runs = {}
        self.sources = {}
        self.payments = {}

    def execute(self, command: dict):
        try:
            match command.get("Service"):
                case "roster":
                    rows = self._roster(command)
                case "payroll":
                    rows = self._payroll(command)
                case _:
                    raise _Rejected("unknown")
        except _Rejected as exc:
            return {"Code": exc.args[0], "Rows": None}
        return {"Code": "ok", "Rows": rows}

    def _contact(self, request, service, op, name, **args):
        fault = request.get("Fault")
        _require(fault != "offline", "deferred")
        message = dict(Service=service, Op=op, ID=name, **args)
        if service == "roster":
            reply = self.execute(message)
        else:
            reply = self.peer(message, request["Service"])
        code = reply["Code"]
        _require(fault != "lost" and code not in ("lost", "offline"), "deferred")
        _require(code == "ok", code)
        return reply["Rows"]

    def _credential(self, shift):
        _require(
            any(
                cert.worker == shift.worker
                and cert.activity == shift.activity
                and cert.status == "current"
                and cert.expiry >= _day(shift.stop - 1)
                for cert in self.certificates.values()
            ),
            "credential",
        )

    def _publish(self, shift, actor):
        office = self.offices[shift.office]
        _require(office.supervisor == actor, "denied")
        _require(self.now <= shift.start, "late")
        worker = _get(self.workers, shift.worker, "employed")
        self._credential(shift)
        _require(
            not any(
                leave.worker == shift.worker
                and leave.status == "granted"
                and _intersects(leave, shift)
                for leave in self.leaves.values()
            ),
            "absent",
        )
        others = [s for s in self.shifts.values() if s.committed()]
        assigned = [s for s in others if s.worker == shift.worker]
        _require(not any(_intersects(s, shift) for s in assigned), "overlap")
        _require(
            all(
                s.stop + 10 <= shift.start or shift.stop + 10 <= s.start
                for s in assigned
            ),
            "rest",
        )
        schedule = Counter(_week(h) for s in [*assigned, shift] for h in s.scheduled())
        _require(max(schedule.values()) <= 60, "hours")
        occupancy = Counter(
            h for s in others if s.office == shift.office for h in s.scheduled()
        )
        _require(
            all(occupancy[h] < office.capacity for h in shift.scheduled()), "capacity"
        )
        shift.holidays = frozenset(
            h for h in shift.scheduled() if _day(h) in office.holidays
        )
        shift.wage, shift.hours = worker.wage, worker.hours
        shift.status = "published"

    def _roster(self, c):
        op, name, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, kind = c.get("Actor", ""), c.get("Kind", "")
        amount, units, day = c.get("Amount", 0), c.get("Units", 0), c.get("Day", 0)
        legacy = c.get("Version") == 1
        match op:
            case "office":
                _new(self.offices, name)
                _require(1 <= amount <= 1_000_000)
                unit = self._contact(c, "charter", "unit", ref)
                company, _, _, status = unit[ref].split(":")
                _require(status == "active", "conflict")
                self.offices[name] = _Office(ref, company, actor, amount)
            case "limit":
                office = _get(self.offices, name)
                _require(1 <= amount <= 1_000_000)
                counts = Counter(
                    h
                    for s in self.shifts.values()
                    if s.office == name and s.committed()
                    for h in s.scheduled()
                )
                _require(max(counts.values(), default=0) <= amount, "capacity")
                office.capacity = amount
            case "person":
                _new(self.workers, name)
                _get(self.offices, ref)
                _require(
                    all(w.identity != actor for w in self.workers.values()), "duplicate"
                )
                _require(1 <= amount <= 1_000_000 and 1 <= units <= 48)
                self.workers[name] = _Worker(ref, actor, amount, units)
            case "suspend" | "restore":
                before, after = (
                    ("employed", "suspended")
                    if op == "suspend"
                    else ("suspended", "employed")
                )
                _get(self.workers, name, before).status = after
            case "revise":
                worker = _get(self.workers, name, "employed")
                _require(1 <= amount <= 1_000_000 and 1 <= units <= 48)
                worker.wage, worker.hours = amount, units
            case "worker":
                worker = _get(self.workers, name)
                return _row(
                    name,
                    worker.office,
                    worker.identity,
                    worker.wage,
                    worker.hours,
                    worker.status,
                )
            case "advance":
                _require(day > self.now, "stale")
                _require(day <= 1_000_001)
                self.now = day
            case "skill":
                _new(self.certificates, name)
                _get(self.workers, ref)
                _require(_day(self.now) <= day <= 365_000)
                self.certificates[name] = _Certificate(ref, kind, day)
            case "invalidate":
                _get(self.certificates, name, "current").status = "revoked"
            case "credential":
                cert = _get(self.certificates, name)
                return _row(name, cert.worker, cert.activity, cert.expiry, cert.status)
            case "holiday":
                office = _get(self.offices, name)
                _require(1 <= day <= 365_000)
                _new(office.holidays, day)
                office.holidays.add(day)
            case "request":
                _new(self.leaves, name)
                _get(self.workers, ref, "employed")
                _require(
                    day >= self.now and 1 <= units <= 720 and day + units <= 1_000_001
                )
                self.leaves[name] = _Leave(ref, day, day + units)
            case "decide":
                leave = _get(self.leaves, name, "requested")
                home = self.workers[leave.worker].office
                _require(actor == self.offices[home].supervisor, "denied")
                _require(kind in ("grant", "refuse"))
                if kind == "grant":
                    for other in self.leaves.values():
                        if other.worker == leave.worker and other.status == "granted":
                            _require(not _intersects(other, leave), "overlap")
                    for s in self.shifts.values():
                        if s.worker == leave.worker and s.status in (
                            "published",
                            "working",
                            "filed",
                        ):
                            _require(not _intersects(s, leave), "overlap")
                leave.status = "granted" if kind == "grant" else "refused"
            case "withdraw":
                leave = _get(self.leaves, name, "requested", "granted")
                _require(self.now < leave.start, "late")
                leave.status = "withdrawn"
            case "absence":
                leave = _get(self.leaves, name)
                return _row(name, leave.worker, leave.start, leave.stop, leave.status)
            case "shift":
                _new(self.shifts, name)
                _get(self.offices, ref)
                _require(
                    day >= self.now and 1 <= units <= 12 and day + units <= 1_000_001
                )
                self.shifts[name] = _Shift(ref, kind, day, day + units)
            case "offer":
                s = _get(self.shifts, name, "open")
                w = _get(self.workers, ref, "employed")
                _require(
                    self.offices[w.office].company == self.offices[s.office].company,
                    "mismatch",
                )
                _require(self.now <= s.start, "late")
                s.worker, s.status = ref, "offered"
            case "retract":
                s = _get(self.shifts, name, "offered")
                s.worker, s.status = "", "open"
            case "publish":
                self._publish(_get(self.shifts, name, "offered"), actor)
            case "cancel":
                s = _get(self.shifts, name, "open", "offered", "published")
                _require(self.now <= s.start, "late")
                s.status = "cancelled"
            case "duty":
                s = _get(self.shifts, name)
                values = (
                    s.office,
                    s.activity,
                    s.start,
                    s.stop,
                    s.worker,
                    s.status,
                    s.wage,
                    s.hours,
                )
                return _row(name, *(values[:6] if legacy else values))
            case "load":
                _get(self.offices, name)
                _require(1 <= day <= 1_000_000)
                return {
                    key: _encode(s.worker, s.activity, s.status)
                    for key, s in self.shifts.items()
                    if s.office == name and s.committed() and day in s.scheduled()
                }
            case "enter":
                s = _get(self.shifts, name, "published")
                _require(self.workers[s.worker].identity == actor, "denied")
                _get(self.workers, s.worker, "employed")
                _require(self.now in s.scheduled(), "outside")
                self._credential(s)
                s.arrival, s.status = self.now, "working"
            case "miss":
                s = _get(self.shifts, name, "published")
                _require(self.now >= s.stop, "early")
                s.status = "absent"
            case "exit":
                s = _get(self.shifts, name, "working")
                _require(self.workers[s.worker].identity == actor, "denied")
                _require(self.now > s.arrival, "early")
                s.departure, s.status = min(self.now, s.stop), "filed"
            case "amend":
                s = _get(self.shifts, name, "filed")
                _require(self.workers[s.worker].identity == actor, "denied")
                _require(s.start <= day < day + units <= min(s.stop, self.now))
                s.arrival, s.departure = day, day + units
            case "approve":
                s = _get(self.shifts, name, "filed")
                office = self.offices[s.office]
                _require(
                    actor == office.supervisor
                    and actor != self.workers[s.worker].identity,
                    "denied",
                )
                self._contact(
                    c,
                    "charter",
                    "sign",
                    name,
                    Ref=ref,
                    Site=office.unit,
                    Actor=actor,
                    Key="roster",
                    Kind="employ",
                    Amount=len(s.worked()),
                )
                s.status = "approved"
            case "time":
                s = _get(self.shifts, name)
                return _row(
                    name,
                    s.arrival,
                    s.departure,
                    len(s.worked()),
                    len(s.holidays.intersection(s.worked())),
                )
            case "record":
                s = _get(self.shifts, name, "approved")
                office = self.offices[s.office]
                values = (
                    s.worker,
                    s.office,
                    office.unit,
                    office.company,
                    self.workers[s.worker].identity,
                    s.arrival,
                    s.departure,
                    s.wage,
                    s.hours,
                )
                if legacy:
                    return _row(name, *values)
                flags = "".join("1" if h in s.holidays else "0" for h in s.worked())
                return _row(name, *values, flags)
            case "week":
                _get(self.workers, name)
                _require(1 <= day <= 5953)
                rows = {}
                for key, s in self.shifts.items():
                    if s.status == "approved" and s.worker == name:
                        hours = {h for h in s.worked() if _week(h) == day}
                        if hours:
                            rows[key] = _encode(len(hours), len(hours & s.holidays))
                return rows
            case _:
                raise _Rejected("unknown")

    def _included(self, run_id):
        return [
            entry
            for entry in self.sources.values()
            if entry.run == run_id and entry.status == "included"
        ]

    def _import(self, c, name, ref, key):
        _new(self.sources, name)
        run = _get(self.runs, ref, "collecting")
        _require(all(e.shift != key for e in self._included(ref)), "duplicate")
        record = self._contact(c, "roster", "record", key)
        worker, _, _, company, identity, start, stop, wage, hours, flags = record[
            key
        ].split(":")
        _require(run.company == company, "mismatch")
        first = 1 + 168 * (run.week - 1)
        begin = max(first, int(start))
        end = min(first + 168, int(stop))
        _require(begin < end, "outside")
        _require(_get(self.profiles, identity).worker == worker, "mismatch")
        portion = flags[begin - int(start) : end - int(start)]
        assert len(portion) == end - begin
        self.sources[name] = _Contribution(
            ref, key, identity, begin, end, int(wage), int(hours), portion
        )

    def _verify(self, c, name, ref):
        run = _get(self.runs, name, "collecting")
        profile = _get(self.profiles, ref)
        expected = self._contact(c, "roster", "week", profile.worker, Day=run.week)
        actual = {
            e.shift: _encode(e.stop - e.start, e.flags.count("1"))
            for e in self._included(name)
            if e.identity == ref
        }
        common = expected.keys() & actual.keys()
        matches = sum(expected[k] == actual[k] for k in common)
        return _row(
            name,
            matches,
            len(expected) - len(common),
            len(actual) - len(common),
            len(common) - matches,
        )

    def _calculate(self, name):
        run = _get(self.runs, name, "collecting")
        sources = self._included(name)
        _require(sources, "empty")
        by_worker = defaultdict(list)
        for entry in sources:
            _require(self.profiles[entry.identity].status == "active", "blocked")
            for offset, digit in enumerate(entry.flags):
                by_worker[entry.identity].append(
                    (entry.start + offset, entry.wage, entry.hours, int(digit))
                )
        slips = {}
        for identity, timesheet in by_worker.items():
            profile = self.profiles[identity]
            overtime = holidays = gross = 0
            assert len({h for h, *_ in timesheet}) == len(timesheet)
            for ordinal, (_, wage, contract, holiday) in enumerate(
                sorted(timesheet), 1
            ):
                premium = ordinal > contract
                overtime += premium
                holidays += holiday
                gross += wage * (1 + holiday)
                if premium:
                    gross += (wage + 1) // 2
            taxable = max(0, gross - profile.allowance)
            whole, fraction = divmod(taxable * profile.rate, 10_000)
            withheld = whole + (fraction >= 5_000)
            assert 0 <= withheld <= taxable <= gross
            slips[identity] = _Slip(len(timesheet), overtime, holidays, gross, withheld)
        assert sum(x.hours for x in slips.values()) == sum(
            e.stop - e.start for e in sources
        )
        assert sum(x.holidays for x in slips.values()) == sum(
            e.flags.count("1") for e in sources
        )
        run.slips, run.status = slips, "calculated"

    def _balances(self, run_id):
        # Derive both balances from remittances so cancelled reservations
        # cannot leak into later calculations or survive a fresh projection.
        paid, reserved = Counter(), Counter()
        for payment in self.payments.values():
            if payment.run == run_id:
                if payment.status == "paid":
                    paid[payment.identity] += payment.amount
                elif payment.status == "pending":
                    reserved[payment.identity] += payment.amount
        slips = self.runs[run_id].slips
        assert paid.keys() | reserved.keys() <= slips.keys()
        for identity, slip in slips.items():
            assert 0 <= paid[identity] + reserved[identity] <= slip.net
        return paid, reserved

    def _totals(self, name):
        run = self.runs[name]
        paid, reserved = self._balances(name)
        gross = sum(s.gross for s in run.slips.values())
        tax = sum(s.withheld for s in run.slips.values())
        due = sum(s.net - paid[identity] for identity, s in run.slips.items())
        assert gross == tax + sum(paid.values()) + due
        assert run.status != "closed" or due == 0
        return gross, tax, sum(paid.values()), due, sum(reserved.values())

    def _payroll(self, c):
        op, name, ref = c.get("Op"), c.get("ID", ""), c.get("Ref", "")
        actor, key = c.get("Actor", ""), c.get("Key", "")
        amount, tax, day = c.get("Amount", 0), c.get("Tax", 0), c.get("Day", 0)
        match op:
            case "enroll":
                _new(self.profiles, name)
                worker = self._contact(c, "roster", "worker", ref)
                _require(worker[ref].split(":")[1] == name, "mismatch")
                _require(0 <= tax <= 10_000 and 0 <= amount <= 1_000_000)
                self.profiles[name] = _Profile(ref, tax, amount)
            case "change":
                profile = _get(self.profiles, name, "active")
                _require(0 <= tax <= 10_000 and 0 <= amount <= 1_000_000)
                profile.rate, profile.allowance = tax, amount
            case "block" | "unblock":
                before, after = (
                    ("active", "blocked") if op == "block" else ("blocked", "active")
                )
                _get(self.profiles, name, before).status = after
            case "profile":
                profile = _get(self.profiles, name)
                return _row(
                    name,
                    profile.worker,
                    profile.rate,
                    profile.allowance,
                    profile.status,
                )
            case "run":
                _new(self.runs, name)
                _require(1 <= day <= 5953)
                _require(
                    not any(
                        r.company == ref and r.week == day and r.status != "void"
                        for r in self.runs.values()
                    ),
                    "duplicate",
                )
                self.runs[name] = _Run(ref, day, actor)
            case "import":
                self._import(c, name, ref, key)
            case "drop":
                entry = _get(self.sources, name, "included")
                _get(self.runs, entry.run, "collecting")
                entry.status = "removed"
            case "source":
                e = _get(self.sources, name)
                return _row(
                    name,
                    e.run,
                    e.shift,
                    e.identity,
                    e.start,
                    e.stop,
                    e.wage,
                    e.hours,
                    e.flags,
                    e.status,
                )
            case "verify":
                return self._verify(c, name, ref)
            case "calculate":
                self._calculate(name)
            case "reopen":
                run = _get(self.runs, name, "calculated")
                run.slips, run.status = {}, "collecting"
            case "void":
                _get(self.runs, name, "collecting", "calculated").status = "void"
            case "slip":
                run = _get(self.runs, name)
                slip = _get(run.slips, ref)
                values = (
                    slip.hours,
                    slip.overtime,
                    slip.holidays,
                    slip.gross,
                    slip.withheld,
                    slip.net,
                )
                if c.get("Version") == 1:
                    return _row(ref, *values)
                paid, _ = self._balances(name)
                return _row(ref, *values, paid[ref], slip.net - paid[ref])
            case "submit":
                _get(self.runs, name, "calculated").status = "submitted"
            case "authorize":
                run = _get(self.runs, name, "submitted")
                _require(actor != run.preparer, "separation")
                self._contact(
                    c,
                    "charter",
                    "sign",
                    name,
                    Ref=ref,
                    Site=c.get("Site", ""),
                    Actor=actor,
                    Key="payroll",
                    Kind="release",
                    Amount=len(run.slips),
                )
                run.status = "authorized"
            case "release":
                _new(self.payments, name)
                run = _get(self.runs, ref, "authorized")
                slip = _get(run.slips, key)
                _require(1 <= amount <= 1_000_000)
                paid, reserved = self._balances(ref)
                _require(amount + paid[key] + reserved[key] <= slip.net, "balance")
                self.payments[name] = _Payment(ref, key, amount)
            case "cancel":
                _get(self.payments, name, "pending").status = "cancelled"
            case "confirm":
                payment = _get(self.payments, name, "pending")
                _require(
                    all(p.wire != ref for p in self.payments.values()), "duplicate"
                )
                wire = self._contact(c, "treasury", "wire", ref)
                _, principal, _, _, _, _, _, status = wire[ref].split(":")
                _require(status == "final", "waiting")
                _require(int(principal) == payment.amount, "mismatch")
                payment.status, payment.wire = "paid", ref
            case "payment":
                p = _get(self.payments, name)
                return _row(name, p.run, p.identity, p.amount, p.status, p.wire)
            case "close":
                run = _get(self.runs, name, "authorized")
                _, _, _, due, _ = self._totals(name)
                _require(due == 0, "balance")
                run.status = "closed"
            case "summary":
                run = _get(self.runs, name)
                gross, withheld, paid, _, _ = self._totals(name)
                return _row(
                    name,
                    run.company,
                    run.week,
                    run.preparer,
                    run.status,
                    len(run.slips),
                    gross,
                    withheld,
                    paid,
                )
            case "liability":
                rows = {}
                for run_id, run in self.runs.items():
                    if run.company == name and run.status in ("authorized", "closed"):
                        _, withheld, _, due, reserved = self._totals(run_id)
                        rows[run_id] = _encode(run.week, due, reserved, withheld)
                return rows
            case _:
                raise _Rejected("unknown")
