"""Offline reference books for recognition and consolidation."""

from dataclasses import dataclass, field


class _Reject(Exception):
    """A business rejection, before any local changes."""


def _require(condition, code="invalid"):
    if not condition:
        raise _Reject(code)


def _find(table, key, *states):
    _require(key in table, "missing")
    item = table[key]
    _require(not states or item.status in states, "conflict")
    return item


def _new(table, key):
    _require(key not in table, "duplicate")


def _row(*fields):
    return ":".join("-" if value == "" else str(value) for value in fields)


@dataclass
class _Book:
    unit: str
    company: str
    controller: str
    status: str = "open"


@dataclass
class _Line:
    agreement: str
    price: int
    start: int
    end: int
    kind: str
    status: str = "planned"
    allocation: int = 0
    delivery: int = 0
    # Keep an additive journal independent of the targets published on entries.
    posted: list[int] = field(default_factory=list)

    def target(self, day):
        if self.kind == "point":
            return self.allocation if 0 < self.delivery <= day else 0
        through = min(day, self.end)
        return (
            self.allocation
            * max(0, through - self.start + 1)
            // (self.end - self.start + 1)
        )


@dataclass
class _Agreement:
    book: str
    kind: str
    key: str
    maker: str
    original: int
    status: str = "draft"
    # Removing a line drops it here but keeps its public record.
    commitments: dict[str, _Line] = field(default_factory=dict)

    def allocate(self, amount):
        basis = sum(line.price for line in self.commitments.values())
        pieces = {
            key: divmod(line.price * amount, basis)
            for key, line in self.commitments.items()
        }
        remaining = amount - sum(q for q, _ in pieces.values())
        priority = sorted(pieces, key=lambda key: (-pieces[key][1], key))
        awards = {
            key: pieces[key][0] + int(rank < remaining)
            for rank, key in enumerate(priority)
        }
        _require(all(awards.values()), "small")
        assert sum(awards.values()) == amount
        for key, award in awards.items():
            self.commitments[key].allocation = award


@dataclass
class _Price:
    current: int
    revision: int = 1


@dataclass
class _Proposal:
    agreement: str
    actor: str
    amount: int
    revision: int
    status: str = "proposed"


@dataclass
class _Cut:
    day: int
    agreements: set[str]
    status: str = "open"
    entries: dict[str, str] = field(default_factory=dict)  # line -> entry


@dataclass(frozen=True)
class _Entry:
    cut: str
    line: str
    delta: int
    target: int


@dataclass
class _Group:
    officer: str
    currency: str
    releases: list[str] = field(default_factory=list)


@dataclass
class _Member:
    group: str
    book: str
    unit: str
    company: str
    share: int
    status: str = "active"


@dataclass
class _Imported:
    member: str
    agreement: str
    line: str
    delta: int
    converted: int
    owned: int
    status: str = "pending"
    source: str = ""
    counterparty: str = ""
    signer: str = ""


def _scale(amount, rate):
    whole, fraction = divmod(abs(amount) * rate, 10000)
    rounded = whole + int(fraction >= 5000)
    return -rounded if amount < 0 else rounded


@dataclass
class _Pack:
    group: str
    cut: str
    preparer: str
    members: dict[str, _Member]
    status: str = "collecting"
    rates: dict[str, int] = field(default_factory=dict)
    imports: dict[str, _Imported] = field(default_factory=dict)
    totals: dict[str, tuple[int, int, int, int]] = field(default_factory=dict)
    day: int = 0
    number: int = 0

    def gather(self, rows):
        coverage = {member.book: key for key, member in self.members.items()}
        imports = {}
        for entry, row in rows.items():
            book, agreement, line, raw = row.split(":")
            if book not in coverage:
                continue
            key = coverage[book]
            delta = int(raw)
            _require(abs(delta) <= 1_000_000)
            converted = _scale(delta, self.rates[key])
            owned = _scale(converted, self.members[key].share)
            imports[entry] = _Imported(key, agreement, line, delta, converted, owned)
        self.imports = imports
        self.status = "gathered"

    def submit(self):
        by_company = {member.company: [] for member in self.members.values()}
        for entry in self.imports.values():
            _require(entry.status in ("matched", "external"), "incomplete")
            by_company[self.members[entry.member].company].append(entry)
        for company, entries in by_company.items():
            exposure = sum(e.converted for e in entries)
            attributable = sum(e.owned for e in entries)
            eliminated = sum(e.owned for e in entries if e.status == "matched")
            reported = sum(e.owned for e in entries if e.status == "external")
            assert reported + eliminated == attributable
            self.totals[company] = exposure, attributable, eliminated, reported
        assert sum(t[0] for t in self.totals.values()) == sum(
            e.converted for e in self.imports.values()
        )
        self.status = "submitted"


