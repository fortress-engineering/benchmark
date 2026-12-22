"""Independent in-memory review of the factor and control contracts.

Each operation validates before writing. The peer owns its commits, including
signatures whose acknowledgement is lost. The enclosing driver owns host cuts.
"""

from dataclasses import dataclass, field


class _Refusal(Exception):
    pass


def _require(condition, code="conflict"):
    if not condition:
        raise _Refusal(code)


def _existing(records, key):
    _require(key in records, "missing")
    return records[key]


def _new(records, key):
    _require(key not in records, "duplicate")


def _row(*values):
    return ":".join(str(value) for value in values)


@dataclass
class _Facility:
    unit: str
    company: str
    underwriter: str
    limit: int
    margin: int
    fee: int
    state: str = "available"


@dataclass
class _Debtor:
    facility: str
    buyer: str
    cap: int


@dataclass(frozen=True)
class _Recovery:
    loan: str
    day: int
    wire: str
    cash: int
    fee: int
    principal: int
    surplus: int


@dataclass
class _Loan:
    debtor: str
    invoice: str
    requester: str
    base: int
    initial: int
    due: int
    margin: int
    rate: int
    maximum: int
    state: str = "proposed"
    principal: int = 0
    wire: str = "-"
    start: int = 0
    loss: int = 0
    receipts: list[_Recovery] = field(default_factory=list)

    def projection(self, version):
        fields = (
            self.debtor,
            self.invoice,
            self.requester,
            self.base,
            self.initial,
            self.due,
            self.margin,
            self.rate,
            self.maximum,
            self.state,
        )
        return (
            _row(*fields)
            if version == 1
            else _row(*fields, self.principal, self.wire, self.start)
        )

    def committed(self):
        if self.state in ("approved", "live", "overdue", "disputed"):
            return self.principal - sum(r.principal for r in self.receipts)
        return 0

    def balance(self, day):
        """Replay intervals of constant principal. No accrual cursor is mutated."""
        principal = self.principal
        previous = self.start
        observed = self.initial
        charges = fees_paid = surplus = cash = 0
        for receipt in self.receipts:
            charges += self.charge(principal, receipt.day - previous)
            previous = receipt.day
            if receipt.wire == "-":
                observed += receipt.cash
            cash += receipt.cash
            fees_paid += receipt.fee
            principal -= receipt.principal
            surplus += receipt.surplus
        assert cash == self.principal - principal + fees_paid + surplus
        assert principal >= 0 and charges >= fees_paid
        if self.state == "writtenoff":
            return 0, 0, observed, surplus, self.loss
        if self.state in ("repaid", "released"):
            assert principal == 0 and charges == fees_paid
        else:
            charges += self.charge(principal, day - previous)
        return principal, charges - fees_paid, observed, surplus, 0

    def charge(self, principal, days):
        cents, fraction = divmod(principal * self.rate, 10_000)
        return days * (cents + int(fraction >= 5_000))


@dataclass
class _Proof:
    statement: str
    kind: str
    key: str
    amount: int
    state: str = "accepted"
    reviewer: str = "-"


@dataclass
class _Statement:
    period: int
    facility: str
    principal: int
    maker: str
    reconciler: str
    state: str = "unmatched"
    items: list[_Proof] = field(default_factory=list)
    investigators: set[str] = field(default_factory=set)

    def totals(self):
        amounts = [item.amount for item in self.items if item.state == "accepted"]
        return len(amounts), sum(amounts)

    def evaluation(self):
        count, applied = self.totals()
        if not count:
            return "unmatched"
        return "matched" if count == 1 and applied == self.principal else "flagged"


@dataclass
class _Case:
    statement: str
    investigator: str
    deadline: int
    state: str = "open"


@dataclass
class _Close:
    period: int
    preparer: str
    count: int
    tickets: int
    gross: int
    state: str = "proposed"


