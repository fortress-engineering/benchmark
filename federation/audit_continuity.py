"""Independent, in-memory review of field incidents and insurance claims."""

from collections import deque
from dataclasses import dataclass, field


class _Failure(Exception):
    pass


def _require(condition, code="invalid"):
    if not condition:
        raise _Failure(code)


def _existing(records, identity, *states):
    _require(identity in records, "missing")
    item = records[identity]
    _require(not states or item.status in states, "conflict")
    return item


def _fields(*values):
    return ":".join("-" if v == "" else str(v) for v in values)


def _date(hour):
    return (hour - 1) // 24 + 1


@dataclass
class _Facility:
    asset: str
    unit: str
    custodian: str
    rate: int
    kind: str
    status: str = "operating"
    downtime: int = 0
    consumers: set[str] = field(default_factory=set)


@dataclass
class _Incident:
    facility: str
    reporter: str
    opened: int
    status: str = "reported"
    target: int = 0
    worker: str = ""
    cost: int = 0
    closed: int = 0

    def excess(self, hour):
        return max(0, hour - self.opened - self.target)


@dataclass
class _Policy:
    unit: str
    underwriter: str
    limit: int
    share: int
    deductible: int
    status: str = "quoted"
    start: int = 0
    end: int = 0


@dataclass
class _Claim:
    policy: str
    event: str
    claimant: str
    asset: str
    opened: int
    closed: int
    cost: int
    loss: int
    status: str = "notified"
    reserve: int = 0
    history: list[tuple[str, int, int, int]] = field(default_factory=list)
    payments: dict[str, int] = field(default_factory=dict)

    @property
    def adjuster(self):
        return self.history[-1][0] if self.history else ""

    @property
    def paid(self):
        return sum(self.payments.values())


