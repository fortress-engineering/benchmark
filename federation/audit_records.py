"""Independent, in-memory reading of the filing and disclosure contracts.

Only peer projections cross authority boundaries. Each operation checks all its
conditions before changing local facts. An independently completed call may
therefore still be visible on a retry following a lost reply.
"""

from dataclasses import dataclass


class _Refused(Exception):
    pass


def _require(condition, code="conflict"):
    if not condition:
        raise _Refused(code)


def _existing(records, key, *states):
    _require(key in records, "missing")
    record = records[key]
    _require(not states or record.status in states)
    return record


def _new(records, key):
    _require(key not in records, "duplicate")


def _row(*fields):
    return ":".join(map(str, fields))


def _totals(entries):
    sums = {}
    for kind, a, b in entries:
        count, first, second = sums.get(kind, (0, 0, 0))
        sums[kind] = count + 1, first + a, second + b
    return sums


@dataclass
class _Sender:
    unit: str
    company: str
    officer: str
    status: str = "enabled"
    protocol: int = 1
    last: int = 0


@dataclass
class _Return:
    sender: str
    period: int
    preparer: str
    parent: str
    protocol: int
    status: str = "draft"
    serial: int = 0
    reason: str = "-"
    payload: str = ""


@dataclass
class _Item:
    filing: str
    kind: str
    key: str
    a: int
    b: int
    status: str = "included"


@dataclass
class _Receipt:
    sender: str
    serial: int
    protocol: int
    payload: str
    status: str = "pending"
    reason: str = "-"

    @property
    def transmission(self):
        return self.sender, self.serial, self.protocol, self.payload


@dataclass
class _Vault:
    unit: str
    custodian: str
    retention: int
    status: str = "open"


@dataclass
class _Document:
    vault: str
    filing: str
    sender: str
    period: int
    protocol: int
    status: str = "indexed"
    until: int = 0
    payload: str = ""


@dataclass
class _Hold:
    document: str
    holder: str
    status: str = "active"


@dataclass
class _Request:
    document: str
    recipient: str
    kind: str
    expiry: int
    views: int
    used: int = 0
    status: str = "requested"


@dataclass(frozen=True)
class _Ticket:
    request: str
    day: int


