"""Independent settlement pilot oracle. Only accepted facts enter the merchant log."""

from dataclasses import dataclass
from fractions import Fraction
from math import floor


@dataclass(frozen=True)
class Import:
    order: str
    quantity: int
    value: int


@dataclass(frozen=True)
class Grant:
    key: str
    order: str
    quantity: int
    cents: int


@dataclass(frozen=True)
class Post:
    key: str


@dataclass(frozen=True)
class Reverse:
    key: str


@dataclass(frozen=True)
class Close:
    pass


def _project(history):
    """Replay from the beginning, deriving posting dates from close boundaries."""
    remaining, credits, closed = {}, {}, {}
    net = 0
    period = 1
    for event in history:
        match event:
            case Import(order, quantity, _):
                remaining[order] = quantity
            case Grant(key, order, quantity, cents):
                remaining[order] -= quantity
                credits[key] = dict(ID=order, Units=quantity, Amount=cents,
                                    Status="pending", Posted=0, Reversed=0)
            case Post(key):
                credits[key].update(Status="settled", Posted=period)
                net += credits[key]["Amount"]
            case Reverse(key):
                credits[key].update(Status="reversed", Reversed=period)
                net -= credits[key]["Amount"]
            case Close():
                closed[str(period)] = net
                period += 1
    return dict(Period=period, Net=net, Remaining=remaining, Credits=credits, Closed=closed)


def _allocate(history, order, units, key):
    sale = next((e for e in history if isinstance(e, Import) and e.order == order), None)
    if sale is None:
        return "missing", None
    prior = [e for e in history if isinstance(e, Grant) and e.order == order]
    claimed = units + sum(e.quantity for e in prior)
    if claimed > sale.quantity:
        return "shortage", None
    # The exact entitlement includes the fractional carry from every earlier grant.
    entitlement = Fraction(sale.value, sale.quantity) * claimed
    cents = floor(entitlement - sum(e.cents for e in prior))
    if cents == 0:
        return "dust", None
    return "ok", Grant(key, order, units, cents)


def _bank(commits, verb, key, cents, fault):
    """Bank receipts live independently, including sends whose replies were lost."""
    if fault in ("offline", "mismatch"):
        return fault
    if fault and (fault != "lost" or verb != "send"):
        raise ValueError("Unsupported fault for this call")
    if verb == "send":
        commits.setdefault(key, cents)
    if key not in commits:
        return "absent"
    if commits[key] != cents:
        return "mismatch"
    return fault or "confirmed"


def _decide(command, history, credits, commits):
    op = command.get("Op", "")
    key = command.get("Key", "")
    order = command.get("ID", "")
    units = command.get("Units", 0)
    total = command.get("Total", 0)
    credit = credits.get(key)

    if op == "import":
        if not order or not 1 <= units <= 10_000 or not 1 <= total <= 10_000_000_000:
            return "invalid", None, None
        if any(isinstance(e, Import) and e.order == order for e in history):
            return "duplicate", None, None
        return "ok", Import(order, units, total), None

    if op == "grant":
        if not key or not order or not 1 <= units <= 10_000:
            return "invalid", None, None
        if credit:
            same = (credit["ID"], credit["Units"]) == (order, units)
            return "ok" if same else "conflict", None, None
        code, event = _allocate(history, order, units, key)
        return code, event, None

    if op in ("reverse", "send", "reconcile"):
        if credit is None:
            return "missing", None, None
        if op == "reverse":
            if credit["Status"] != "settled":
                return "conflict", None, None
            return "ok", Reverse(key), None
        if credit["Status"] != "pending":
            return "ok", None, None
        cents = credit["Amount"]
        reply = _bank(commits, op, key, cents, command.get("Fault", ""))
        call = (op, key, cents, reply)
        if reply == "confirmed":
            return "ok", Post(key), call
        code = {"offline": "deferred", "lost": "deferred",
                "absent": "unmatched", "mismatch": "disputed"}[reply]
        return code, None, call

    if op == "close":
        return "ok", Close(), None
    if op == "report":
        return "ok", None, None
    return "unknown", None, None


def evaluate(commands):
    """Return one (wire view, bank call or None) per command in a fresh history."""
    history, commits, results = [], {}, []
    state = _project(history)
    for command in commands:
        code, event, call = _decide(command, history, state["Credits"], commits)
        if event is not None:
            history.append(event)
        state = _project(history)
        view = dict(state, Code=code)
        if command.get("Version") == 1:
            view.update(Closed=None, Credits=None)
        results.append((view, call))
    return results