class Review:
    def __init__(self, peer):
        self.peer = peer
        self.today = {"factor": 1, "control": 1}
        self.lines = {}
        self.debtors = {}
        self.loans = {}
        self.recoveries = {}
        self.wires = set()
        self.period = 1
        self.pending = "-"
        self.statements = {}
        self.proofs = {}
        self.uses = set()
        self.cases = {}
        self.tickets = {}
        self.closes = {}

    def execute(self, command: dict):
        service = command["Service"]
        try:
            _require(service in self.today, "unknown")
            if command.get("Op") == "advance":
                day = command.get("Day", 0)
                _require(day > self.today[service], "stale")
                _require(day <= 365_000, "invalid")
                self.today[service] = day
                rows = None
            elif service == "factor":
                rows = self._factor(command)
            else:
                rows = self._control(command)
            return {"Code": "ok", "Rows": rows}
        except _Refusal as exc:
            return {"Code": exc.args[0], "Rows": None}

    def _call(self, source, service, op, identifier, **fields):
        fault = source.get("Fault")
        _require(fault != "offline", "deferred")
        request = dict(Service=service, Op=op, ID=identifier, **fields)
        if service == "factor":
            response = self.execute(request)
        else:
            response = self.peer(request, source["Service"])
        code = response["Code"]
        _require(fault != "lost" and code not in ("offline", "lost"), "deferred")
        _require(code == "ok", code)
        if op != "sign":
            return response["Rows"][identifier].split(":")

    def _sign(self, c, site, role, amount):
        self._call(
            c,
            "charter",
            "sign",
            c["ID"],
            Ref=c["Ref"],
            Actor=c["Actor"],
            Site=site,
            Key=c["Service"],
            Kind=role,
            Amount=amount,
        )

    def _committed(self, facility, debtor=None):
        return sum(
            loan.committed()
            for loan in self.loans.values()
            if self.debtors[loan.debtor].facility == facility
            and (debtor is None or loan.debtor == debtor)
        )

    def _factor(self, c):
        op, identifier = c.get("Op"), c.get("ID")
        if op in (
            "line",
            "freeze",
            "thaw",
            "revise",
            "cap",
            "adjust",
            "facility",
            "debtor",
            "portfolio",
        ):
            return self._facilities(c)
        if op == "application":
            return self._apply(c)
        if op in ("collect", "recourse"):
            return self._recover(c)
        if op == "recovery":
            r = _existing(self.recoveries, identifier)
            return {
                identifier: _row(
                    r.loan, r.day, r.wire, r.cash, r.fee, r.principal, r.surplus
                )
            }
        if op in (
            "decline",
            "withdraw",
            "approve",
            "fund",
            "loan",
            "age",
            "contest",
            "uphold",
            "writeoff",
            "release",
            "exposure",
        ):
            return self._loan(c)
        raise _Refusal("unknown")

    def _facilities(self, c):
        op, identifier, amount = c["Op"], c["ID"], c.get("Amount", 0)
        margin, fee = c.get("Units", 0), c.get("Tax", 0)
        if op == "line":
            _new(self.lines, identifier)
            _require(
                1 <= amount <= 1_000_000 and 1 <= margin <= 9000 and 0 <= fee <= 100,
                "invalid",
            )
            company, _, _, state = self._call(c, "charter", "unit", c["Site"])
            _require(state == "active")
            self.lines[identifier] = _Facility(
                c["Site"], company, c["Actor"], amount, margin, fee
            )
            return
        if op == "cap":
            _new(self.debtors, identifier)
            ref, buyer = c["Ref"], c["Key"]
            _require(_existing(self.lines, ref).state == "available")
            _require(
                all(
                    (d.facility, d.buyer) != (ref, buyer) for d in self.debtors.values()
                ),
                "duplicate",
            )
            _require(1 <= amount <= 1_000_000, "invalid")
            self.debtors[identifier] = _Debtor(ref, buyer, amount)
            return
        if op in ("adjust", "debtor"):
            d = _existing(self.debtors, identifier)
            held = self._committed(d.facility, identifier)
            if op == "debtor":
                return {identifier: _row(d.facility, d.buyer, d.cap, held)}
            _require(1 <= amount <= 1_000_000, "invalid")
            _require(amount >= held, "exposure")
            d.cap = amount
            return
        f = _existing(self.lines, identifier)
        if op == "facility":
            return {
                identifier: _row(
                    f.unit,
                    f.company,
                    f.underwriter,
                    f.limit,
                    f.margin,
                    f.fee,
                    f.state,
                    self._committed(identifier),
                )
            }
        if op == "portfolio":
            rows = {}
            for name, loan in self.loans.items():
                d = self.debtors[loan.debtor]
                if d.facility == identifier and loan.start:
                    principal, fee, _, _, loss = loan.balance(self.today["factor"])
                    rows[name] = _row(d.buyer, loan.state, principal, fee, loss)
            return rows
        _require(f.state == ("frozen" if op == "thaw" else "available"))
        if op == "revise":
            _require(
                1 <= amount <= 1_000_000 and 1 <= margin <= 9000 and 0 <= fee <= 100,
                "invalid",
            )
            _require(amount >= self._committed(identifier), "limit")
            f.limit, f.margin, f.fee = amount, margin, fee
        else:
            f.state = "frozen" if op == "freeze" else "available"

    def _apply(self, c):
        identifier, ref, key, actor = c["ID"], c["Ref"], c["Key"], c["Actor"]
        _new(self.loans, identifier)
        d = _existing(self.debtors, ref)
        f = self.lines[d.facility]
        _require(f.state == "available")
        _require(
            all(
                loan.invoice != key or loan.state in ("withdrawn", "declined")
                for loan in self.loans.values()
            ),
            "duplicate",
        )
        _require(actor != f.underwriter, "separation")
        _, buyer, _, base, due, _, paid, _, state = self._call(
            c, "sales", "receivable", key
        )
        _require(buyer == d.buyer, "mismatch")
        outstanding = int(base) - int(paid)
        _require(state == "open" and outstanding > 0, "settled")
        _require(int(due) > self.today["factor"], "late")
        _require(outstanding <= 1_000_000, "invalid")
        maximum = outstanding * f.margin // 10_000
        _require(maximum > 0, "small")
        self.loans[identifier] = _Loan(
            ref, key, actor, int(base), int(paid), int(due), f.margin, f.fee, maximum
        )

    def _loan(self, c):
        identifier, op, actor = c["ID"], c["Op"], c.get("Actor")
        loan = _existing(self.loans, identifier)
        d = self.debtors[loan.debtor]
        f = self.lines[d.facility]
        day = self.today["factor"]
        if op == "loan":
            return {identifier: loan.projection(c.get("Version"))}
        if op == "exposure":
            _require(loan.start)
            return {identifier: _row(*loan.balance(day))}
        if op == "withdraw":
            _require(loan.state in ("proposed", "approved"))
            _require(actor == loan.requester, "denied")
            loan.state = "withdrawn"
        elif op in ("approve", "decline"):
            _require(loan.state == "proposed")
            _require(actor == f.underwriter, "denied")
            if op == "decline":
                loan.state = "declined"
                return
            _require(f.state == "available")
            _require(day < loan.due, "late")
            amount = c.get("Amount", 0)
            _require(1 <= amount <= loan.maximum, "invalid")
            _require(self._committed(d.facility) + amount <= f.limit, "limit")
            _require(
                self._committed(d.facility, loan.debtor) + amount <= d.cap, "exposure"
            )
            self._sign(c, f.unit, "release", amount)
            loan.state, loan.principal = "approved", amount
        elif op == "fund":
            _require(loan.state == "approved")
            wire = c["Ref"]
            _new(self.wires, wire)
            _, principal, _, _, _, _, _, state = self._call(c, "treasury", "wire", wire)
            _require(state == "final", "waiting")
            _require(int(principal) == loan.principal, "mismatch")
            self.wires.add(wire)
            loan.state, loan.start, loan.wire = "live", day, wire
        elif op == "age":
            _require(loan.state == "live")
            _require(day > loan.due, "early")
            loan.state = "overdue"
        elif op == "contest":
            _require(loan.state == "overdue")
            _require(actor == loan.requester, "denied")
            loan.state = "disputed"
        elif op == "uphold":
            _require(loan.state == "disputed")
            _require(actor == f.underwriter, "denied")
            loan.state = "overdue"
        elif op == "writeoff":
            _require(loan.state == "disputed")
            _require(actor not in (loan.requester, f.underwriter), "separation")
            _require(day > loan.due + 30, "early")
            principal, fee, *_ = loan.balance(day)
            loan.loss = principal + fee
            loan.state = "writtenoff"
        elif op == "release":
            _require(loan.state == "repaid")
            loan.state = "released"

    def _recover(self, c):
        identifier, ref = c["ID"], c["Ref"]
        _new(self.recoveries, identifier)
        loan = _existing(self.loans, ref)
        day = self.today["factor"]
        if c["Op"] == "collect":
            _require(loan.state in ("live", "overdue"))
            wire = "-"
            _, buyer, _, base, _, _, paid, _, _ = self._call(
                c, "sales", "receivable", loan.invoice
            )
            _require(
                int(base) == loan.base and buyer == self.debtors[loan.debtor].buyer,
                "mismatch",
            )
            principal, fee, observed, *_ = loan.balance(day)
            cash = int(paid) - observed
            _require(cash > 0, "unchanged")
        else:
            _require(loan.state == "overdue")
            wire = c["Key"]
            _new(self.wires, wire)
            _, amount, _, _, _, _, _, state = self._call(c, "treasury", "wire", wire)
            _require(state == "final", "waiting")
            cash = int(amount)
            principal, fee, *_ = loan.balance(day)
        surplus = max(0, cash - fee - principal)
        to_fee = min(fee, cash)
        to_principal = cash - to_fee - surplus
        assert 0 <= to_principal <= principal
        assert to_principal == 0 or to_fee == fee
        receipt = _Recovery(ref, day, wire, cash, to_fee, to_principal, surplus)
        self.recoveries[identifier] = receipt
        loan.receipts.append(receipt)
        if wire != "-":
            self.wires.add(wire)
        if cash >= principal + fee:
            loan.state = "repaid"

    def _control(self, c):
        op, identifier = c.get("Op"), c.get("ID")
        if op == "period":
            return {"current": _row(self.period, self.today["control"], self.pending)}
        if op == "queue":
            return {
                name: _row(
                    case.statement,
                    case.deadline,
                    max(0, self.today["control"] - case.deadline),
                )
                for name, case in self.cases.items()
                if case.state != "resolved"
            }
        if op == "import":
            _new(self.statements, identifier)
            _require(self.pending == "-", "pending")
            facility, principal, _, _, maker, _, _, state = self._call(
                c, "treasury", "wire", identifier
            )
            _require(state == "final", "waiting")
            self.statements[identifier] = _Statement(
                self.period, facility, int(principal), maker, c["Actor"]
            )
        elif op == "statement":
            s = _existing(self.statements, identifier)
            count, applied = s.totals()
            return {
                identifier: _row(
                    s.period,
                    s.facility,
                    s.principal,
                    s.maker,
                    s.reconciler,
                    s.state,
                    count,
                    applied,
                    applied - s.principal,
                )
            }
        elif op == "evidence":
            self._evidence(c)
        elif op == "proof":
            p = _existing(self.proofs, identifier)
            return {
                identifier: _row(
                    p.statement, p.kind, p.key, p.amount, p.state, p.reviewer
                )
            }
        elif op in ("open", "escalate", "reject", "resolve", "case"):
            return self._investigate(c)
        elif op == "action":
            p = _existing(self.proofs, identifier)
            _require(p.state == "rejected")
            s = self.statements[p.statement]
            _require(c["Actor"] not in (p.reviewer, s.reconciler), "separation")
            _new(self.tickets, c["Ref"])
            self.tickets[c["Ref"]] = (identifier, c["Actor"], self.period)
            p.state = "referred"
        elif op == "ticket":
            return {identifier: _row(*_existing(self.tickets, identifier))}
        elif op == "approve":
            s = _existing(self.statements, identifier)
            _require(s.state == "matched")
            actor = c["Actor"]
            _require(
                actor not in (s.maker, s.reconciler) and actor not in s.investigators,
                "separation",
            )
            _require(all(item.state != "rejected" for item in s.items), "remedy")
            assert s.totals() == (1, s.principal)
            s.state = "verified"
        elif op in ("propose", "abandon", "seal", "register", "history"):
            return self._close(c)
        else:
            raise _Refusal("unknown")

    def _evidence(self, c):
        identifier, ref, kind, key = c["ID"], c["Ref"], c["Kind"], c["Key"]
        _new(self.proofs, identifier)
        statement = _existing(self.statements, ref)
        _require(
            statement.state in ("unmatched", "matched", "flagged", "investigating")
        )
        _require(c["Actor"] == statement.reconciler, "denied")
        _require(kind in ("payroll", "duty", "advance", "recourse"), "invalid")
        _new(self.uses, (kind, key))
        if kind == "payroll":
            _, _, amount, state, wire = self._call(c, "payroll", "payment", key)
            _require(state == "paid", "waiting")
        elif kind == "duty":
            _, wire, amount, _ = self._call(c, "customs", "payment", key)
        elif kind == "advance":
            *_, amount, wire, _ = self._call(c, "factor", "loan", key)
            _require(wire != "-", "waiting")
        else:
            _, _, wire, amount, _, _, _ = self._call(c, "factor", "recovery", key)
            _require(wire != "-", "mismatch")
        _require(wire == ref, "mismatch")
        proof = _Proof(ref, kind, key, int(amount))
        statement.items.append(proof)
        self.proofs[identifier] = proof
        self.uses.add((kind, key))
        if statement.state != "investigating":
            statement.state = statement.evaluation()

    def _investigate(self, c):
        identifier, op, actor = c["ID"], c["Op"], c.get("Actor")
        today = self.today["control"]
        if op == "open":
            _new(self.cases, identifier)
            statement = _existing(self.statements, c["Ref"])
            _require(statement.state in ("flagged", "unmatched"))
            _require(actor not in (statement.maker, statement.reconciler), "separation")
            days = c.get("Day", 0)
            _require(1 <= days <= 30, "invalid")
            self.cases[identifier] = _Case(c["Ref"], actor, today + days)
            statement.investigators.add(actor)
            statement.state = "investigating"
            return
        case = _existing(self.cases, identifier)
        statement = self.statements[case.statement]
        if op == "case":
            return {
                identifier: _row(
                    case.statement, case.investigator, case.deadline, case.state
                )
            }
        if op == "escalate":
            _require(case.state == "open")
            _require(today > case.deadline, "early")
            _require(
                actor not in (statement.maker, statement.reconciler, case.investigator),
                "separation",
            )
            case.investigator, case.state = actor, "escalated"
            statement.investigators.add(actor)
            return
        _require(case.state in ("open", "escalated"))
        _require(actor == case.investigator, "denied")
        if op == "reject":
            p = _existing(self.proofs, c["Ref"])
            _require(p.state == "accepted")
            _require(p.statement == case.statement, "mismatch")
            p.state, p.reviewer = "rejected", actor
        else:
            _require(statement.evaluation() == "matched", "variance")
            case.state, statement.state = "resolved", "matched"

    def _close(self, c):
        identifier, op, actor = c["ID"], c["Op"], c.get("Actor")
        if op == "propose":
            _new(self.closes, identifier)
            _require(self.pending == "-", "pending")
            current = [s for s in self.statements.values() if s.period == self.period]
            _require(current, "empty")
            _require(all(s.state == "verified" for s in current), "incomplete")
            corrections = sum(
                period == self.period for _, _, period in self.tickets.values()
            )
            gross = sum(s.principal for s in current)
            self.closes[identifier] = _Close(
                self.period, actor, len(current), corrections, gross
            )
            self.pending = identifier
            return
        close = _existing(self.closes, identifier)
        if op == "register":
            return {
                identifier: _row(
                    close.period,
                    close.preparer,
                    close.count,
                    close.tickets,
                    close.gross,
                    close.state,
                )
            }
        if op == "history":
            _require(close.state == "sealed")
            return {
                name: _row(p.statement, p.kind, p.amount, p.state)
                for name, p in self.proofs.items()
                if self.statements[p.statement].period == close.period
            }
        _require(close.state == "proposed")
        if op == "abandon":
            _require(actor == close.preparer, "denied")
            close.state = "abandoned"
        else:
            _require(
                actor != close.preparer
                and all(
                    s.reconciler != actor
                    for s in self.statements.values()
                    if s.period == close.period
                ),
                "separation",
            )
            entries = [
                p
                for p in self.proofs.values()
                if self.statements[p.statement].period == close.period
            ]
            accepted = [p.amount for p in entries if p.state == "accepted"]
            assert len(accepted) == close.count and sum(accepted) == close.gross
            assert len(entries) - len(accepted) == close.tickets
            self._sign(c, c["Site"], "audit", close.count)
            close.state = "sealed"
            self.period += 1
        self.pending = "-"