class Review:
    """One history. The caller supplies the other authorities and handles storage."""

    def __init__(self, peer):
        self.peer = peer
        self.today = 1
        self.closed = 0
        self.open_cut = ""
        self.books = {}
        self.agreements = {}
        self.lines = {}
        self.cuts = {}
        self.entries = {}
        # Before migration only the original consideration exists.
        self.prices = None
        self.proposals = {}
        self.groups = {}
        self.members = {}
        self.packs = {}

    def execute(self, command: dict) -> dict:
        service = command.get("Service")
        try:
            if service == "recognition":
                rows = self._recognition(command)
            elif service == "consolidation":
                rows = self._consolidation(command)
            else:
                raise _Reject("unknown")
        except _Reject as error:
            return {"Code": str(error), "Rows": None}
        return {"Code": "ok", "Rows": rows}

    def _call(self, caller, service, op, key, **fields):
        fault = caller.get("Fault")
        _require(fault != "offline", "deferred")
        request = {"Service": service, "Op": op, "ID": key, **fields}
        if service == "recognition":
            result = self.execute(request)
        else:
            result = self.peer(request, caller["Service"])
        code = result["Code"]
        _require(fault != "lost" and code not in ("offline", "lost"), "deferred")
        _require(code == "ok", code)
        return result["Rows"]

    def _read(self, caller, service, op, key):
        return self._call(caller, service, op, key)[key].split(":")

    def _recognition(self, c):
        op = c.get("Op")
        key = c.get("ID", "")
        ref = c.get("Ref", "")
        actor = c.get("Actor", "")
        day = c.get("Day", 0)
        if op == "calendar":
            schema = 1 if self.prices is None else 2
            return {"schema": _row(schema, self.today, self.closed, self.open_cut)}
        if op == "advance":
            _require(day > self.today, "stale")
            _require(day <= 365000)
            self.today = day
        elif op == "migrate":
            _require(self.prices is None, "conflict")
            self.prices = {k: _Price(a.original) for k, a in self.agreements.items()}
        elif op == "book":
            _new(self.books, key)
            company, _, _, status = self._read(c, "charter", "unit", ref)
            _require(status == "active", "conflict")
            self.books[key] = _Book(ref, company, actor)
        elif op == "owner":
            b = _find(self.books, key)
            return {key: _row(b.unit, b.company, b.controller, b.status)}
        elif op in ("lock", "unlock"):
            before, after = ("open", "locked") if op == "lock" else ("locked", "open")
            _find(self.books, key, before).status = after
        elif op == "acquire":
            self._acquire(c, key, ref, actor)
        elif op in ("origin", "position", "submit", "cancel", "authorize", "return"):
            return self._agreement(c, key, op, actor)
        elif op in ("split", "remove", "deliver", "line"):
            return self._commitment(c, key, op, ref, day)
        elif op in ("cut", "seal", "abandon", "calculate", "period", "movement"):
            return self._period(c, key, op, ref, day)
        elif op in ("apply", "propose", "reject", "revision", "offer", "roll"):
            _require(self.prices is not None, "upgrade")
            return self._revision(c, key, op, ref, actor)
        else:
            raise _Reject("unknown")

    def _acquire(self, c, key, ref, actor):
        _new(self.agreements, key)
        book = _find(self.books, ref, "open")
        kind, source = c.get("Kind", ""), c.get("Key", "")
        feeds = {
            "trade": ("sales", "receivable", 3),
            "term": ("subscription", "invoice", 5),
            "transfer": ("treasury", "wire", 1),
        }
        _require(kind in feeds)
        for agreement in self.agreements.values():
            if agreement.status != "void":
                _require((agreement.kind, agreement.key) != (kind, source), "duplicate")
        _require(book.controller != actor, "separation")
        service, op, column = feeds[kind]
        row = self._read(c, service, op, source)
        if kind == "transfer":
            _require(row[-1] == "final", "waiting")
        value = int(row[column])
        _require(1 <= value <= 1_000_000)
        self.agreements[key] = _Agreement(ref, kind, source, actor, value)
        if self.prices is not None:
            self.prices[key] = _Price(value)

    def _agreement(self, c, key, op, actor):
        a = _find(self.agreements, key)
        lines = a.commitments.values()
        if op == "origin":
            return {key: _row(a.book, a.kind, a.key, a.maker, a.original, a.status)}
        if op == "position":
            current = a.original if self.prices is None else self.prices[key].current
            revenue = sum(sum(line.posted) for line in lines)
            return {key: _row(current, revenue, current - revenue)}
        if op in ("cancel", "submit"):
            _require(a.status == "draft", "conflict")
            if op == "cancel":
                _require(actor == a.maker, "denied")
                a.status = next_state = "void"
            else:
                _require(lines, "empty")
                a.allocate(a.original)
                a.status = "submitted"
                next_state = "awaiting"
        else:
            _require(a.status == "submitted", "conflict")
            if op == "return":
                try:
                    self._call(c, "charter", "receipt", key, Key="recognition")
                except _Reject as error:
                    if str(error) != "missing":
                        raise
                else:
                    raise _Reject("signed")
                a.status = "draft"
                next_state = "planned"
                for line in lines:
                    line.allocation = 0
            else:
                _require(not self.open_cut, "pending")
                book = self.books[a.book]
                _require(book.controller == actor, "denied")
                _require(all(line.start > self.closed for line in lines), "closed")
                self._call(
                    c,
                    "charter",
                    "sign",
                    key,
                    Ref=c.get("Key", ""),
                    Site=book.unit,
                    Actor=actor,
                    Key="recognition",
                    Kind="report",
                    Amount=a.original,
                )
                a.status = "active"
                next_state = "live"
        for line in lines:
            line.status = next_state

    def _commitment(self, c, key, op, ref, day):
        if op == "split":
            _new(self.lines, key)
            agreement = _find(self.agreements, ref, "draft")
            price, units, kind = c.get("Amount", 0), c.get("Units", 0), c.get("Kind")
            end = day + units - 1
            _require(1 <= price <= 1_000_000)
            _require(self.closed < day and 1 <= units <= 365 and end <= 365000)
            _require(kind in ("straight", "point"))
            _require(len(agreement.commitments) < 32, "limit")
            self.lines[key] = agreement.commitments[key] = _Line(
                ref, price, day, end, kind
            )
        elif op == "remove":
            line = _find(self.lines, key, "planned")
            agreement = _find(self.agreements, line.agreement, "draft")
            del agreement.commitments[key]
            line.status = "removed"
        elif op == "deliver":
            line = _find(self.lines, key, "live")
            _require(not self.open_cut, "pending")
            _require(line.kind == "point", "mismatch")
            _require(line.start <= day <= line.end and self.closed < day <= self.today)
            line.delivery = day
            line.status = "delivered"
        else:
            line = _find(self.lines, key)
            row = _row(
                line.agreement,
                line.price,
                line.start,
                line.end,
                line.kind,
                line.status,
                line.allocation,
            )
            return {key: row if c.get("Version") == 1 else _row(row, line.delivery)}

    def _period(self, c, key, op, ref, day):
        if op == "cut":
            _new(self.cuts, key)
            _require(not self.open_cut, "pending")
            _require(self.closed < day <= self.today)
            included = set()
            for name, agreement in self.agreements.items():
                _require(agreement.status != "submitted", "pending")
                if agreement.status == "active":
                    included.add(name)
            self.cuts[key] = _Cut(day, included)
            self.open_cut = key
        elif op == "calculate":
            _new(self.entries, key)
            cut = _find(self.cuts, ref, "open")
            name = c.get("Key", "")
            line = _find(self.lines, name, "live", "delivered")
            _require(line.agreement in cut.agreements, "conflict")
            _new(cut.entries, name)
            target = line.target(cut.day)
            self.entries[key] = _Entry(ref, name, target - sum(line.posted), target)
            cut.entries[name] = key
        elif op == "movement":
            e = _find(self.entries, key)
            status = {
                "open": "provisional",
                "sealed": "final",
                "abandoned": "discarded",
            }
            return {
                key: _row(
                    e.cut, e.line, e.delta, e.target, status[self.cuts[e.cut].status]
                )
            }
        elif op == "period":
            cut = _find(self.cuts, key)
            return {
                key: _row(cut.day, cut.status, len(cut.agreements), len(cut.entries))
            }
        else:
            cut = _find(self.cuts, key, "open")
            if op == "seal":
                expected = {
                    name
                    for agreement in cut.agreements
                    for name in self.agreements[agreement].commitments
                }
                _require(cut.entries.keys() == expected, "incomplete")
                for name, entry_id in cut.entries.items():
                    line = self.lines[name]
                    entry = self.entries[entry_id]
                    line.posted.append(entry.delta)
                    assert sum(line.posted) == entry.target == line.target(cut.day)
                self.closed = cut.day
                cut.status = "sealed"
            else:
                cut.status = "abandoned"
            self.open_cut = ""

    def _revision(self, c, key, op, ref, actor):
        if op == "roll":
            cut = _find(self.cuts, key, "sealed")
            rows = {}
            for name, entry_id in cut.entries.items():
                agreement = self.lines[name].agreement
                rows[entry_id] = _row(
                    self.agreements[agreement].book,
                    agreement,
                    name,
                    self.entries[entry_id].delta,
                )
            return rows
        if op == "revision":
            price = _find(self.prices, key)
            return {
                key: _row(price.revision, price.current, self.agreements[key].original)
            }
        if op == "propose":
            _new(self.proposals, key)
            agreement = _find(self.agreements, ref, "active")
            _require(self.books[agreement.book].controller != actor, "separation")
            amount = c.get("Amount", 0)
            price = self.prices[ref]
            _require(0 < amount < price.current)
            self.proposals[key] = _Proposal(ref, actor, amount, price.revision)
            return
        proposal = _find(self.proposals, key)
        if op == "offer":
            return {
                key: _row(
                    proposal.agreement,
                    proposal.actor,
                    proposal.amount,
                    proposal.revision,
                    proposal.status,
                )
            }
        _require(proposal.status == "proposed", "conflict")
        if op == "apply":
            _require(not self.open_cut, "pending")
        agreement = self.agreements[proposal.agreement]
        _require(self.books[agreement.book].controller == actor, "denied")
        if op == "reject":
            proposal.status = "rejected"
        else:
            price = self.prices[proposal.agreement]
            _require(price.revision == proposal.revision, "stale")
            agreement.allocate(proposal.amount)
            price.current = proposal.amount
            price.revision += 1
            proposal.status = "applied"

    def _consolidation(self, c):
        op = c.get("Op")
        key, ref, source = c.get("ID", ""), c.get("Ref", ""), c.get("Key", "")
        actor, amount = c.get("Actor", ""), c.get("Amount", 0)
        if op == "group":
            _new(self.groups, key)
            self.groups[key] = _Group(actor, c.get("Kind", ""))
        elif op == "member":
            _new(self.members, key)
            _find(self.groups, ref)
            for member in self.members.values():
                _require((member.group, member.book) != (ref, source), "duplicate")
            _require(1 <= amount <= 10000)
            unit, company, _, _ = self._read(c, "recognition", "owner", source)
            self.members[key] = _Member(ref, source, unit, company, amount)
        elif op in ("exclude", "reinstate"):
            before, after = (
                ("active", "excluded") if op == "exclude" else ("excluded", "active")
            )
            _find(self.members, key, before).status = after
        elif op == "stake":
            member = _find(self.members, key)
            _require(1 <= amount <= 10000)
            member.share = amount
        elif op == "affiliation":
            m = _find(self.members, key)
            return {key: _row(m.group, m.book, m.unit, m.company, m.share, m.status)}
        elif op == "open":
            _new(self.packs, key)
            group = _find(self.groups, ref)
            for pack in self.packs.values():
                if pack.status != "void":
                    _require((pack.group, pack.cut) != (ref, source), "duplicate")
            _require(actor != group.officer, "separation")
            members = {
                k: _Member(ref, m.book, m.unit, m.company, m.share)
                for k, m in self.members.items()
                if m.group == ref and m.status == "active"
            }
            _require(members, "empty")
            self.packs[key] = _Pack(ref, source, actor, members)
        elif op == "rate":
            pack = _find(self.packs, key, "collecting")
            _find(pack.members, ref)
            _require(1 <= amount <= 50000)
            pack.rates[ref] = amount
        elif op == "perimeter":
            pack = _find(self.packs, key)
            return {
                k: _row(m.book, m.company, m.share, pack.rates.get(k, 0))
                for k, m in pack.members.items()
            }
        elif op == "gather":
            pack = _find(self.packs, key, "collecting")
            _require(pack.members.keys() == pack.rates.keys(), "rate")
            pack.gather(self._call(c, "recognition", "roll", pack.cut))
        elif op == "imports":
            pack = _find(self.packs, key)
            return {
                k: _row(e.member, e.agreement, e.line, e.delta, e.converted, e.owned)
                for k, e in pack.imports.items()
            }
        elif op in ("classify", "match", "contest", "resolve"):
            pack = _find(self.packs, key, "gathered")
            entry = _find(pack.imports, ref)
            officer = self.groups[pack.group].officer
            if op == "classify":
                _require(entry.status == "pending", "duplicate")
                origin = self._read(c, "recognition", "origin", entry.agreement)
                entry.status = "internal" if origin[1] == "transfer" else "external"
                entry.source = origin[2]
            elif op == "match":
                _require(entry.status == "internal", "conflict")
                other = _find(pack.members, source)
                _require(
                    other.company != pack.members[entry.member].company, "domestic"
                )
                _require(actor not in (pack.preparer, officer), "separation")
                _require(amount == entry.converted, "mismatch")
                entry.status, entry.counterparty, entry.signer = (
                    "matched",
                    source,
                    actor,
                )
            elif op == "contest":
                _require(entry.status == "matched", "conflict")
                entry.status = "disputed"
            else:
                _require(entry.status == "disputed", "conflict")
                _require(actor == officer, "denied")
                entry.status = "matched"
        elif op == "pair":
            pack = _find(self.packs, key)
            entry = _find(pack.imports, ref)
            return {
                ref: _row(entry.status, entry.source, entry.counterparty, entry.signer)
            }
        elif op == "submit":
            _find(self.packs, key, "gathered").submit()
        elif op == "report":
            pack = _find(self.packs, key, "submitted", "signed", "released")
            return {company: _row(*totals) for company, totals in pack.totals.items()}
        elif op == "void":
            _find(self.packs, key, "collecting", "gathered").status = "void"
        elif op == "certify":
            pack = _find(self.packs, key, "submitted")
            _require(actor == self.groups[pack.group].officer, "denied")
            first = pack.members[min(pack.members)]
            self._call(
                c,
                "charter",
                "sign",
                key,
                Ref=ref,
                Site=first.unit,
                Actor=actor,
                Key="consolidation",
                Kind="audit",
                Amount=max(1, len(pack.imports)),
            )
            pack.status = "signed"
        elif op == "release":
            pack = _find(self.packs, key, "signed")
            day = c.get("Day", 0)
            _require(1 <= day <= 365000)
            releases = self.groups[pack.group].releases
            _require(not releases or day > self.packs[releases[-1]].day, "stale")
            releases.append(key)
            pack.day, pack.number, pack.status = day, len(releases), "released"
        elif op == "pack":
            pack = _find(self.packs, key)
            row = _row(pack.group, pack.cut, pack.preparer, pack.status)
            return {
                key: row if c.get("Version") == 1 else _row(row, pack.day, pack.number)
            }
        elif op == "archive":
            group = _find(self.groups, key)
            return {
                str(number): _row(name, self.packs[name].cut, self.packs[name].day)
                for number, name in enumerate(group.releases, 1)
            }
        elif op == "variance":
            current = _find(self.packs, key, "released")
            earlier = _find(self.packs, ref, "released")
            _require(current.group == earlier.group, "mismatch")
            _require(current.number > earlier.number, "stale")
            return {
                company: str(
                    current.totals.get(company, (0,))[-1]
                    - earlier.totals.get(company, (0,))[-1]
                )
                for company in current.totals.keys() | earlier.totals.keys()
            }
        else:
            raise _Reject("unknown")