class Review:
    """Oracle for filing, bureau and disclosure with a caller-provided peer."""

    def __init__(self, peer):
        self.peer = peer
        self.senders = {}
        self.returns = {}
        self.items = {}
        self.receipts = {}
        self.today = 1
        self.vaults = {}
        self.documents = {}
        self.holds = {}
        self.requests = {}
        self.tickets = {}

    def execute(self, command: dict) -> dict:
        return self._route(command, None)

    def _route(self, command, origin):
        try:
            service = command.get("Service")
            if service == "bureau":
                rows = self._bureau(command, origin)
            elif service == "filing":
                rows = self._filing(command)
            elif service == "disclosure":
                rows = self._disclosure(command)
            else:
                raise _Refused("unknown")
        except _Refused as error:
            return {"Code": str(error), "Rows": None}
        return {"Code": "ok", "Rows": rows}

    def _call(self, command, service, operation, key, **fields):
        fault = command.get("Fault")
        _require(fault != "offline", "deferred")
        request = dict(Service=service, Op=operation, ID=key, **fields)
        origin = command["Service"]
        if service in ("bureau", "filing"):
            reply = self._route(request, origin)
        else:
            reply = self.peer(request, origin)
        code = reply["Code"]
        _require(fault != "lost" and code not in ("offline", "lost"), "deferred")
        _require(code == "ok", code)
        return reply["Rows"]

    def _company(self, command, unit):
        company, _, _, status = self._call(command, "charter", "unit", unit)[
            unit
        ].split(":")
        _require(status == "active")
        return company

    def _bureau(self, command, origin):
        op = command.get("Op")
        key = command.get("ID", "")
        if op == "receive":
            _require(origin == "filing", "forbidden")
            incoming = _Receipt(
                command["Ref"], command["Amount"], command["Version"], command["SKU"]
            )
            if key in self.receipts:
                _require(
                    incoming.transmission == self.receipts[key].transmission, "disputed"
                )
                return
            _require(incoming.protocol in (1, 2), "invalid")
            _require(
                all(
                    (r.sender, r.serial) != (incoming.sender, incoming.serial)
                    for r in self.receipts.values()
                ),
                "duplicate",
            )
            self.receipts[key] = incoming
        elif op in ("accept", "refuse"):
            receipt = _existing(self.receipts, key, "pending")
            if op == "refuse":
                receipt.status, receipt.reason = "rejected", command["Kind"]
            else:
                receipt.status = "accepted"
        elif op == "status":
            receipt = _existing(self.receipts, key)
            return {key: _row(receipt.status, receipt.reason)}
        elif op == "inspect":
            return {key: _row(*_existing(self.receipts, key).transmission)}
        else:
            raise _Refused("unknown")

    def _included(self, filing):
        return {
            i: item
            for i, item in self.items.items()
            if item.filing == filing and item.status == "included"
        }

    def _schedule(self, filing):
        return _totals((i.kind, i.a, i.b) for i in self._included(filing).values())

    def _source(self, command, filing, kind, key):
        def read(service, op):
            return self._call(command, service, op, key)[key].split(":")

        if kind == "wages":
            company, week, _, status, _, gross, withheld, _ = read("payroll", "summary")
            _require(status == "closed", "waiting")
            _require(
                company == self.senders[filing.sender].company
                and int(week) == filing.period,
                "mismatch",
            )
            return int(gross), int(withheld)
        if kind == "imports":
            _, _, _, status, _, duty, vat, _, penalty = read("customs", "declaration")
            _require(status == "closed", "waiting")
            return int(duty) + int(vat), int(penalty)
        if kind == "clearing":
            period, _, _, corrections, gross, status = read("control", "register")
            _require(status == "sealed", "waiting")
            _require(int(period) == filing.period, "mismatch")
            return int(gross), int(corrections)
        if kind == "credit":
            principal, fee, paid, _, written = read("factor", "exposure")
            _require(int(principal) == int(fee) == 0, "waiting")
            return int(paid), int(written)
        raise _Refused("invalid")

    def _filing(self, command):
        op = command.get("Op")
        key = command.get("ID", "")
        ref = command.get("Ref", "")
        actor = command.get("Actor", "")
        day = command.get("Day", 0)
        if op == "enroll":
            _new(self.senders, key)
            self.senders[key] = _Sender(ref, self._company(command, ref), actor)
        elif op == "suspend":
            _existing(self.senders, key, "enabled").status = "suspended"
        elif op == "restore":
            _existing(self.senders, key, "suspended").status = "enabled"
        elif op == "modernize":
            sender = _existing(self.senders, key)
            _require(sender.protocol == 1)
            sender.protocol = 2
        elif op == "sender":
            s = _existing(self.senders, key)
            return {
                key: _row(s.unit, s.company, s.officer, s.status, s.protocol, s.last)
            }
        elif op in ("open", "amend"):
            _new(self.returns, key)
            if op == "open":
                parent, sender_id, period = "-", ref, day
            else:
                previous = _existing(self.returns, ref, "accepted")
                parent, sender_id, period = ref, previous.sender, previous.period
            sender = _existing(self.senders, sender_id, "enabled")
            _require(1 <= period <= 365000, "invalid")
            _require(actor != sender.officer, "separation")
            _require(
                not any(
                    r.sender == sender_id
                    and r.period == period
                    and r.parent == parent
                    and r.status != "void"
                    for r in self.returns.values()
                ),
                "duplicate",
            )
            self.returns[key] = _Return(
                sender_id, period, actor, parent, sender.protocol
            )
        elif op == "void":
            _existing(self.returns, key, "draft", "rejected").status = "void"
        elif op == "include":
            _new(self.items, key)
            filing = _existing(self.returns, ref, "draft")
            kind, source = command.get("Kind", ""), command.get("Key", "")
            _require(
                not any(
                    (i.kind, i.key) == (kind, source)
                    for i in self._included(ref).values()
                ),
                "duplicate",
            )
            a, b = self._source(command, filing, kind, source)
            _require(0 <= min(a, b) and max(a, b) <= 10**12, "invalid")
            if filing.protocol == 1:
                _require(kind != "credit" and max(a, b) < 10**9, "upgrade")
            self.items[key] = _Item(ref, kind, source, a, b)
        elif op == "remove":
            item = _existing(self.items, key, "included")
            _existing(self.returns, item.filing, "draft")
            item.status = "removed"
        elif op == "item":
            i = _existing(self.items, key)
            return {key: _row(i.filing, i.kind, i.key, i.a, i.b, i.status)}
        elif op == "totals":
            _existing(self.returns, key)
            return {k: _row(*values) for k, values in self._schedule(key).items()}
        elif op == "submit":
            filing = _existing(self.returns, key, "draft")
            items = self._included(key)
            _require(items, "empty")
            _require(len(items) <= 64, "limit")
            sender = self.senders[filing.sender]
            serial = sender.last + 1
            header = (
                filing.protocol,
                filing.sender,
                serial,
                filing.period,
                filing.parent,
                len(items),
            )
            parts = [",".join(map(str, header))]
            for item_id, item in sorted(
                items.items(), key=lambda pair: (pair[1].kind, pair[1].key)
            ):
                segment = f"{item.kind},{item.key},{item.a},{item.b}"
                if filing.protocol == 2:
                    segment += "," + item_id
                parts.append(segment)
            filing.payload = ";".join(parts)
            sender.last = filing.serial = serial
            filing.status = "submitted"
        elif op == "payload":
            filing = _existing(self.returns, key)
            _require(filing.serial)
            return {key: filing.payload}
        elif op == "sign":
            filing = _existing(self.returns, key, "submitted")
            sender = self.senders[filing.sender]
            _require(actor == sender.officer, "denied")
            self._call(
                command,
                "charter",
                "sign",
                key,
                Ref=ref,
                Actor=actor,
                Site=sender.unit,
                Key="filing",
                Kind="report",
                Amount=len(self._included(key)),
            )
            filing.status = "signed"
        elif op == "send":
            filing = _existing(self.returns, key, "signed")
            self._call(
                command,
                "bureau",
                "receive",
                key,
                Ref=filing.sender,
                Amount=filing.serial,
                Version=filing.protocol,
                SKU=filing.payload,
            )
            filing.status = "pending"
        elif op == "poll":
            filing = _existing(self.returns, key, "pending")
            status, reason = self._call(command, "bureau", "status", key)[key].split(
                ":"
            )
            _require(status != "pending", "waiting")
            if status == "accepted" and filing.parent != "-":
                self.returns[filing.parent].status = "superseded"
            filing.status, filing.reason = status, reason
        elif op == "filing":
            r = _existing(self.returns, key)
            base = _row(r.sender, r.period, r.preparer, r.parent, r.status)
            if command.get("Version") == 1:
                return {key: base}
            return {key: _row(base, r.protocol, r.serial, r.reason)}
        elif op == "effective":
            _existing(self.senders, key)
            for rid, r in self.returns.items():
                if r.sender == key and r.period == day and r.status == "accepted":
                    return {key: _row(rid, r.serial, r.protocol)}
            raise _Refused("missing")
        elif op == "delta":
            filing = _existing(self.returns, key, "accepted", "superseded")
            _require(filing.parent != "-")
            old, new = self._schedule(filing.parent), self._schedule(key)
            changes = {}
            for kind in old.keys() | new.keys():
                _, a, b = new.get(kind, (0, 0, 0))
                _, x, y = old.get(kind, (0, 0, 0))
                changes[kind] = _row(a - x, b - y)
            return changes
        elif op == "chain":
            filing = _existing(self.returns, key)
            return {
                rid: _row(r.parent, r.serial, r.status)
                for rid, r in self.returns.items()
                if r.sender == filing.sender
                and r.period == filing.period
                and r.status != "void"
            }
        else:
            raise _Refused("unknown")

    def _hold_count(self, key):
        return sum(
            h.document == key and h.status == "active" for h in self.holds.values()
        )

    def _fetch(self, command, doc):
        payload = self._call(command, "filing", "payload", doc.filing)[doc.filing]
        header, *segments = payload.split(";")
        fields = header.split(",")
        _require(len(fields) == 6, "corrupt")
        protocol, sender, _, period, _, count = fields
        _require(
            (protocol, sender, period)
            == (str(doc.protocol), doc.sender, str(doc.period)),
            "corrupt",
        )
        _require(segments and count == str(len(segments)), "corrupt")
        doc.payload = payload
        doc.until = self.today + self.vaults[doc.vault].retention
        doc.status = "stored"

    def _disclosure(self, command):
        op = command.get("Op")
        key = command.get("ID", "")
        ref = command.get("Ref", "")
        actor = command.get("Actor", "")
        day = command.get("Day", 0)
        if op == "advance":
            _require(day > self.today, "stale")
            _require(day <= 365000, "invalid")
            self.today = day
        elif op == "collection":
            _new(self.vaults, key)
            _require(1 <= day <= 3650, "invalid")
            site = command["Site"]
            self._company(command, site)
            self.vaults[key] = _Vault(site, actor, day)
        elif op == "lock":
            _existing(self.vaults, key, "open").status = "locked"
        elif op == "unlock":
            _existing(self.vaults, key, "locked").status = "open"
        elif op == "capture":
            _new(self.documents, key)
            _existing(self.vaults, ref, "open")
            filing = command["Key"]
            _require(
                all(d.filing != filing for d in self.documents.values()), "duplicate"
            )
            row = self._call(command, "filing", "filing", filing)[filing]
            sender, period, _, _, status, protocol, _, _ = row.split(":")
            _require(status in ("accepted", "superseded"), "waiting")
            self.documents[key] = _Document(
                ref, filing, sender, int(period), int(protocol)
            )
        elif op == "fetch":
            self._fetch(command, _existing(self.documents, key, "indexed"))
        elif op == "document":
            d = _existing(self.documents, key)
            return {
                key: _row(
                    d.vault,
                    d.filing,
                    d.sender,
                    d.period,
                    d.protocol,
                    d.status,
                    d.until,
                    self._hold_count(key),
                )
            }
        elif op == "hold":
            _new(self.holds, key)
            doc = _existing(self.documents, ref, "stored")
            _require(actor != self.vaults[doc.vault].custodian, "separation")
            self.holds[key] = _Hold(ref, actor)
        elif op == "release":
            hold = _existing(self.holds, key, "active")
            _require(actor == hold.holder, "denied")
            hold.status = "released"
        elif op == "restriction":
            hold = _existing(self.holds, key)
            return {key: _row(hold.document, hold.holder, hold.status)}
        elif op == "extend":
            doc = _existing(self.documents, key, "stored")
            _require(1 <= day <= 365000, "invalid")
            _require(day > doc.until, "stale")
            doc.until = day
        elif op == "request":
            _new(self.requests, key)
            doc = _existing(self.documents, ref, "stored")
            vault = _existing(self.vaults, doc.vault, "open")
            _require(actor != vault.custodian, "separation")
            kind, views = command.get("Kind", ""), command.get("Units", 0)
            _require(kind in ("full", "summary"), "invalid")
            _require(
                self.today <= day <= min(365000, doc.until) and 1 <= views <= 10,
                "invalid",
            )
            self.requests[key] = _Request(ref, actor, kind, day, views)
        elif op in ("review", "reject", "sign", "revoke", "expire"):
            request = _existing(self.requests, key)
            vault = self.vaults[self.documents[request.document].vault]
            if op == "expire":
                _require(request.status in ("requested", "reviewed", "active"))
                _require(self.today > request.expiry, "early")
                request.status = "expired"
            elif op == "sign":
                _require(request.status == "reviewed")
                _require(self.today <= request.expiry, "expired")
                _require(
                    actor not in (request.recipient, vault.custodian), "separation"
                )
                self._call(
                    command,
                    "charter",
                    "sign",
                    key,
                    Actor=actor,
                    Ref=ref,
                    Site=vault.unit,
                    Key="disclosure",
                    Kind="audit",
                    Amount=request.views,
                )
                request.status = "active"
            else:
                _require(
                    request.status == ("active" if op == "revoke" else "requested")
                )
                _require(actor == vault.custodian, "denied")
                if op == "review":
                    _require(self.today <= request.expiry, "expired")
                request.status = {
                    "review": "reviewed",
                    "reject": "rejected",
                    "revoke": "revoked",
                }[op]
        elif op == "access":
            r = _existing(self.requests, key)
            return {
                key: _row(
                    r.document, r.recipient, r.kind, r.expiry, r.views, r.used, r.status
                )
            }
        elif op == "view":
            _new(self.tickets, key)
            request = _existing(self.requests, ref, "active")
            _require(actor == request.recipient, "denied")
            _require(self.today <= request.expiry, "expired")
            request.used += 1
            if request.used == request.views:
                request.status = "spent"
            self.tickets[key] = _Ticket(ref, self.today)
        elif op == "read":
            ticket = _existing(self.tickets, key)
            request = self.requests[ticket.request]
            _require(actor == request.recipient, "denied")
            _require(self.today == ticket.day, "expired")
            _require(request.status in ("active", "spent"))
            payload = self.documents[request.document].payload
            if request.kind == "full":
                return {key: payload}
            entries = []
            for segment in payload.split(";")[1:]:
                kind, _, a, b, *_ = segment.split(",")
                entries.append((kind, int(a), int(b)))
            return {kind: _row(*values) for kind, values in _totals(entries).items()}
        elif op == "audit":
            _existing(self.documents, key)
            rows = {}
            for tid, ticket in self.tickets.items():
                request = self.requests[ticket.request]
                if request.document == key:
                    rows[tid] = _row(
                        ticket.request, request.recipient, request.kind, ticket.day
                    )
            return rows
        elif op == "nominate":
            doc = _existing(self.documents, key, "stored")
            _require(actor == self.vaults[doc.vault].custodian, "denied")
            _require(self.today > doc.until, "early")
            _require(not self._hold_count(key), "held")
            _require(
                not any(
                    r.document == key
                    and r.status in ("requested", "reviewed", "active")
                    for r in self.requests.values()
                ),
                "pending",
            )
            doc.status = "retiring"
        elif op in ("rescue", "erase"):
            doc = _existing(self.documents, key, "retiring")
            _require(actor != self.vaults[doc.vault].custodian, "separation")
            if op == "rescue":
                doc.status = "stored"
            else:
                doc.payload = ""
                doc.status = "erased"
        elif op == "inventory":
            vault = _existing(self.vaults, key)
            docs = [d for d in self.documents.values() if d.vault == key]
            stored = sum(bool(d.payload) for d in docs)
            erased = sum(d.status == "erased" for d in docs)
            return {
                key: _row(
                    vault.unit,
                    vault.custodian,
                    vault.retention,
                    vault.status,
                    stored,
                    erased,
                )
            }
        else:
            raise _Refused("unknown")
