"""Single history of independent reviews, with completely separate state."""

from commerce.audit import Audit
from .audit_records import Review as Records
from .audit_projects import Review as Projects
from .audit_continuity import Review as Continuity
from .audit_energy import Review as Energy
from .audit_capital import Review as Capital
from .audit_workforce import Review as Workforce
from .audit_border import Review as Border
from .audit_finance import Review as Finance
from .audit_reporting import Review as Reporting


class Review:
    def __init__(self):
        self.network = Audit()
        self.energy = Energy(self.execute)
        self.continuity = Continuity(self.execute)
        self.projects = Projects(self.execute)
        self.records = Records(self.execute)
        self.capital = Capital(self.execute)
        self.workforce = Workforce(self.execute)
        self.finance = Finance()
        self.border = Border(self.execute)
        self.reporting = Reporting(self.execute)

    def execute(self, command, origin=""):
        service = command["Service"]
        if service in ("filing", "disclosure", "bureau"):
            return self.records.execute(command)
        if service in ("project", "assets"):
            return self.projects.execute(command)
        if service in ("outage", "cover"):
            return self.continuity.execute(command)
        if service in ("metering", "grid"):
            return self.energy.execute(command)
        if service in ("charter", "treasury", "switchboard"):
            result = self.finance.execute(command, origin)
            self.finance.check()
            return result
        if service in ("recognition", "consolidation"):
            return self.reporting.execute(command)
        if service in ("roster", "payroll"):
            return self.workforce.execute(command)
        if service in ("factor", "control"):
            return self.capital.execute(command)
        if service in ("customs", "transit"):
            return self.border.execute(command)
        if service == "warehouse" and not origin:
            key = command.get("ID", "")
            op = command["Op"]
            if (op == "receive" and key.startswith("B~")) or (
                op in ("reserve", "dispatch", "cancel") and key.startswith("T~")
            ):
                return dict(Code="forbidden", Rows=None)
        return self.network.execute(command)
