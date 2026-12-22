"""Reference semantics. Every authority commits independently, including after lost replies."""

from dataclasses import dataclass
from copy import deepcopy
from commerce.model import Model, Reject, expect


@dataclass(frozen=True)
class Request:
    Service: str
    Op: str
    ID: str = ""
    Ref: str = ""
    Key: str = ""
    Actor: str = ""
    SKU: str = ""
    Site: str = ""
    Kind: str = ""
    Amount: int = 0
    Tax: int = 0
    Units: int = 0
    Day: int = 0
    Version: int = 0
    Fault: str = ""


def valid(test):
    expect(test, "invalid")


def positive(n):
    return 1 <= n <= 1000000


def fields(*values):
    return ":".join(
        "-" if v == "" else str(v).lower() if isinstance(v, bool) else str(v)
        for v in values
    )


def row(key, *values):
    return {key: fields(*values)}


class Group:
    internal = {
        ("bureau", "receive"),
        ("charter", "sign"),
        ("switchboard", "commit"),
        ("switchboard", "reverse"),
        ("switchboard", "find"),
    }

    def __init__(self):
        from .finance import Charter, Treasury, Switch

        from .reporting import Recognition, Consolidation

        from .border import Customs, Transit

        from .workforce import Roster, Payroll

        from .capital import Control, Factor

        from .records import Filing, Disclosure, Bureau

        from .projects import Project, Assets

        from .continuity import Outage, Cover

        from .energy import Metering, Grid

        self.services = {
            "metering": Metering(),
            "grid": Grid(),
            "outage": Outage(),
            "cover": Cover(),
            "project": Project(),
            "assets": Assets(),
            "filing": Filing(),
            "disclosure": Disclosure(),
            "bureau": Bureau(),
            "control": Control(),
            "factor": Factor(),
            "roster": Roster(),
            "payroll": Payroll(),
            "customs": Customs(),
            "transit": Transit(),
            "recognition": Recognition(),
            "consolidation": Consolidation(),
            "charter": Charter(),
            "treasury": Treasury(),
            "switchboard": Switch(),
        }
        self.network = Model()

    def execute(self, command):
        c = Request(**{k: v for k, v in command.items() if k not in ("Format", "Cut")})
        return self._step(c, "")

    def _step(self, c, origin):
        if c.Service == "warehouse" and not origin:
            if (c.Op == "receive" and c.ID.startswith("B~")) or (
                c.Op in {"cancel", "reserve", "dispatch"} and c.ID.startswith("T~")
            ):
                return dict(Code="forbidden", Rows=None)
        if c.Service not in self.services:
            return self.network.execute(
                {k: v for k, v in vars(c).items() if v}, peer=bool(origin)
            )

        def call(service, op, **kwargs):
            expect(c.Fault != "offline", "deferred")
            reply = self._step(Request(service, op, **kwargs), c.Service)
            expect(c.Fault != "lost", "deferred")
            expect(reply["Code"] == "ok", reply["Code"])
            return reply["Rows"]

        state = deepcopy(self.services[c.Service])
        try:
            expect(origin or (c.Service, c.Op) not in self.internal, "forbidden")
            rows = state.step(c, call)
        except Reject as exc:
            if c.Service == "switchboard" and str(exc) == "rejected":
                self.services[c.Service] = state
            return dict(Code=str(exc), Rows=None)
        if rows is None:
            self.services[c.Service] = state
        return dict(Code="ok", Rows=rows)
