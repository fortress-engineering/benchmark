"""Independent in-memory review of charter, treasury and switchboard commands.

A command validates and completes any peer work before changing local records.
The peer finishes its own transaction even if its reply is subsequently lost.
Storage envelopes and process cuts belong to the replay driver.
"""

from collections import Counter, defaultdict
from dataclasses import dataclass, fields


class Refused(Exception):
    """Stop a command before its first local write."""


def require(condition, code="conflict"):
    if not condition:
        raise Refused(code)


def lookup(table, key):
    require(key in table, "missing")
    return table[key]


def fresh(table, key):
    require(key not in table, "duplicate")


def positive(value):
    require(1 <= value <= 1_000_000, "invalid")


def row(*values):
    return ":".join("-" if value == "" else str(value) for value in values)


@dataclass(frozen=True)
class Request:
    Service: str = ""
    Op: str = ""
    ID: str = ""
    Ref: str = ""
    Key: str = ""
    Site: str = ""
    Actor: str = ""
    Kind: str = ""
    Units: int = 0
    Amount: int = 0
    Tax: int = 0
    Day: int = 0
    Fault: str = ""


@dataclass
class Company:
    owner: str
    currency: str
    status: str = "active"


@dataclass
class Unit:
    company: str
    supervisor: str
    ceiling: int
    status: str = "active"


@dataclass
class Grant:
    unit: str
    holder: str
    role: str
    budget: int
    expiry: int
    status: str = "active"
    spent: int = 0


@dataclass
class ExtendedGrant(Grant):
    parent: str = ""
    limit: int = 0
    count: int = 0


@dataclass(frozen=True)
class Receipt:
    mandate: str
    unit: str
    holder: str
    role: str
    amount: int
    day: int


@dataclass
class Pocket:
    unit: str
    company: str
    channel: str
    status: str = "open"
    cash: int = 0
    reserved: int = 0
    incoming: int = 0
    blocked: int = 0

    @property
    def available(self):
        return self.cash - self.reserved - self.blocked


@dataclass
class Facility:
    source: str
    target: str
    limit: int
    rate: int
    status: str = "active"
    exposure: int = 0
    tolls: int = 0


@dataclass
class Wire:
    route: str
    principal: int
    toll: int
    expiry: int
    maker: str
    mandate: str = ""
    approver: str = ""
    status: str = "draft"


@dataclass
class Clearing:
    payload: tuple[str, str, str, int, int]
    status: str

    def render(self):
        return row(*self.payload, self.status)


def change_status(record, expected, replacement):
    require(record.status == expected)
    record.status = replacement


