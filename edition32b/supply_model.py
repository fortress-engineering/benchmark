"""Supplier-side contractual truth using derived exposure and historical awards."""

from .model import Reject, expect, new, get, row


class Office:
    def __init__(self):
        self.today = 1
        self.vendors = {}
        self.frames = {}
        self.plans = {}
        self.tenders = {}
        self.bids = {}
        self.awards = {}
        self.slots = {}
        self.goods = {}
        self.bills = {}

    def metrics(self, k):
        lots = {key: v for key, v in self.goods.items() if v["Ref"] == k}
        planned = sum(v["Units"] for v in lots.values())
        received = sum(v["Units"] for v in lots.values() if v["Status"] == "stocked")
        billed = paid = 0
        for bill in self.bills.values():
            if bill["Ref"] in lots:
                units = lots[bill["Ref"]]["Units"]
                billed += units
                if bill["Status"] == "paid":
                    paid += units
        return planned, received, billed, paid

    def outstanding(self, k):
        aging = [0] * 5
        for bill in self.bills.values():
            lot = self.goods[bill["Ref"]]
            if self.awards[lot["Ref"]]["Vendor"] != k or bill["Status"] == "paid":
                continue
            delay = self.today - bill["Due"]
            aging[sum(delay > d for d in (0, 30, 60))] += lot["Amount"]
            if bill["Status"] == "disputed":
                aging[-1] += lot["Amount"]
        return aging

    def exposure(self, k):
        return sum(
            v["Gross"]
            for key, v in self.awards.items()
            if v["Vendor"] == k
            and not v["Terminated"]
            and self.metrics(key)[3] != v["Units"]
        )

    def rank(self, key):
        tender = get(self.tenders, key)
        expect(tender["Status"] == "bidding")
        choices = []
        for qid, b in self.bids.items():
            if b["Ref"] != key:
                continue
            frame = self.frames[b["Key"]]
            supplier = frame["Ref"]
            v = self.vendors[supplier]
            if (
                v["Status"] != "active"
                or frame["Status"] != "active"
                or frame["Day"] < self.today
                or sum(self.outstanding(supplier)[1:4])
            ):
                continue
            net = tender["Units"] * b["Amount"]
            tax = (net * frame["Tax"] + 5000) // 10000
            if self.exposure(supplier) + net + tax <= v["Amount"]:
                choices.append((net + tax, b["Day"], qid, supplier, tax))
        expect(choices, "empty")
        gross, arrival, q, vendor, tax = min(choices)
        return q, vendor, gross, tax, arrival

    def execute(self, c, call):
        op, k, r, key = c["Op"], c.get("ID"), c.get("Ref"), c.get("Key")
        a, u, t, d = [c.get(x, 0) for x in ("Amount", "Units", "Tax", "Day")]
        actor, sku, site = c.get("Actor"), c.get("SKU"), c.get("Site")
        vendor = self.vendors
        if op == "advance":
            expect(self.today < d <= 365000, "stale")
            self.today = d
        elif op == "supplier":
            new(vendor, k)
            expect(
                a > 0 and 1 <= d <= 120 and c["Kind"] in ("domestic", "import"),
                "invalid",
            )
            vendor[k] = dict(c, Status="active")
        elif op in ("suspend", "reinstate", "revise", "partner", "aging", "quality"):
            v = get(vendor, k)
            if op in ("suspend", "reinstate"):
                status = "active" if op == "reinstate" else "suspended"
                expect(v["Status"] != status)
                v["Status"] = status
            elif op == "revise":
                expect(a > 0 and 1 <= d <= 120, "invalid")
                expect(self.exposure(k) <= a, "exposure")
                v.update(Amount=a, Day=d)
            elif op == "partner":
                return row(
                    k,
                    v["Kind"],
                    v["Status"],
                    v["Amount"],
                    v["Day"],
                    self.exposure(k),
                    sum(self.outstanding(k)[1:4]),
                )
            elif op == "aging":
                return row(k, *self.outstanding(k))
            else:
                ordered = sum(
                    x["Units"]
                    for x in self.awards.values()
                    if x["Vendor"] == k and not x["Terminated"]
                )
                lots = [
                    x
                    for x in self.goods.values()
                    if x["Status"] == "stocked" and self.awards[x["Ref"]]["Vendor"] == k
                ]
                received = sum(x["Units"] for x in lots)
                return row(
                    k,
                    received,
                    sum(x["Units"] for x in lots if x["Late"]),
                    sum(x["Units"] * x["Late"] for x in lots),
                    ordered - received,
                )
        elif op == "terms":
            new(self.frames, k)
            expect(get(vendor, r)["Status"] == "active", "suspended")
            expect(
                1 <= a <= 100000 and u > 0 and 0 <= t <= 5000 and d >= self.today,
                "invalid",
            )
            self.frames[k] = dict(c, Tax=t, Status="active")
        elif op in ("agreement", "rescind"):
            frame = get(self.frames, k)
            if op == "agreement":
                return row(
                    k,
                    *(frame[x] for x in "Ref SKU Amount Units Tax Day Status".split()),
                )
            expect(frame["Status"] == "active")
            frame["Status"] = "rescinded"
        elif op == "plan":
            new(self.plans, k)
            expect(0 <= u < a, "invalid")
            expect(
                all((v["Site"], v["SKU"]) != (site, sku) for v in self.plans.values()),
                "duplicate",
            )
            self.plans[k] = dict(c, Units=u, Free=0, Recommended=0, Observed=0)
        elif op in ("survey", "forecast"):
            p = get(self.plans, k)
            if op == "forecast":
                return row(
                    k,
                    *(
                        p[x]
                        for x in "Site SKU Units Amount Free Recommended Observed".split()
                    ),
                )
            data = call(c, "warehouse", "stock", Site=p["Site"], SKU=p["SKU"])[
                p["SKU"]
            ].split(":")
            expect(data[-1] == "open", "frozen")
            free = int(data[0]) - int(data[1])
            p.update(
                Free=free,
                Observed=self.today,
                Recommended=min(p["Amount"] - free, int(data[4]))
                if free <= p["Units"]
                else 0,
            )
        elif op == "solicit":
            new(self.tenders, k)
            p = get(self.plans, r)
            expect(p["Observed"] == self.today, "stale")
            expect(0 < u <= p["Recommended"] and d > self.today, "invalid")
            p["Recommended"] -= u
            self.tenders[k] = dict(c, Status="bidding", Winner="-")
        elif op == "bid":
            new(self.bids, k)
            tender = get(self.tenders, r)
            expect(tender["Status"] == "bidding")
            f = get(self.frames, key)
            expect(f["SKU"] == self.plans[tender["Ref"]]["SKU"], "mismatch")
            expect(f["Status"] == "active" and self.today <= f["Day"], "expired")
            expect(vendor[f["Ref"]]["Status"] == "active", "suspended")
            expect(self.today <= tender["Day"], "late")
            expect(
                tender["Units"] % f["Units"] == 0
                and 1 <= a <= f["Amount"]
                and d > tender["Day"],
                "invalid",
            )
            expect(
                all(
                    x["Ref"] != r or self.frames[x["Key"]]["Ref"] != f["Ref"]
                    for x in self.bids.values()
                ),
                "duplicate",
            )
            self.bids[k] = c.copy()
        elif op == "rank":
            return row(k, *self.rank(k))
        elif op == "award":
            new(self.awards, k)
            tender = get(self.tenders, r)
            expect(tender["Status"] == "bidding")
            expect(self.today > tender["Day"], "early")
            expect(actor != tender["Actor"], "forbidden")
            q, v, gross, tax, arrival = self.rank(r)
            self.awards[k] = dict(
                c,
                Vendor=v,
                Quote=q,
                Units=tender["Units"],
                Gross=gross,
                Tax=tax,
                Arrival=arrival,
                Days=vendor[v]["Day"],
                Terminated=False,
            )
            tender.update(Status="awarded", Winner=q)
        elif op in ("withdraw", "tender"):
            tender = get(self.tenders, k)
            if op == "tender":
                return row(
                    k, *(tender[x] for x in "Ref Units Day Actor Status Winner".split())
                )
            expect(tender["Status"] == "bidding")
            expect(actor == tender["Actor"], "forbidden")
            tender["Status"] = "withdrawn"
            self.plans[tender["Ref"]].update(Free=0, Recommended=0, Observed=0)
        elif op in ("purchase", "terminate"):
            p = get(self.awards, k)
            stats = self.metrics(k)
            state = (
                "terminated"
                if p["Terminated"]
                else "complete"
                if stats[3] == p["Units"]
                else "delivered"
                if stats[1] == p["Units"]
                else "ordered"
            )
            if op == "purchase":
                return row(
                    k,
                    *(p[x] for x in "Vendor Quote Units Gross Tax Arrival".split()),
                    state,
                    *stats,
                )
            expect(state == "ordered" and stats[0] == 0)
            expect(actor == p["Actor"], "forbidden")
            p["Terminated"] = True
        elif op == "slot":
            new(self.slots, k)
            expect(d >= self.today and u > 0, "invalid")
            expect(
                all((v["Site"], v["Day"]) != (site, d) for v in self.slots.values()),
                "duplicate",
            )
            self.slots[k] = dict(c, Remaining=u)
        elif op == "window":
            p = get(self.slots, k)
            return row(k, p["Site"], p["Day"], p["Units"], p["Remaining"])
        elif op == "book":
            new(self.goods, k)
            p = get(self.awards, r)
            planned, received, _, _ = self.metrics(r)
            expect(not p["Terminated"] and received < p["Units"])
            slot = get(self.slots, key)
            plan = self.plans[self.tenders[p["Ref"]]["Ref"]]
            expect(slot["Site"] == plan["Site"], "mismatch")
            expect(slot["Day"] >= self.today, "late")
            expect(u > 0, "invalid")
            expect(planned + u <= p["Units"], "shortage")
            expect(slot["Remaining"] >= u, "capacity")
            slot["Remaining"] -= u
            tax = (
                p["Tax"] * (planned + u) // p["Units"]
                - p["Tax"] * planned // p["Units"]
            )
            self.goods[k] = dict(
                c,
                Amount=tax + u * self.bids[p["Quote"]]["Amount"],
                Tax=tax,
                Status="scheduled",
                Arrived=0,
                Late=0,
                Clerk="-",
                Checker="-",
                Site=slot["Site"],
                SKU=plan["SKU"],
            )
        elif op in ("inbound", "arrive", "accept", "putaway"):
            lot = get(self.goods, k)
            p = self.awards[lot["Ref"]]
            if op == "inbound":
                return row(
                    k,
                    *(
                        lot[x]
                        for x in "Ref Key Units Amount Tax Status Arrived Late Clerk Checker".split()
                    ),
                )
            if op == "arrive":
                expect(lot["Status"] == "scheduled")
                expect(self.today >= self.slots[lot["Key"]]["Day"], "early")
                expect(actor != p["Actor"], "forbidden")
                lot.update(
                    Arrived=self.today,
                    Clerk=actor,
                    Status="received",
                    Late=max(0, self.today - p["Arrival"]),
                )
            elif op == "accept":
                expect(lot["Status"] == "received")
                expect(actor != lot["Clerk"], "forbidden")
                lot.update(Checker=actor, Status="cleared")
            else:
                if lot["Status"] == "stocked":
                    return
                expect(lot["Status"] == "cleared")
                try:
                    call(
                        c,
                        "warehouse",
                        "receive",
                        ID="P:" + k,
                        Site=lot["Site"],
                        SKU=lot["SKU"],
                        Units=lot["Units"],
                    )
                except Reject as e:
                    if str(e) != "duplicate":
                        raise
                lot["Status"] = "stocked"
        elif op == "invoice":
            new(self.bills, k)
            lot = get(self.goods, r)
            expect(lot["Status"] == "stocked")
            expect(all(v["Ref"] != r for v in self.bills.values()), "duplicate")
            expect(a > 0 and 0 <= t <= a, "invalid")
            exact = (lot["Amount"], lot["Tax"]) == (a, t)
            self.bills[k] = dict(
                c,
                Tax=t,
                Due=self.today + self.awards[lot["Ref"]]["Days"],
                Status="pending" if exact else "disputed",
                Resolver="-",
                Approver="-",
                PaidDay=0,
            )
        elif op in ("resolve", "bill", "approve", "remit", "clear"):
            b = get(self.bills, k)
            lot = self.goods[b["Ref"]]
            status = b["Status"]
            if op == "bill":
                return row(
                    k,
                    *(
                        b[x]
                        for x in "Ref Amount Tax Due Status Actor Resolver Approver PaidDay".split()
                    ),
                )
            if op == "resolve":
                expect(status == "disputed")
                expect(actor != b["Actor"], "forbidden")
                expect((a, t) == (lot["Amount"], lot["Tax"]), "mismatch")
                b.update(Resolver=actor, Status="pending")
            elif op == "approve":
                expect(status == "pending")
                expect(
                    actor
                    not in (
                        b["Actor"],
                        b["Resolver"],
                        lot["Clerk"],
                        self.awards[lot["Ref"]]["Actor"],
                    ),
                    "forbidden",
                )
                b.update(Approver=actor, Status="approved")
            elif op == "remit":
                if status in ("sent", "paid"):
                    return
                expect(status == "approved")
                try:
                    call(
                        c,
                        "merchant",
                        "payout",
                        ID="P:" + k,
                        Amount=lot["Amount"],
                        Actor=b["Approver"],
                    )
                except Reject as e:
                    if str(e) != "duplicate":
                        raise
                b["Status"] = "sent"
            else:
                if status == "paid":
                    return
                expect(status == "sent")
                fields = call(c, "merchant", "payment", ID="P:" + k)["P:" + k].split(
                    ":"
                )
                expect(fields[4] == "settled", "waiting")
                expect(
                    fields[0] == "payout"
                    and int(fields[2]) == lot["Amount"]
                    and fields[5] == b["Approver"],
                    "disputed",
                )
                b.update(Status="paid", PaidDay=self.today)
        else:
            raise Reject("unknown")