class Review:
    """The caller owns the transport envelope and routes external calls."""

    def __init__(self, peer):
        self.peer = peer
        self.hour = self.today = 1
        self.facilities = {}
        self.incidents = {}
        self.policies = {}
        self.claims = {}

    def execute(self, command: dict):
        try:
            if command["Service"] == "outage":
                rows = self._outage(command)
            elif command["Service"] == "cover":
                rows = self._cover(command)
            else:
                raise _Failure("unknown")
            return {"Code": "ok", "Rows": rows}
        except _Failure as exc:
            return {"Code": str(exc), "Rows": None}

    def _call(self, caller, service, operation, identity, **terms):
        fault = caller.get("Fault")
        _require(fault != "offline", "deferred")
        request = {"Service": service, "Op": operation, "ID": identity, **terms}
        if service == "outage":
            reply = self.execute(request)
        else:
            reply = self.peer(request, caller["Service"])
        code = reply["Code"]
        _require(fault != "lost" and code not in ("offline", "lost"), "deferred")
        _require(code == "ok", code)
        if reply["Rows"] is not None:
            return reply["Rows"][identity].split(":")

    def _distances(self, origins):
        distance = dict.fromkeys(origins, 0)
        queue = deque(distance)
        while queue:
            supplier = queue.popleft()
            for child in self.facilities[supplier].consumers:
                if child not in distance:
                    distance[child] = distance[supplier] + 1
                    queue.append(child)
        return distance

    def _open(self):
        return {k: i for k, i in self.incidents.items() if not i.closed}

    def _affected(self):
        return self._distances(i.facility for i in self._open().values())

    def _outage(self, c):
        op, key, ref = c["Op"], c.get("ID", ""), c.get("Ref", "")
        actor, kind = c.get("Actor", ""), c.get("Kind", "")
        day, amount, units = c.get("Day", 0), c.get("Amount", 0), c.get("Units", 0)
        sites, events = self.facilities, self.incidents
        if op == "advance":
            _require(day > self.hour, "stale")
            _require(day <= 1000000)
            for site in self._affected():
                sites[site].downtime += day - self.hour
            self.hour = day
        elif op == "commission":
            _require(key not in sites, "duplicate")
            _require(all(s.asset != ref for s in sites.values()), "duplicate")
            _require(1 <= amount <= 1000000 and kind in ("power", "data"))
            asset = self._call(c, "assets", "register", ref)
            _require(asset[5] == "active", "conflict")
            sites[key] = _Facility(ref, asset[2], actor, amount, kind)
        elif op in ("suspend", "reopen"):
            site = _existing(
                sites, key, "operating" if op == "suspend" else "suspended"
            )
            _require(all(i.facility != key for i in self._open().values()), "busy")
            _require(
                not site.consumers
                and all(key not in s.consumers for s in sites.values()),
                "linked",
            )
            site.status = "suspended" if op == "suspend" else "operating"
        elif op == "facility":
            s = _existing(sites, key)
            return {
                key: _fields(
                    s.asset, s.unit, s.custodian, s.rate, s.kind, s.status, s.downtime
                )
            }
        elif op == "depend":
            _existing(sites, key, "operating")
            supplier = _existing(sites, ref, "operating")
            _require(key not in supplier.consumers, "duplicate")
            _require(ref not in self._distances([key]), "cycle")
            affected = self._affected()
            _require(key not in affected and ref not in affected, "busy")
            supplier.consumers.add(key)
        elif op == "isolate":
            _existing(sites, key)
            supplier = _existing(sites, ref)
            _require(key in supplier.consumers, "missing")
            supplier.consumers.remove(key)
        elif op == "impact":
            impact = {}
            for name, incident in sorted(self._open().items()):
                for site in self._distances([incident.facility]):
                    impact.setdefault(site, []).append(name)
            return {s: ",".join(names) for s, names in impact.items()}
        elif op == "critical":
            _existing(sites, key, "operating")
            return {s: str(d) for s, d in self._distances([key]).items() if d}
        elif op == "ledger":
            active = sum(s.status == "operating" for s in sites.values())
            loss = sum(s.rate * s.downtime for s in sites.values())
            return {"loss": _fields(self.hour, active, len(self._affected()), loss)}
        elif op == "report":
            _require(key not in events, "duplicate")
            _existing(sites, ref, "operating")
            _require(kind in ("outage", "fire"))
            _require(all(i.facility != ref for i in self._open().values()), "busy")
            events[key] = _Incident(ref, actor, self.hour)
        elif op == "overdue":
            return {
                k: str(i.excess(self.hour))
                for k, i in self._open().items()
                if i.target and i.excess(self.hour)
            }
        elif op == "triage":
            event = _existing(events, key, "reported")
            _require(actor == sites[event.facility].custodian, "denied")
            _require(1 <= units <= 720)
            event.target, event.status = units, "assessed"
        elif op == "dispatch":
            event = _existing(events, key, "assessed")
            worker, activity, through, status = self._call(
                c, "roster", "credential", c["Key"]
            )
            _require(
                worker == ref and activity == sites[event.facility].kind, "mismatch"
            )
            _require(status == "current", "conflict")
            _require(int(through) >= _date(self.hour), "expired")
            _require(all(i.worker != ref for i in self._open().values()), "busy")
            event.worker, event.status = ref, "assigned"
        elif op == "recall":
            event = _existing(events, key, "assigned", "repairing")
            _require(actor == sites[event.facility].custodian, "denied")
            event.worker, event.status = "", "assessed"
        elif op == "begin":
            event = _existing(events, key, "assigned")
            _require(ref == event.worker, "denied")
            event.status = "repairing"
        elif op == "restore":
            event = _existing(events, key, "repairing")
            _require(ref == event.worker, "denied")
            _require(0 <= amount <= 1000000 - event.cost)
            event.cost += amount
            event.status = "checking"
        elif op == "verify":
            event = _existing(events, key, "checking")
            _require(
                actor not in (event.reporter, sites[event.facility].custodian),
                "separation",
            )
            _require(kind in ("retry", "pass"))
            if kind == "retry":
                event.status = "repairing"
            else:
                event.status, event.closed = "closed", self.hour
        elif op == "event":
            i = _existing(events, key)
            return {
                key: _fields(
                    i.facility,
                    i.reporter,
                    i.opened,
                    i.status,
                    i.target,
                    i.worker,
                    i.cost,
                    i.closed,
                )
            }
        elif op == "finding":
            i = _existing(events, key, "closed")
            s = sites[i.facility]
            row = _fields(
                s.asset, s.unit, i.opened, i.closed, i.excess(i.closed), i.cost
            )
            if c.get("Version") != 1:
                row = _fields(row, (i.closed - i.opened) * s.rate)
            return {key: row}
        else:
            raise _Failure("unknown")

    def _claims_for(self, policy):
        return [claim for claim in self.claims.values() if claim.policy == policy]

    def _exposure(self, key):
        claims = self._claims_for(key)
        reserved = sum(i.reserve for i in claims)
        paid = sum(i.paid for i in claims)
        return reserved, paid, self.policies[key].limit - reserved - paid

    def _cover(self, c):
        op, key, ref = c["Op"], c.get("ID", ""), c.get("Ref", "")
        actor, kind = c.get("Actor", ""), c.get("Kind", "")
        day, amount = c.get("Day", 0), c.get("Amount", 0)
        policies, claims = self.policies, self.claims
        if op == "advance":
            _require(day > self.today, "stale")
            _require(day <= 365000)
            self.today = day
        elif op == "quote":
            _require(key not in policies, "duplicate")
            share, deductible = c.get("Tax", 0), c.get("Units", 0)
            _require(
                1 <= amount <= 1000000
                and 1 <= share <= 10000
                and 0 <= deductible < amount
            )
            site = c["Site"]
            unit = self._call(c, "charter", "unit", site)
            _require(unit[3] == "active", "conflict")
            policies[key] = _Policy(site, actor, amount, share, deductible)
        elif op == "bind":
            p = _existing(policies, key, "quoted")
            _require(actor != p.underwriter, "separation")
            _require(self.today <= day <= 365000)
            self._call(
                c,
                "charter",
                "sign",
                key,
                Actor=actor,
                Ref=ref,
                Site=p.unit,
                Key="cover",
                Kind="procure",
                Amount=p.limit,
            )
            p.start, p.end, p.status = self.today, day, "bound"
        elif op == "lapse":
            p = _existing(policies, key, "bound")
            _require(self.today > p.end, "early")
            p.status = "expired"
        elif op == "policy":
            p = _existing(policies, key)
            return {
                key: _fields(
                    p.unit,
                    p.underwriter,
                    p.limit,
                    p.share,
                    p.deductible,
                    p.status,
                    p.start,
                    p.end,
                )
            }
        elif op == "exposure":
            _existing(policies, key)
            return {key: _fields(*self._exposure(key))}
        elif op == "notify":
            _require(key not in claims, "duplicate")
            p = _existing(policies, ref, "bound", "expired")
            event = c["Key"]
            _require(all(i.event != event for i in claims.values()), "duplicate")
            _require(actor != p.underwriter, "separation")
            asset, unit, start, end, _, cost, loss = self._call(
                c, "outage", "finding", event
            )
            _require(unit == p.unit, "mismatch")
            opened, closed = int(start), int(end)
            _require(p.start <= _date(opened) <= p.end, "uncovered")
            _require(_date(closed) <= self.today, "early")
            _require(_date(closed) >= self.today - 30, "late")
            claims[key] = _Claim(
                ref, event, actor, asset, opened, closed, int(cost), int(loss)
            )
        elif op == "adjust":
            claim = _existing(claims, key, "notified", "reopened")
            p = policies[claim.policy]
            _require(actor not in (claim.claimant, p.underwriter), "separation")
            _require(0 <= amount <= min(1000000, claim.loss))
            base = max(0, amount + claim.cost - p.deductible)
            calculated = (base * p.share + 5000) // 10000
            claim.reserve = min(calculated, self._exposure(claim.policy)[2])
            claim.history.append((actor, amount, calculated, claim.reserve))
            claim.status = "assessed"
        elif op == "respond":
            claim = _existing(claims, key, "assessed")
            _require(actor == claim.claimant, "denied")
            _require(kind in ("agree", "object"))
            claim.status = "agreed" if kind == "agree" else "disputed"
        elif op == "arbitrate":
            claim = _existing(claims, key, "disputed")
            p = policies[claim.policy]
            _require(
                actor not in (p.underwriter, claim.claimant, claim.adjuster),
                "separation",
            )
            outcomes = {"uphold": "agreed", "revise": "reopened", "deny": "denied"}
            _require(kind in outcomes)
            if kind != "uphold":
                claim.reserve = 0
            claim.status = outcomes[kind]
        elif op == "withdraw":
            claim = _existing(claims, key, "notified", "assessed", "reopened")
            _require(actor == claim.claimant, "denied")
            claim.status, claim.reserve = "withdrawn", 0
        elif op == "claim":
            i = _existing(claims, key)
            return {
                key: _fields(
                    i.policy,
                    i.event,
                    i.claimant,
                    i.status,
                    i.adjuster,
                    i.reserve,
                    i.paid,
                    len(i.history),
                )
            }
        elif op == "history":
            claim = _existing(claims, key)
            return {
                str(n): _fields(*record) for n, record in enumerate(claim.history, 1)
            }
        elif op == "loss":
            i = _existing(claims, key)
            return {key: _fields(i.asset, i.opened, i.closed, i.cost, i.loss)}
        elif op == "authorize":
            claim = _existing(claims, key, "agreed")
            p = policies[claim.policy]
            _require(
                actor not in (claim.adjuster, claim.claimant, p.underwriter),
                "separation",
            )
            _require(claim.reserve > 0, "empty")
            self._call(
                c,
                "charter",
                "sign",
                "p/" + key,
                Actor=actor,
                Ref=ref,
                Site=p.unit,
                Key="cover",
                Kind="receive",
                Amount=claim.reserve,
            )
            claim.status = "authorized"
        elif op == "clear":
            claim = _existing(claims, key, "agreed")
            _require(claim.reserve == 0, "conflict")
            claim.status = "settled"
        elif op == "apply":
            claim = _existing(claims, key, "authorized", "partial")
            _require(all(ref not in i.payments for i in claims.values()), "duplicate")
            wire = self._call(c, "treasury", "wire", ref)
            _require(wire[7] == "final", "waiting")
            principal = int(wire[1])
            _require(principal <= claim.reserve, "excess")
            claim.payments[ref] = principal
            claim.reserve -= principal
            claim.status = "partial" if claim.reserve else "settled"
        elif op == "payments":
            claim = _existing(claims, key)
            return {name: str(v) for name, v in claim.payments.items()}
        elif op == "close":
            p = _existing(policies, key, "expired")
            _require(self.today > p.end + 30, "early")
            _require(
                all(
                    i.status in ("settled", "denied", "withdrawn")
                    for i in self._claims_for(key)
                ),
                "pending",
            )
            p.status = "closed"
        elif op == "statement":
            _existing(policies, key, "closed")
            entries = self._claims_for(key)
            denied = sum(i.status == "denied" for i in entries)
            _, paid, unused = self._exposure(key)
            gross = sum(i.cost + i.loss for i in entries)
            return {key: _fields(len(entries), denied, paid, unused, gross)}
        else:
            raise _Failure("unknown")