class Review:
    def __init__(self):
        self.days = {"charter": 1, "treasury": 1}
        self.generation = 1
        self.companies: dict[str, Company] = {}
        self.units: dict[str, Unit] = {}
        self.mandates: dict[str, Grant] = {}
        self.receipts: dict[tuple[str, str], Receipt] = {}

        self.pockets: dict[str, Pocket] = {}
        self.deposits: dict[str, tuple[str, int]] = {}
        self.facilities: dict[str, Facility] = {}
        self.wires: dict[str, Wire] = {}

        self.embargoes: set[str] = set()
        self.clearing: dict[str, Clearing] = {}

    def execute(self, command: dict, origin=""):
        q = Request(
            **{f.name: command[f.name] for f in fields(Request) if f.name in command}
        )
        try:
            if q.Op == "advance" and q.Service in self.days:
                require(q.Day > self.days[q.Service], "stale")
                require(q.Day <= 365000, "invalid")
                self.days[q.Service] = q.Day
                rows = None
            elif q.Service == "charter":
                rows = self._charter(q, origin)
            elif q.Service == "treasury":
                rows = self._treasury(q)
            elif q.Service == "switchboard":
                rows = self._switchboard(q, origin)
            else:
                raise Refused("unknown")
        except Refused as error:
            return {"Code": str(error), "Rows": None}
        return {"Code": "ok", "Rows": rows}

    def _call(self, q, service, op, *, handled=(), **payload):
        if q.Fault == "offline":
            raise Refused("deferred")
        reply = self.execute(dict(Service=service, Op=op, **payload), origin=q.Service)
        if q.Fault == "lost":
            raise Refused("deferred")
        code = reply["Code"]
        require(code == "ok" or code in handled, code)
        return code, reply["Rows"]

    def _active_unit(self, key):
        unit = lookup(self.units, key)
        require(unit.status == "active")
        company = self.companies[unit.company]
        require(company.status == "active")
        return unit, company.owner

    def _charter(self, q, origin):
        op, key = q.Op, q.ID
        today = self.days["charter"]
        if op == "company":
            fresh(self.companies, key)
            self.companies[key] = Company(q.Actor, q.Kind)
        elif op == "branch":
            fresh(self.units, key)
            company = lookup(self.companies, q.Ref)
            require(company.status == "active")
            require(q.Actor != company.owner, "separation")
            positive(q.Amount)
            self.units[key] = Unit(q.Ref, q.Actor, q.Amount)
        elif op in ("freeze", "thaw", "firm"):
            company = lookup(self.companies, key)
            if op == "firm":
                return {key: row(company.owner, company.currency, company.status)}
            if op == "freeze":
                change_status(company, "active", "frozen")
            else:
                change_status(company, "frozen", "active")
        elif op in ("halt", "resume", "unit", "cap", "usage"):
            unit = lookup(self.units, key)
            if op == "unit":
                return {
                    key: row(unit.company, unit.supervisor, unit.ceiling, unit.status)
                }
            if op == "usage":
                entries = [r for r in self.receipts.values() if r.unit == key]
                return {
                    key: row(
                        len({r.holder for r in entries}),
                        sum(r.amount for r in entries),
                        len(entries),
                    )
                }
            if op == "halt":
                change_status(unit, "active", "halted")
            elif op == "resume":
                change_status(unit, "halted", "active")
            else:
                require(unit.status == "active")
                positive(q.Amount)
                unit.ceiling = q.Amount
        elif op == "appoint":
            unit, owner = self._active_unit(key)
            require(q.Actor not in (owner, unit.supervisor), "separation")
            unit.supervisor = q.Actor
        elif op == "generation":
            return {"schema": row(self.generation, today)}
        elif op == "upgrade":
            require(self.generation == 1)
            counts = Counter(r.mandate for r in self.receipts.values())
            self.mandates = {
                name: ExtendedGrant(**vars(grant), count=counts[name])
                for name, grant in self.mandates.items()
            }
            self.generation = 2
        elif op == "grant":
            fresh(self.mandates, key)
            unit, owner = self._active_unit(q.Ref)
            require(q.Key == unit.supervisor, "denied")
            require(q.Actor not in (q.Key, owner), "separation")
            require(
                q.Kind
                in (
                    "release",
                    "receive",
                    "inspect",
                    "procure",
                    "report",
                    "employ",
                    "ship",
                    "refund",
                    "audit",
                ),
                "invalid",
            )
            positive(q.Amount)
            require(today <= q.Day <= 365000, "invalid")
            schema = Grant if self.generation == 1 else ExtendedGrant
            self.mandates[key] = schema(q.Ref, q.Actor, q.Kind, q.Amount, q.Day)
        elif op == "sponsor":
            require(self.generation == 2, "upgrade")
            fresh(self.mandates, key)
            root = lookup(self.mandates, q.Ref)
            require(root.status == "active" and not root.parent)
            require(root.expiry >= today, "expired")
            unit, owner = self._active_unit(root.unit)
            require(q.Key == root.holder, "denied")
            require(q.Actor not in (q.Key, owner, unit.supervisor), "separation")
            positive(q.Amount)
            require(today <= q.Day <= root.expiry and 1 <= q.Units <= 1000, "invalid")
            self.mandates[key] = ExtendedGrant(
                root.unit,
                q.Actor,
                root.role,
                q.Amount,
                q.Day,
                parent=q.Ref,
                limit=q.Units,
            )
        elif op in ("revoke", "permit", "terms", "audit"):
            if op == "terms":
                require(self.generation == 2, "upgrade")
            grant = lookup(self.mandates, key)
            if op == "permit":
                return {
                    key: row(
                        grant.unit,
                        grant.holder,
                        grant.role,
                        grant.budget,
                        grant.expiry,
                        grant.status,
                        grant.spent,
                    )
                }
            if op == "terms":
                return {
                    key: row(
                        grant.parent,
                        grant.limit,
                        grant.count,
                        grant.budget - grant.spent,
                    )
                }
            if op == "audit":
                charged = {key}
                if self.generation == 2:
                    charged.update(
                        k for k, g in self.mandates.items() if g.parent == key
                    )
                return {
                    consumer + "/" + request: row(r.mandate, r.amount, r.day)
                    for (consumer, request), r in self.receipts.items()
                    if r.mandate in charged
                }
            require(grant.status == "active")
            unit = self.units[grant.unit]
            require(
                q.Actor in (unit.supervisor, self.companies[unit.company].owner),
                "denied",
            )
            grant.status = "revoked"
        elif op == "receipt":
            r = lookup(self.receipts, (q.Key, key))
            return {key: row(r.mandate, r.unit, r.holder, r.role, r.amount, r.day)}
        elif op == "sign":
            require(origin and origin == q.Key, "forbidden")
            self._sign(q, today)
        else:
            raise Refused("unknown")

    def _sign(self, q, today):
        key = (q.Key, q.ID)
        previous = self.receipts.get(key)
        signature = Receipt(
            q.Ref,
            q.Site,
            q.Actor,
            q.Kind,
            q.Amount,
            previous.day if previous else today,
        )
        if previous:
            require(previous == signature, "disputed")
            return
        grant = lookup(self.mandates, q.Ref)
        require(
            (grant.unit, grant.holder, grant.role) == (q.Site, q.Actor, q.Kind),
            "denied",
        )
        charged = [grant]
        if self.generation == 2 and grant.parent:
            charged.append(self.mandates[grant.parent])
        require(all(g.status == "active" for g in charged))
        require(today <= grant.expiry, "expired")
        unit, owner = self._active_unit(q.Site)
        require(q.Actor not in (unit.supervisor, owner), "separation")
        positive(q.Amount)
        require(q.Amount <= unit.ceiling, "ceiling")
        if self.generation == 2 and grant.limit:
            require(grant.count < grant.limit, "quota")
        require(all(g.spent + q.Amount <= g.budget for g in charged), "budget")
        for g in charged:
            g.spent += q.Amount
            if self.generation == 2:
                g.count += 1
        self.receipts[key] = signature

    def _treasury(self, q):
        op, key = q.Op, q.ID
        if op == "pocket":
            fresh(self.pockets, key)
            _, rows = self._call(q, "charter", "unit", ID=q.Ref)
            company, _, _, status = rows[q.Ref].split(":")
            require(status == "active")
            self.pockets[key] = Pocket(q.Ref, company, q.Kind)
        elif op == "deposit":
            fresh(self.deposits, key)
            pocket = lookup(self.pockets, q.Ref)
            require(pocket.status == "open")
            positive(q.Amount)
            self.deposits[key] = (q.Ref, q.Amount)
            pocket.cash += q.Amount
        elif op in ("suspend", "reopen", "position"):
            pocket = lookup(self.pockets, key)
            if op == "position":
                return {
                    key: row(
                        pocket.unit,
                        pocket.company,
                        pocket.channel,
                        pocket.status,
                        pocket.cash,
                        pocket.reserved,
                        pocket.incoming,
                        pocket.blocked,
                        pocket.available,
                    )
                }
            if op == "suspend":
                change_status(pocket, "open", "suspended")
            else:
                change_status(pocket, "suspended", "open")
        elif op == "balance":
            balances = defaultdict(lambda: [0, 0, 0, 0])
            for p in self.pockets.values():
                totals = balances[p.company]
                totals[0] += p.cash
                totals[1] += p.reserved
                totals[2] += p.incoming
                totals[3] += p.blocked
            return {company: row(*totals) for company, totals in balances.items()}
        elif op == "corridor":
            fresh(self.facilities, key)
            src = lookup(self.pockets, q.Ref)
            dst = lookup(self.pockets, q.Key)
            require(src.company != dst.company, "domestic")
            require(src.channel == dst.channel, "mismatch")
            require(
                not any(
                    f.source == q.Ref and f.target == q.Key
                    for f in self.facilities.values()
                ),
                "duplicate",
            )
            positive(q.Amount)
            require(0 <= q.Tax <= 10000, "invalid")
            self.facilities[key] = Facility(q.Ref, q.Key, q.Amount, q.Tax)
        elif op in ("route", "amend", "stop", "start"):
            f = lookup(self.facilities, key)
            if op == "route":
                return {
                    key: row(
                        f.source,
                        f.target,
                        f.limit,
                        f.rate,
                        f.status,
                        f.exposure,
                        f.tolls,
                    )
                }
            if op == "amend":
                positive(q.Amount)
                require(0 <= q.Tax <= 10000, "invalid")
                require(q.Amount >= f.exposure, "exposure")
                f.limit, f.rate = q.Amount, q.Tax
            elif op == "stop":
                change_status(f, "active", "stopped")
            else:
                change_status(f, "stopped", "active")
        elif op == "draft":
            fresh(self.wires, key)
            f = lookup(self.facilities, q.Ref)
            require(f.status == "active")
            positive(q.Amount)
            require(self.days["treasury"] <= q.Day <= 365000, "invalid")
            whole, fraction = divmod(q.Amount * f.rate, 10000)
            toll = whole + int(fraction >= 5000)
            self.wires[key] = Wire(q.Ref, q.Amount, toll, q.Day, q.Actor)
        else:
            return self._wire(q)

    def _wire(self, q):
        op, key = q.Op, q.ID
        allowed = {
            "reserve": ("draft",),
            "approve": ("held",),
            "cancel": ("draft", "held", "ready"),
            "submit": ("ready",),
            "transmit": ("pending",),
            "locate": ("pending",),
            "settle": ("sent",),
            "accept": ("posted",),
            "dispute": ("posted",),
            "uphold": ("contested",),
            "recall": ("contested",),
            "compensate": ("recalling",),
        }
        require(op in allowed or op in ("wire", "reconcile"), "unknown")
        w = lookup(self.wires, key)
        if op == "wire":
            return {
                key: row(
                    w.route,
                    w.principal,
                    w.toll,
                    w.expiry,
                    w.maker,
                    w.mandate,
                    w.approver,
                    w.status,
                )
            }
        f = self.facilities[w.route]
        src, dst = self.pockets[f.source], self.pockets[f.target]
        total = w.principal + w.toll
        payment = dict(
            ID=key,
            Ref=f.source,
            Key=f.target,
            Kind=src.channel,
            Amount=w.principal,
            Tax=w.toll,
        )
        if op == "reconcile":
            return self._reconcile(q, w.status, payment)
        require(w.status in allowed[op])

        def release_hold():
            src.reserved -= total
            dst.incoming -= w.principal
            f.exposure -= w.principal

        if op == "reserve":
            require(self.days["treasury"] <= w.expiry, "expired")
            require(f.status == "active" and src.status == dst.status == "open")
            require(q.Actor != w.maker, "separation")
            require(total <= src.available, "funds")
            require(f.exposure + w.principal <= f.limit, "limit")
            src.reserved += total
            dst.incoming += w.principal
            f.exposure += w.principal
            w.mandate, w.approver = q.Key, q.Actor
            w.status = "held"
        elif op == "approve":
            self._call(
                q,
                "charter",
                "sign",
                ID=key,
                Ref=w.mandate,
                Site=src.unit,
                Actor=w.approver,
                Key="treasury",
                Kind="release",
                Amount=w.principal,
            )
            w.status = "ready"
        elif op == "cancel":
            if w.status != "draft":
                release_hold()
            w.status = "cancelled"
        elif op == "submit":
            w.status = "pending"
        elif op in ("transmit", "locate"):
            request = "commit" if op == "transmit" else "find"
            code, _ = self._call(
                q, "switchboard", request, handled=("rejected",), **payment
            )
            if code == "rejected":
                release_hold()
                w.status = "rejected"
            else:
                w.status = "sent"
        elif op == "settle":
            release_hold()
            src.cash -= total
            dst.cash += w.principal
            dst.blocked += w.principal
            f.tolls += w.toll
            w.status = "posted"
        elif op in ("accept", "dispute"):
            require(q.Actor not in (w.maker, w.approver), "separation")
            if op == "dispute":
                w.status = "contested"
            else:
                self._call(
                    q,
                    "charter",
                    "sign",
                    ID="a/" + key,
                    Ref=q.Key,
                    Site=dst.unit,
                    Actor=q.Actor,
                    Key="treasury",
                    Kind="receive",
                    Amount=w.principal,
                )
                dst.blocked -= w.principal
                w.status = "final"
        elif op == "uphold":
            w.status = "posted"
        elif op == "recall":
            w.status = "recalling"
        elif op == "compensate":
            self._call(q, "switchboard", "reverse", **payment)
            dst.blocked -= w.principal
            dst.cash -= w.principal
            src.cash += w.principal
            w.status = "reversed"

    def _reconcile(self, q, local, payment):
        code, rows = self._call(
            q, "switchboard", "record", handled=("missing",), ID=q.ID
        )
        if code == "missing":
            peer = "absent"
        else:
            details, peer = rows[q.ID].rsplit(":", 1)
            expected = row(
                payment["Ref"],
                payment["Key"],
                payment["Kind"],
                payment["Amount"],
                payment["Tax"],
            )
            require(details == expected, "mismatch")
        compatible = {
            "absent": ("draft", "held", "ready", "cancelled", "pending"),
            "rejected": ("pending", "rejected"),
            "committed": (
                "pending",
                "sent",
                "posted",
                "final",
                "contested",
                "recalling",
            ),
            "reversed": ("recalling", "reversed"),
        }
        require(local in compatible.get(peer, ()), "mismatch")
        return {q.ID: peer}

    def _switchboard(self, q, origin):
        op, key = q.Op, q.ID
        if op == "statement":
            return {k: v.render() for k, v in self.clearing.items()}
        if op == "record":
            return {key: lookup(self.clearing, key).render()}
        if op in ("embargo", "lift"):
            require((key in self.embargoes) == (op == "lift"))
            if op == "embargo":
                self.embargoes.add(key)
            else:
                self.embargoes.remove(key)
            return
        require(op in ("commit", "find", "reverse"), "unknown")
        require(origin == "treasury", "forbidden")
        payload = (q.Ref, q.Key, q.Kind, q.Amount, q.Tax)
        entry = self.clearing.get(key)
        if entry is None:
            require(op == "commit", "missing" if op == "reverse" else "unmatched")
            state = "rejected" if q.Kind in self.embargoes else "committed"
            # This refusal is itself a permanent clearing decision.
            self.clearing[key] = Clearing(payload, state)
            if state == "rejected":
                raise Refused("rejected")
            return
        require(entry.payload == payload, "disputed")
        if op == "reverse":
            require(entry.status != "rejected")
            entry.status = "reversed"
        else:
            require(entry.status != "rejected", "rejected")
            require(entry.status == "committed")

    def check(self):
        """Rebuild obligations from history independently of the running balances."""
        charges = Counter()
        uses = Counter()
        for receipt in self.receipts.values():
            name = receipt.mandate
            while name:
                grant = self.mandates[name]
                assert grant.unit == receipt.unit and grant.role == receipt.role
                assert receipt.day <= grant.expiry
                charges[name] += receipt.amount
                uses[name] += 1
                name = getattr(grant, "parent", "")
        for name, g in self.mandates.items():
            assert charges[name] == g.spent <= g.budget, name
            assert isinstance(g, ExtendedGrant) == (self.generation == 2)
            if self.generation == 2:
                assert uses[name] == g.count and (not g.limit or g.count <= g.limit), (
                    name
                )

        cash, reserved, incoming, blocked = Counter(), Counter(), Counter(), Counter()
        exposure, tolls = Counter(), Counter()
        for pocket, amount in self.deposits.values():
            cash[pocket] += amount
        for w in self.wires.values():
            f = self.facilities[w.route]
            if w.status in ("held", "ready", "pending", "sent"):
                reserved[f.source] += w.toll + w.principal
                incoming[f.target] += w.principal
                exposure[w.route] += w.principal
            if w.status in ("posted", "contested", "recalling"):
                blocked[f.target] += w.principal
            if w.status in ("posted", "contested", "recalling", "final", "reversed"):
                cash[f.source] -= w.toll
                tolls[w.route] += w.toll
                if w.status != "reversed":
                    cash[f.source] -= w.principal
                    cash[f.target] += w.principal
        for name, f in self.facilities.items():
            assert exposure[name] == f.exposure <= f.limit and tolls[name] == f.tolls, (
                name
            )
        for name, p in self.pockets.items():
            assert p.available >= 0, name
            assert (p.cash, p.reserved, p.incoming, p.blocked) == (
                cash[name],
                reserved[name],
                incoming[name],
                blocked[name],
            ), name
        assert sum(p.cash for p in self.pockets.values()) + sum(
            f.tolls for f in self.facilities.values()
        ) == sum(amount for _, amount in self.deposits.values())
