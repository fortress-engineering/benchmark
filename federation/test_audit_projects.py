"""Hand-calculated checks for the project and asset review model."""

from unittest import TestCase

from .audit_projects import Review


class ProjectReviewTest(TestCase):
    def setUp(self):
        self.model = Review(self.peer)
        self.calls = []
        self.signatures = {}
        self.facts = {
            ("charter", "unit"): "Co:Supervisor:1000:active",
            ("roster", "record"): "Worker:Office:Unit:Co:ID:1:5:7:4:1111",
            ("plant", "entry"): "Job:1:Operator:100:25:9:7",
            ("treasury", "wire"): "Facility:26:3:30:Maker:Permit:Signer:final",
        }

    def peer(self, request, origin):
        self.calls.append((request, origin))
        k = request["ID"]
        if request["Op"] == "sign":
            self.assertEqual(origin, request["Key"])
            signed = self.signatures.setdefault((origin, k), request)
            return {"Code": "ok" if request == signed else "disputed", "Rows": None}
        fact = self.facts.get((request["Service"], request["Op"]))
        if fact is None:
            return {"Code": "missing", "Rows": None}
        return {"Code": "ok", "Rows": {k: fact}}

    def expect(self, service, op, k, code="ok", rows=None, **fields):
        c = dict(Service=service, Op=op, **fields)
        if k:
            c["ID"] = k
        if isinstance(rows, str):
            rows = {k: rows}
        self.assertEqual(self.model.execute(c), {"Code": code, "Rows": rows}, c)

    def p(self, op, k="P", **fields):
        self.expect("project", op, k, **fields)

    def a(self, op, k="T", **fields):
        self.expect("assets", op, k, **fields)

    def charter(self, **kwargs):
        self.p("charter", Site="Unit", Actor="M", Amount=100, Day=10, **kwargs)

    def task(self, k="T", kind="labor", days=2, cost=30):
        self.p("task", k, Ref="P", Kind=kind, Units=days, Amount=cost)

    def release(self):
        self.p("freeze", Day=1)
        self.p("release", Actor="S", Ref="Permit")

    def accept(self, k="T"):
        self.p("update", k, Actor="L", Units=100)
        self.p("check", k, Actor="Q", Kind="pass")

    def build(self):
        self.charter()
        self.task()
        self.release()
        self.p("start", "T", Actor="L")
        self.p("post", "Cost", Ref="T", Key="Time")
        self.accept()
        self.p("close")
        self.p("archive")
        self.a("acquire", "P", Ref="P", Actor="C", Version=1)

    def activate(self, cost=28, residual=2, life=4):
        self.a("component", Ref="P", Amount=cost, Tax=residual, Units=life)
        self.a("activate", "P", Actor="S", Key="Permit")

    def test_graph_reverse_pass_and_cycle_recovery(self):
        self.charter()
        self.p("plan", Day=1, rows={})
        self.p("freeze", Day=1, code="empty")
        for k, days in zip("ABCD", (2, 3, 1, 2)):
            self.task(k, days=days, cost=20)
        for k, parent in ("BA", "CA", "DB", "DC"):
            self.p("precede", k, Ref=parent)
        self.p("precede", "D", Ref="B", code="duplicate")
        self.p("precede", "A", Ref="D", code="cycle")
        self.p("precede", "C", Ref="C", code="cycle")
        self.p("detach", "D", Ref="B")
        self.p("detach", "D", Ref="B", code="missing")
        self.p("precede", "D", Ref="B")
        plan = {"A": "2:3:4:2", "B": "4:6:6:2", "C": "4:4:8:4", "D": "7:8:9:2"}
        self.p("plan", Day=2, rows=plan)
        self.p("freeze", Day=5, code="late")
        self.p("baseline", code="conflict")
        self.p("freeze", Day=2)
        self.p("release", Actor="S", Ref="Permit")
        self.p("start", "A", Actor="L", code="early")
        self.p("advance", "", Day=4)
        self.p("start", "B", Actor="L", code="blocked")
        self.p("start", "A", Actor="L")
        self.accept("A")
        self.p("start", "B", Actor="L", code="blocked")
        self.p("advance", "", Day=5)
        self.p("start", "B", Actor="L")
        self.p("baseline", rows=plan)

    def test_budget_before_late_and_negative_latest(self):
        self.charter()
        self.task(days=12, cost=101)
        self.p("plan", Day=4, rows={"T": "4:15:-1:-5"})
        self.p("freeze", Day=4, code="budget")
        self.p("project", rows="Unit:Co:M:100:10:defining:0")
        self.p("activity", "T", rows="P:labor:12:101:unstarted:-:0:0:0:0")
        self.p("advance", "", Day=1, code="stale")
        self.p("advance", "", Day=365001, code="invalid")
        self.p("advance", "", Day=2)
        self.p("plan", Day=1, code="invalid")

    def test_fault_boundaries_and_exact_sign_replay(self):
        self.charter(Fault="offline", code="deferred")
        self.assertFalse(self.calls)
        self.charter(Fault="lost", code="deferred")
        self.assertEqual(len(self.calls), 1)
        self.p("project", code="missing")
        self.facts["charter", "unit"] = "Co:Supervisor:1000:halted"
        self.charter(code="conflict")
        self.facts["charter", "unit"] = "Co:Supervisor:1000:active"
        self.charter()
        self.task()
        self.p("freeze", Day=1)
        self.p("release", Actor="M", Ref="Permit", Fault="offline", code="separation")
        self.p("release", Actor="S", Ref="Permit", Fault="offline", code="deferred")
        self.assertFalse(self.signatures)
        self.p("release", Actor="S", Ref="Permit", Fault="lost", code="deferred")
        self.assertEqual(
            self.signatures["project", "P"],
            dict(
                Service="charter",
                Op="sign",
                ID="P",
                Ref="Permit",
                Actor="S",
                Site="Unit",
                Key="project",
                Kind="procure",
                Amount=30,
            ),
        )
        self.p("project", rows="Unit:Co:M:100:10:scheduled:30")
        self.p("release", Actor="X", Ref="Permit", code="disputed")
        self.p("release", Actor="S", Ref="Permit")
        self.p("project", rows="Unit:Co:M:100:10:delivering:30")

    def test_source_namespaces_limit_and_recovery(self):
        self.charter()
        self.task()
        self.task("B", "materials")
        self.task("C", "external")
        self.release()
        for k in "TBC":
            self.p("start", k, Actor="L")
        self.p("post", "X", Ref="T", Key="K", Fault="lost", code="deferred")
        self.p("cost", "X", code="missing")
        self.p("post", "X", Ref="T", Key="K")
        self.p("post", "Y", Ref="T", Key="K", Fault="offline", code="duplicate")
        self.p("post", "Y", Ref="T", Key="N", code="budget")
        self.facts["roster", "record"] = "W:O:U:Other:I:1:2:1:1:1"
        self.p("post", "Y", Ref="T", Key="N", code="mismatch")
        del self.facts["plant", "entry"]
        self.p("post", "Y", Ref="B", Key="K", code="missing")
        self.facts["plant", "entry"] = "Job:1:Operator:100:25:0:0"
        self.p("post", "Y", Ref="B", Key="K", code="invalid")
        self.facts["plant", "entry"] = "Job:1:Operator:100:25:9:7"
        self.p("post", "Y", Ref="B", Key="K")
        wire = self.facts["treasury", "wire"]
        self.facts["treasury", "wire"] = wire.replace("final", "posted")
        self.p("post", "Z", Ref="C", Key="K", code="waiting")
        self.facts["treasury", "wire"] = wire
        self.p("post", "Z", Ref="C", Key="K")
        self.p("cost", "X", rows="T:K:28")
        self.p("cost", "Y", rows="B:K:16")
        self.p("cost", "Z", rows="C:K:29")
        self.p("report", rows="0:0:73:0:-73")

    def test_changes_and_close_freeze_original_planned_value(self):
        self.charter()
        self.task()
        self.release()
        self.p("change", "A", Ref="T", Actor="M", Amount=5)
        self.p("change", "B", Ref="T", Actor="M", Amount=4)
        self.p("decide", "A", Actor="S", Kind="accept")
        self.p("decide", "B", Actor="S", Kind="accept", code="stale")
        self.p("variation", "B", rows="T:30:4:proposed")
        self.p("start", "T", Actor="L")
        self.p("update", "T", Actor="L", Units=100)
        self.p("check", "T", Actor="L", Kind="pass", code="separation")
        self.p("check", "T", Actor="Q", Kind="rework")
        self.p("update", "T", Actor="L", Units=50, code="stale")
        self.p("report", rows="0:17:0:17:17")
        self.p("close", code="incomplete")
        self.p("advance", "", Day=2)
        self.accept()
        self.p("close", code="pending")
        self.p("decide", "B", Actor="S", Kind="deny")
        self.p("close")
        self.p("report", rows="30:35:0:5:35")
        self.a("acquire", "P", Ref="P", Actor="M", code="separation")
        self.a("acquire", "P", Ref="P", Actor="C", code="empty")

    def test_internal_certificate_and_activation_retries(self):
        self.a("acquire", "P", Ref="P", Actor="C", Fault="offline", code="deferred")
        self.a("acquire", "P", Ref="P", Actor="C", code="missing")
        self.build()
        self.p("advance", "", Day=50)
        self.p("report", rows="0:30:28:30:2")
        self.p("certificate", Version=1, rows="Co:Unit:1:1:100:28")
        self.p("certificate", rows="Co:Unit:1:1:100:28:M")
        self.a(
            "acquire", "Other", Ref="P", Actor="C", Fault="offline", code="duplicate"
        )
        self.a("component", "B", Ref="P", Amount=20, Units=2)
        self.a("activate", "P", Actor="C", Key="Permit", code="incomplete")
        self.a("component", Ref="P", Amount=28, Units=4, code="excess")
        self.a("remove", "B")
        self.a("part", "B", rows="P:20:0:2:removed:0:0:0:0")
        self.a("component", Ref="P", Amount=28, Units=4)
        self.a("activate", "P", Actor="S", Key="Permit", Fault="lost", code="deferred")
        self.a("part", rows="P:28:0:4:staged:0:0:0:0")
        self.a("register", "P", rows="P:Co:Unit:28:C:building:0")
        self.a("close", "First")
        self.a("statement", "First", rows="1:0:0:0:0:0")
        self.a("activate", "P", Actor="S", Key="Permit")
        self.assertEqual(self.signatures["assets", "P"]["Amount"], 28)
        self.a("register", "P", rows="P:Co:Unit:28:C:active:2")

    def test_lost_certificate_leaves_project_available_for_retry(self):
        self.charter()
        self.task()
        self.release()
        self.p("start", "T", Actor="L")
        self.p("post", "Cost", Ref="T", Key="Time")
        self.accept()
        self.a("acquire", "P", Ref="P", Actor="C", code="conflict")
        self.p("close")
        self.a("acquire", "P", Ref="P", Actor="C", Fault="lost", code="deferred")
        self.a("register", "P", code="missing")
        self.a("acquire", "P", Ref="P", Actor="C")
        self.a("register", "P", rows="P:Co:Unit:28:C:building:0")

    def test_segment_floor_reassessment_reversal_and_retirement(self):
        self.build()
        self.activate()
        self.a("schedule", rows={"1": "6", "2": "7", "3": "6", "4": "7"})
        self.a("close", "Jan", code="incomplete")
        self.a("charge")
        self.a("charge", code="conflict")
        self.a("detail", Day=1, rows="28:6:22")
        self.a("assess", "Q", Ref="T", Actor="C", Amount=17, Units=2, code="posted")
        self.a("close", "Jan")
        self.a("undo", Actor="C", code="missing")
        self.a("assess", "Q", Ref="T", Actor="C", Amount=17, Units=600, code="invalid")
        self.a("assess", "Q", Ref="T", Actor="C", Amount=17, Units=2)
        self.a("assessment", "Q", rows="T:2:17:2:proposed:0")
        self.a("charge", code="pending")
        self.a("dispose", Actor="D", Amount=25, code="pending")
        self.a("close", "Feb", code="pending")
        self.a("decide", "Q", Actor="C", Kind="approve", code="separation")
        self.a("decide", "Q", Actor="S", Kind="approve")
        self.a("assessment", "Q", rows="T:2:17:2:approved:5")
        self.a("schedule", rows={"2": "7", "3": "8"})
        self.a("charge")
        self.a("part", Version=1, rows="P:28:2:3:service:10:2")
        self.a("part", rows="P:28:2:3:service:10:2:13:5")
        self.a("schedule", rows={"3": "8"})
        self.a("close", "Feb")
        self.a("charge")
        self.a("schedule", rows={})
        self.a("undo", Actor="S", code="denied")
        self.a("undo", Actor="C")
        self.a("detail", Day=3, code="missing")
        self.a("schedule", rows={"3": "8"})
        self.a("charge")
        self.a("part", rows="P:28:2:3:mature:2:3:21:5")
        self.a("dispose", Actor="D", Amount=0, code="posted")
        self.a("close", "Mar")
        self.a("dispose", Actor="D", Amount=0)
        self.a("sale", rows="4:D:0:-2")
        self.a("part", rows="P:28:2:3:disposed:2:3:21:5")
        self.a("register", "P", rows="P:Co:Unit:28:C:retired:1")
        self.a("close", "Apr")
        self.a("statement", "Jan", rows="1:28:6:0:22:0")
        self.a("statement", "Feb", rows="2:28:7:5:10:0")
        self.a("statement", "Mar", rows="3:28:8:0:2:0")
        self.a("statement", "Apr", rows="4:0:0:0:0:-2")
        self.a("detail", Day=1, rows="28:6:22")
        self.a("detail", Day=3, rows="10:8:2")

    def test_disposal_after_loss_and_zero_charges(self):
        self.build()
        self.a("component", "B", Ref="P", Amount=20, Units=3)
        self.activate(8, 7, 3)
        self.a("assess", "Q", Ref="B", Actor="C", Amount=8, Units=3)
        self.a("decide", "Q", Actor="S", Kind="reject")
        self.a("assessment", "Q", rows="B:1:8:3:rejected:0")
        self.a("assess", "R", Ref="B", Actor="C", Amount=9, Units=3)
        self.a("decide", "R", Actor="S", Kind="approve")
        self.a("dispose", "B", Actor="D", Amount=13)
        self.a("schedule", rows={"1": "0", "2": "0", "3": "1"})
        self.a("charge")
        self.a("close", "A")
        self.a("statement", "A", rows="1:8:0:11:8:4")
        self.a("register", "P", rows="P:Co:Unit:28:C:active:1")

    def test_calendar_boundary(self):
        self.build()
        for i in range(1, 1200):
            self.a("close", str(i))
        self.a("current", "", rows={"month": "1200"})
        self.activate()
        self.a("schedule", rows={"1200": "6"})
        self.a("charge")
        self.a("schedule", rows={})
        self.a("close", "Last", code="limit")
        self.a("statement", "Last", code="missing")
