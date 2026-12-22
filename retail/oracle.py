"""Reference state machine. Model transactions on copied relations, without Go types or implementations."""

from collections import Counter
from copy import deepcopy
from graphlib import CycleError, TopologicalSorter
from types import SimpleNamespace

from .market import Market, require
from .exports import SCALES

GROUPS = [
    {"service": "warrant validate replace withdraw"},
    {
        "credit": "terms suspend rate",
        "quotation": "offer revoke bill",
        "treasury": "deposit statement closebooks",
        "receivables": "match unmatch dispute chase forgive",
    },
    {
        "warehousing": "depot pause inbound count isolate",
        "distribution": "move arrive divert",
        "spares": "pick releasepick dispatch",
        "returns": "rma receiveback dispose recall",
        "demand": "policy forecast",
    },
    {
        "mandates": "grant delegate rescind",
        "supply": "vendor blacklist source award tender abandon unload reconcile",
        "fabrication": "component removecomponent plan startjob abortjob complete tracebatch",
        "clearing": "batch attach detach certify",
        "transmission": "enqueue lease ack nack reap replay",
        "consolidation": "audit",
    },
]
HANDLER = {
    op: i for i, g in enumerate(GROUPS) for ops in g.values() for op in ops.split()
}
FIELDS = [
    "Warranties",
    "Terms Rates Offers Invoices Receipts Allocations Statements",
    "Depots Bins Moves Picks RMAs Recalls Policies Forecasts",
    "Grants Vendors Contracts Parts Jobs Traces Batches Messages Snapshots",
]
INPUT = (
    dict.fromkeys("Key Ref From To ID Customer SKU Currency Actor Role".split(), "")
    | dict.fromkeys("Amount Rate Units Day Limit Version".split(), 0)
    | {"Active": False}
)


class Rejection(Exception):
    pass


def check(ok, code="invalid"):
    if not ok:
        raise Rejection(code)


def get(items, key, state=None):
    check(key in items, "missing")
    record = items[key]
    if state:
        check(record["Status"] in state.split(), "conflict")
    return record


def fresh(items, key):
    check(key)
    check(key not in items, "duplicate")


def money(units, rate, base=100):
    return (units * rate + base // 2) // base


def perms(a):
    check(a, "forbidden")


def fit(a):
    check(a, "capacity")


def same(a):
    check(a, "conflict")


class Network:
    def __init__(self, scale, tables):
        require(scale in SCALES, "unknown scale")
        self.scale = scale
        self.market = Market(scale, tables)
        self.data = {name: {} for row in FIELDS for name in row.split()}
        self.data.update(Counts=[], Journal=[], ClosedThrough=0)

    def observe(self, cmd):
        op = cmd.get("Op", "")
        if op not in HANDLER:
            result = self.market.observe(cmd)
        else:
            result = self.market.observe({"Op": "report"})
            if self.scale == "small" and HANDLER[op] != 0:
                result["Code"] = "unknown_operation"
            else:
                temp = deepcopy(self.data)
                self.d = SimpleNamespace(**temp)
                self.view = result["State"]
                self.now = self.view.get("Day", 0)
                w = SimpleNamespace(**(INPUT | cmd.get("Work", {})))
                try:
                    (self.service, self.finance, self.stock, self.operations)[
                        HANDLER[op]
                    ](op, w)
                    self.data = vars(self.d)
                except Rejection as err:
                    result["Code"] = str(err)
        result["State"].update({k: v for k, v in self.data.items() if v})
        invariants(result["State"])
        return result

    def service(self, op, w):
        db = self.d.Warranties
        if op == "warrant":
            order = get(self.view["Orders"], w.ID, "shipped")
            check(w.Key and w.Actor)
            fresh(db, w.Key)
            check(self.now < w.Day <= 365000)
            used = sum(
                x["Units"]
                for x in db.values()
                if x["Order"] == w.ID and x["Status"] != "void"
            )
            fit(0 < w.Units <= order["Units"] - used)
            db[w.Key] = dict(
                Order=w.ID,
                Clerk=w.Actor,
                Agent="",
                Status="open",
                Units=w.Units,
                Until=w.Day,
            )
        else:
            t = get(
                db,
                w.Key,
                dict(validate="open", replace="approved", withdraw="open approved")[op],
            )
            if op != "withdraw":
                get(self.view["Orders"], t["Order"], "shipped")
            if op == "validate":
                check(self.now <= t["Until"], "expired")
                perms(w.Actor and w.Actor != t["Clerk"])
                t.update(Agent=w.Actor, Status="approved")
            if op == "replace":
                check(t["Units"] == w.Units, "mismatch")
                t["Status"] = "replaced"
            if op == "withdraw":
                t["Status"] = "void"

    def finance(self, op, w):
        d = self.d
        key, party, n = w.Key, w.Customer, w.Amount
        invoices = [b for b in d.Invoices.values() if b["Customer"] == party]
        now = self.now
        if op in ("bill", "deposit", "match", "unmatch", "forgive"):
            check(now >= d.ClosedThrough, "closed")

        def post(**legs):
            require(sum(legs.values()) == 0, "unbalanced")
            d.Journal.append(
                dict(
                    Action=op,
                    Key=key,
                    Day=now,
                    **(
                        dict.fromkeys(
                            "Debtors Bank Holding Income Tax FX Loss".split(), 0
                        )
                        | legs
                    ),
                )
            )

        def rate():
            c = d.Terms[party]["Currency"]
            return 100 if c == "USD" else get(d.Rates, c)

        if op == "terms":
            check(self.view["Customers"].get(party), "inactive")
            check(
                w.Currency in ("USD", "EUR", "GBP")
                and 1 <= w.Limit <= 10**9
                and 1 <= w.Day <= 90
                and 0 <= w.Rate <= 2500
            )
            prior = d.Terms.get(party, {})
            same(prior.get("Currency", w.Currency) == w.Currency)
            fit(sum(i["Open"] for i in invoices) <= w.Limit)
            d.Terms[party] = dict(
                Currency=w.Currency,
                Limit=w.Limit,
                Days=w.Day,
                TaxRate=w.Rate,
                Frozen=prior.get("Frozen", False),
            )
        elif op == "suspend":
            t = get(d.Terms, party)
            same(t["Frozen"] != w.Active)
            t["Frozen"] = w.Active
        elif op == "rate":
            check(w.Currency in ("EUR", "GBP") and 1 <= w.Rate <= 1000)
            d.Rates[w.Currency] = w.Rate
        elif op == "offer":
            terms = get(d.Terms, party)
            same(get(self.view["Orders"], w.ID, "shipped")["Customer"] == party)
            fresh(d.Offers, key)
            check(1 <= n <= 10**6 and now <= w.Day <= 365000 and 0 <= w.Rate <= 5000)
            net = n - money(n, w.Rate, 10000)
            d.Offers[key] = dict(
                Customer=party,
                Order=w.ID,
                Status="quoted",
                Net=net,
                Tax=money(net, terms["TaxRate"], 10000),
                Until=w.Day,
                Rate=rate(),
            )
        elif op == "revoke":
            get(d.Offers, key, "quoted")["Status"] = "revoked"
        elif op == "bill":
            o = get(d.Offers, key, "quoted")
            check(now <= o["Until"], "expired")
            party = o["Customer"]
            terms = d.Terms[party]
            check(not terms["Frozen"] and self.view["Customers"][party], "inactive")
            get(self.view["Orders"], o["Order"], "shipped")
            balances = [
                v for v in d.Invoices.values() if v["Customer"] == party and v["Open"]
            ]
            check(all(i["Due"] >= now for i in balances), "overdue")
            gross = o["Net"] + o["Tax"]
            fit(gross + sum(i["Open"] for i in balances) <= terms["Limit"])
            o["Status"] = "billed"
            d.Invoices[key] = dict(
                Customer=party,
                Open=gross,
                Due=now + terms["Days"],
                Notices=0,
                Last=0,
                Disputed=False,
                Written=False,
            )
            value, tax = money(gross, o["Rate"]), money(o["Tax"], o["Rate"])
            post(Debtors=value, Tax=-tax, Income=tax - value)
        elif op == "deposit":
            get(d.Terms, party)
            fresh(d.Receipts, key)
            check(1 <= n <= 10**7)
            d.Receipts[key] = dict(Customer=party, Amount=n, Free=n, Rate=rate())
            post(Bank=money(n, rate()), Holding=-money(n, rate()))
        elif op == "match":
            fresh(d.Allocations, key)
            b = get(d.Invoices, w.Ref)
            r = get(d.Receipts, w.From)
            check(b["Customer"] == r["Customer"], "mismatch")
            same(not b["Disputed"])
            fit(0 < n <= min(b["Open"], r["Free"]))

            def consume(row, field, fx):
                before = money(row[field], fx)
                row[field] -= n
                return before - money(row[field], fx)

            debt = consume(b, "Open", d.Offers[w.Ref]["Rate"])
            cash = consume(r, "Free", r["Rate"])
            d.Allocations[key] = dict(
                Invoice=w.Ref,
                Receipt=w.From,
                Amount=n,
                Debt=debt,
                Cash=cash,
                Reversed=False,
            )
            post(Debtors=-debt, Holding=cash, FX=debt - cash)
        elif op == "unmatch":
            a = get(d.Allocations, key)
            b = d.Invoices[a["Invoice"]]
            same(not b["Written"] and not a["Reversed"])
            related = [
                k
                for k, row in d.Allocations.items()
                if not row["Reversed"]
                and (row["Invoice"] == a["Invoice"] or row["Receipt"] == a["Receipt"])
            ]
            check(related[-1] == key, "sequence")
            a["Reversed"] = True
            b["Open"] += a["Amount"]
            d.Receipts[a["Receipt"]]["Free"] += a["Amount"]
            post(Debtors=a["Debt"], Holding=-a["Cash"], FX=a["Cash"] - a["Debt"])
        elif op == "statement":
            fresh(d.Statements, key)
            r = get(d.Receipts, w.Ref)
            same(w.Ref not in d.Statements.values())
            check(n == money(r["Amount"], r["Rate"]), "mismatch")
            d.Statements[key] = w.Ref
        elif op == "closebooks":
            check(d.ClosedThrough < w.Day <= now + 1)
            check(set(d.Receipts) == set(d.Statements.values()), "unmatched")
            same(not any(i["Disputed"] for i in d.Invoices.values()))
            d.ClosedThrough = w.Day
        else:
            b = get(d.Invoices, key)
            same(b["Open"] > 0)
            if op == "dispute":
                same(w.Active != b["Disputed"])
                b["Disputed"] = w.Active
            else:
                same(not b["Disputed"])
                if op == "chase":
                    check(now > b["Due"], "early")
                    check(now != b["Last"], "duplicate")
                    b.update(Last=now, Notices=b["Notices"] + 1)
                elif op == "forgive":
                    same(b["Notices"] >= 2)
                    perms(w.Role == "manager" and w.Actor)
                    loss = money(b["Open"], d.Offers[key]["Rate"])
                    post(Debtors=-loss, Loss=loss)
                    b.update(Written=True, Open=0)
                else:
                    raise AssertionError(op)

    def usable(self, b):
        return not b["Blocked"] and self.now < b["Expires"]

    def room(self, site, units):
        physical = sum(b["OnHand"] for b in self.d.Bins.values() if b["Site"] == site)
        inbound = sum(
            m["Units"]
            for m in self.d.Moves.values()
            if m["To"] == site and m["Status"] == "transit"
        )
        fit(physical + inbound + units <= self.d.Depots[site]["Limit"])

    def reserve(self, site, sku, n):
        lines = []
        for key, b in sorted(
            self.d.Bins.items(), key=lambda item: (item[1]["Expires"], item[0])
        ):
            if b["SKU"] == sku and b["Site"] == site and self.usable(b):
                quantity = min(n, b["OnHand"] - b["Held"])
                if quantity:
                    lines.append(dict(Bin=key, Units=quantity, Cost=b["Cost"]))
                    b["Held"] += quantity
                    n -= quantity
        fit(n == 0)
        return lines

    def adjust(self, lines, complete):
        for line in lines:
            b = self.d.Bins[line["Bin"]]
            b["Held"] -= line["Units"]
            if complete:
                b["OnHand"] -= line["Units"]

    def impacted(self, keys):
        return sorted(
            k
            for k, p in self.d.Picks.items()
            if p["Status"] == "sent" and {line["Bin"] for line in p["Lines"]} & keys
        )

    def stock(self, op, w):
        d = self.d
        k = w.Key
        n = w.Units
        if op == "depot":
            check(1 <= w.Limit <= 10**6)
            fresh(d.Depots, k)
            d.Depots[k] = dict(Limit=w.Limit, Paused=False)
        elif op == "pause":
            site = get(d.Depots, k)
            same(site["Paused"] != w.Active)
            site["Paused"] = w.Active
        elif op == "inbound":
            same(not get(d.Depots, w.To)["Paused"])
            get(self.view["Products"], w.SKU)
            check(w.Ref)
            fresh(d.Bins, k)
            check(
                1 <= n <= 10**6
                and 1 <= w.Amount <= 10**6
                and self.now < w.Day <= 365000
            )
            self.room(w.To, n)
            d.Bins[k] = dict(
                Site=w.To,
                SKU=w.SKU,
                Batch=w.Ref,
                OnHand=n,
                Held=0,
                Cost=w.Amount,
                Expires=w.Day,
                Blocked=False,
            )
        elif op == "isolate":
            b = get(d.Bins, k)
            same(w.Active != b["Blocked"])
            b["Blocked"] = w.Active
        elif op == "count":
            b = get(d.Bins, k)
            same(not b["Held"])
            check(0 <= n <= 10**6)
            perms(w.Actor)
            self.room(b["Site"], n - b["OnHand"])
            d.Counts.append(
                dict(Bin=k, Actor=w.Actor, Before=b["OnHand"], After=n, Day=self.now)
            )
            b["OnHand"] = n
        elif op == "move":
            fresh(d.Moves, k)
            b = get(d.Bins, w.Ref)
            check(self.usable(b), "blocked")
            same(not get(d.Depots, w.To)["Paused"] and b["Site"] != w.To)
            fit(0 < n <= b["OnHand"] - b["Held"])
            self.room(w.To, n)
            b["OnHand"] -= n
            d.Moves[k] = dict(Bin=w.Ref, To=w.To, Child="", Units=n, Status="transit")
        elif op in ("arrive", "divert"):
            m = get(d.Moves, k, "transit")
            b = d.Bins[m["Bin"]]
            if op == "arrive":
                fresh(d.Bins, w.Ref)
                d.Bins[w.Ref] = dict(b, Site=m["To"], OnHand=m["Units"], Held=0)
                m.update(Child=w.Ref, Status="arrived")
            else:
                self.room(b["Site"], m["Units"])
                b["OnHand"] += m["Units"]
                m["Status"] = "reversed"
        elif op == "pick":
            fresh(d.Picks, k)
            ticket = get(d.Warranties, w.Ref, "approved")
            order = get(self.view["Orders"], ticket["Order"], "shipped")
            same(
                not any(
                    p["Warranty"] == w.Ref and p["Status"] in ("held", "sent")
                    for p in d.Picks.values()
                )
            )
            same(not get(d.Depots, w.From)["Paused"])
            d.Picks[k] = dict(
                Warranty=w.Ref,
                Site=w.From,
                Status="held",
                Lines=self.reserve(w.From, order["SKU"], ticket["Units"]),
                Value=0,
                SentDay=0,
            )
        elif op in ("releasepick", "dispatch"):
            p = get(d.Picks, k, "held")
            if op == "dispatch":
                ticket = get(d.Warranties, p["Warranty"], "replaced")
                get(self.view["Orders"], ticket["Order"], "shipped")
                check(
                    all(self.usable(d.Bins[line["Bin"]]) for line in p["Lines"]),
                    "blocked",
                )
                p.update(Status="sent", SentDay=self.now, Value=value(p))
            else:
                p["Status"] = "released"
            self.adjust(p["Lines"], op == "dispatch")
        elif op == "rma":
            fresh(d.RMAs, k)
            p = get(d.Picks, w.Ref, "sent")
            check(not any(r["Pick"] == w.Ref for r in d.RMAs.values()), "duplicate")
            check(self.now <= p["SentDay"] + 30, "expired")
            d.RMAs[k] = dict(Pick=w.Ref, Status="authorized")
        elif op in ("receiveback", "dispose"):
            r = get(d.RMAs, k, "authorized" if op == "receiveback" else "received")
            p = d.Picks[r["Pick"]]
            for line in p["Lines"]:
                b = d.Bins[line["Bin"]]
                if op == "receiveback":
                    self.room(p["Site"], line["Units"])
                    b["OnHand"] += line["Units"]
                    b["Blocked"] = True
                elif w.Active:
                    check(self.now < b["Expires"], "expired")
                    b["Blocked"] = False
                else:
                    fit(b["OnHand"] - b["Held"] >= line["Units"])
                    b["OnHand"] -= line["Units"]
            r["Status"] = (
                "received"
                if op == "receiveback"
                else "released"
                if w.Active
                else "scrapped"
            )
        elif op == "recall":
            fresh(d.Recalls, k)
            bins = {key for key, b in d.Bins.items() if b["Batch"] == w.Ref}
            check(bins, "missing")
            for name in bins:
                d.Bins[name]["Blocked"] = True
            d.Recalls[k] = dict(
                Batch=w.Ref,
                Units=sum(d.Bins[z]["OnHand"] for z in bins),
                Picks=self.impacted(bins),
            )
        elif op == "policy":
            depot = get(d.Depots, w.From)
            get(self.view["Products"], w.SKU)
            check(k and 0 <= n < w.Limit <= depot["Limit"])
            pair = w.From, w.SKU
            check(
                all(
                    (p["Site"], p["SKU"]) != pair
                    for index, p in d.Policies.items()
                    if index != k
                ),
                "duplicate",
            )
            if k in d.Policies:
                same((d.Policies[k]["Site"], d.Policies[k]["SKU"]) == pair)
            d.Policies[k] = dict(Site=w.From, SKU=w.SKU, Floor=n, Target=w.Limit)
        elif op == "forecast":
            p = get(d.Policies, k)
            check(1 <= w.Day <= 365)
            site, sku = p["Site"], p["SKU"]
            demand = sum(
                line["Units"]
                for pick in d.Picks.values()
                if pick["Status"] == "sent"
                and pick["Site"] == site
                and pick["SentDay"] > self.now - w.Day
                for line in pick["Lines"]
                if d.Bins[line["Bin"]]["SKU"] == sku
            )
            free = sum(
                b["OnHand"] - b["Held"]
                for b in d.Bins.values()
                if b["Site"] == site and b["SKU"] == sku and self.usable(b)
            )
            free += sum(
                m["Units"]
                for m in d.Moves.values()
                if m["To"] == site
                and m["Status"] == "transit"
                and d.Bins[m["Bin"]]["SKU"] == sku
            )
            d.Forecasts[k] = dict(
                Day=self.now,
                Demand=demand,
                Available=free,
                Need=p["Target"] - free if free < p["Floor"] else 0,
                Version=d.Forecasts.get(k, {}).get("Version", 0) + 1,
            )
        else:
            raise AssertionError(op)

    def operations(self, op, w):
        d = self.d
        k = w.Key
        now = self.now

        def lineage(key):
            while key:
                node = d.Grants[key]
                yield node
                key = node["Parent"]

        def active(key):
            return all(not g["Revoked"] and g["Until"] >= now for g in lineage(key))

        def authorize(site, job):
            perms(
                any(
                    (g["Site"], g["Job"], g["Holder"]) == (site, job, w.Actor)
                    and active(name)
                    for name, g in d.Grants.items()
                )
            )

        def exposure(v):
            return sum(
                c["Price"] * c["Units"]
                for c in d.Contracts.values()
                if c["Status"] in ("approved", "ordered") and c["Vendor"] == v
            )

        if op == "grant":
            perms(w.Role == "admin" and w.Actor)
            get(d.Depots, w.From)
            check(
                w.To
                and w.Ref in "planner buyer auditor foreman cashier broker".split()
                and now <= w.Day <= 365000
            )
            fresh(d.Grants, k)
            perms(w.To != w.Actor)
            d.Grants[k] = dict(
                Site=w.From,
                Holder=w.To,
                Job=w.Ref,
                Until=w.Day,
                Parent="",
                Revoked=False,
            )
        elif op == "delegate":
            parent = get(d.Grants, w.Ref)
            perms(parent["Holder"] == w.Actor and active(w.Ref))
            check(w.To)
            fresh(d.Grants, k)
            check(now <= w.Day <= parent["Until"])
            same(w.To not in {g["Holder"] for g in lineage(w.Ref)})
            d.Grants[k] = dict(parent, Holder=w.To, Until=w.Day, Parent=w.Ref)
        elif op == "rescind":
            grant = get(d.Grants, k)
            same(not grant["Revoked"])
            perms(
                w.Actor
                and (
                    w.Role == "admin"
                    or (
                        grant["Parent"]
                        and d.Grants[grant["Parent"]]["Holder"] == w.Actor
                    )
                )
            )
            grant["Revoked"] = True
        elif op in ("vendor", "blacklist"):
            perms(w.Role == "admin" and w.Actor)
            if op == "vendor":
                check(k and 1 <= w.Limit <= 10**9 and 1 <= w.Day <= 365)
                fit(w.Limit >= exposure(k))
                d.Vendors[k] = dict(
                    Limit=w.Limit,
                    Lead=w.Day,
                    Frozen=d.Vendors.get(k, {}).get("Frozen", False),
                )
            else:
                v = get(d.Vendors, k)
                same(v["Frozen"] != w.Active)
                v["Frozen"] = w.Active
        elif op == "source":
            f = get(d.Forecasts, w.Ref)
            authorize(d.Policies[w.Ref]["Site"], "planner")
            v = get(d.Vendors, w.From)
            same(not v["Frozen"])
            fresh(d.Contracts, k)
            check(w.Version == f["Version"], "stale")
            qty = f["Need"] - sum(
                c["Units"]
                for c in d.Contracts.values()
                if c["Policy"] == w.Ref
                and c["Version"] == w.Version
                and c["Status"] != "cancelled"
            )
            fit(qty > 0)
            check(1 <= w.Amount <= 10**6)
            d.Contracts[k] = dict(
                Policy=w.Ref,
                Version=w.Version,
                Vendor=w.From,
                Buyer=w.Actor,
                Officer="",
                External="",
                Bin="",
                Remittance="",
                Status="draft",
                Units=qty,
                Price=w.Amount,
                Due=now + v["Lead"],
                Late=False,
            )
        elif op in ("award", "tender", "abandon", "unload", "reconcile"):
            c = get(d.Contracts, k)
            p = d.Policies[c["Policy"]]
            site = p["Site"]
            authorize(
                site,
                dict(
                    award="buyer",
                    tender="buyer",
                    abandon="planner",
                    unload="auditor",
                    reconcile="cashier",
                )[op],
            )
            get(
                d.Contracts,
                k,
                dict(
                    award="draft",
                    tender="approved",
                    abandon="draft approved",
                    unload="ordered",
                    reconcile="received",
                )[op],
            )
            v = d.Vendors[c["Vendor"]]
            amount = c["Price"] * c["Units"]
            if op == "award":
                perms(c["Buyer"] != w.Actor)
                same(not v["Frozen"])
                check(c["Version"] == d.Forecasts[c["Policy"]]["Version"], "stale")
                fit(exposure(c["Vendor"]) + amount <= v["Limit"])
                c.update(Officer=w.Actor, Status="approved")
            elif op == "tender":
                perms(c["Officer"] == w.Actor)
                same(not v["Frozen"])
                fresh({x["External"] for x in d.Contracts.values()}, w.Ref)
                c.update(External=w.Ref, Status="ordered")
            elif op == "abandon":
                perms(c["Buyer"] == w.Actor)
                c["Status"] = "cancelled"
            elif op == "unload":
                perms(w.Actor not in (c["Buyer"], c["Officer"]))
                fresh(d.Bins, w.Ref)
                check(now < w.Day <= 365000)
                same(not d.Depots[site]["Paused"])
                self.room(site, c["Units"])
                d.Bins[w.Ref] = dict(
                    Site=site,
                    SKU=p["SKU"],
                    Batch=c["External"],
                    OnHand=c["Units"],
                    Held=0,
                    Cost=c["Price"],
                    Expires=w.Day,
                    Blocked=False,
                )
                c.update(Bin=w.Ref, Status="received", Late=now > c["Due"])
            else:
                check(w.Amount == amount, "mismatch")
                fresh(
                    {
                        x["Remittance"]
                        for x in d.Contracts.values()
                        if x["Vendor"] == c["Vendor"]
                    },
                    w.From,
                )
                c.update(Remittance=w.From, Status="settled")
        elif op in ("component", "removecomponent"):
            perms(w.Actor and w.Role == "engineer")
            if op == "removecomponent":
                get(d.Parts, k)
                del d.Parts[k]
                return
            for sku in [w.SKU, w.Ref]:
                get(self.view["Products"], sku)
            check(1 <= w.Units <= 100)
            fresh(d.Parts, k)
            graph = TopologicalSorter()
            for part in d.Parts.values():
                check((part["SKU"], part["Material"]) != (w.SKU, w.Ref), "duplicate")
                graph.add(part["SKU"], part["Material"])
            graph.add(w.SKU, w.Ref)
            try:
                graph.prepare()
            except CycleError:
                raise Rejection("cycle") from None
            d.Parts[k] = dict(SKU=w.SKU, Material=w.Ref, Units=w.Units)
        elif op == "plan":
            authorize(w.From, "planner")
            same(not d.Depots[w.From]["Paused"])
            fresh(d.Jobs, k)
            get(self.view["Products"], w.SKU)
            check(1 <= w.Units <= 10000 and now <= w.Day <= 365000)
            parts = sorted(
                (x["Material"], x["Units"])
                for x in d.Parts.values()
                if x["SKU"] == w.SKU
            )
            check(parts, "incomplete")
            lines = [
                line
                for sku, qty in parts
                for line in self.reserve(w.From, sku, w.Units * qty)
            ]
            d.Jobs[k] = dict(
                Site=w.From,
                SKU=w.SKU,
                Planner=w.Actor,
                Operator="",
                Output="",
                Status="scheduled",
                Lines=lines,
                Units=w.Units,
                Due=w.Day,
                Value=0,
            )
        elif op in ("abortjob", "startjob", "complete"):
            j = get(d.Jobs, k)
            authorize(j["Site"], "planner" if op == "abortjob" else "foreman")
            get(
                d.Jobs,
                k,
                dict(
                    abortjob="scheduled running",
                    startjob="scheduled",
                    complete="running",
                )[op],
            )
            bins = [d.Bins[line["Bin"]] for line in j["Lines"]]
            if op == "abortjob":
                self.adjust(j["Lines"], False)
                j["Status"] = "aborted"
            elif op == "startjob":
                perms(j["Planner"] != w.Actor)
                check(now >= j["Due"], "early")
                check(all(map(self.usable, bins)), "blocked")
                j.update(Status="running", Operator=w.Actor)
            else:
                perms(j["Operator"] == w.Actor)
                fresh(d.Bins, w.Ref)
                check(all(map(self.usable, bins)), "blocked")
                check(
                    0 <= w.Amount <= 10**6
                    and now < w.Day <= min(b["Expires"] for b in bins)
                )
                total = value(j) + w.Amount
                price = -(-total // j["Units"])
                fit(price <= 10**6)
                self.adjust(j["Lines"], True)
                j.update(Status="finished", Value=total, Output=w.Ref)
                d.Bins[w.Ref] = dict(
                    Site=j["Site"],
                    SKU=j["SKU"],
                    Batch=k,
                    OnHand=j["Units"],
                    Held=0,
                    Cost=price,
                    Expires=w.Day,
                    Blocked=False,
                )
        elif op == "tracebatch":
            get(d.Bins, w.Ref)
            fresh(d.Traces, k)
            reached = {w.Ref}
            while True:
                n = len(reached)
                reached.update(
                    m["Child"]
                    for m in d.Moves.values()
                    if m["Status"] == "arrived" and m["Bin"] in reached
                )
                reached.update(
                    j["Output"]
                    for j in d.Jobs.values()
                    if j["Status"] == "finished"
                    and any(line["Bin"] in reached for line in j["Lines"])
                )
                if len(reached) == n:
                    break
            for key in reached:
                d.Bins[key]["Blocked"] = True
            d.Traces[k] = dict(
                Origin=w.Ref, Bins=sorted(reached), Picks=self.impacted(reached)
            )
        elif op == "batch":
            authorize(w.From, "cashier")
            fresh(d.Batches, k)
            d.Batches[k] = dict(
                Site=w.From, Clerk=w.Actor, Auditor="", Status="open", Refs=[], Value=0
            )
        elif op in ("attach", "detach", "certify"):
            b = get(d.Batches, k)
            authorize(b["Site"], "auditor" if op == "certify" else "cashier")
            same(b["Status"] == "open")
            if op == "certify":
                perms(w.Actor != b["Clerk"])
                check(b["Refs"], "incomplete")
                check(w.Amount == b["Value"], "mismatch")
                b.update(Status="sealed", Auditor=w.Actor)
            else:
                perms(w.Actor == b["Clerk"])
                if op == "attach":
                    get(d.Statements, w.Ref)
                    check(
                        not any(w.Ref in row["Refs"] for row in d.Batches.values()),
                        "duplicate",
                    )
                    b["Refs"].append(w.Ref)
                else:
                    check(w.Ref in b["Refs"], "missing")
                    b["Refs"].remove(w.Ref)
                b["Value"] = sum(
                    money(r["Amount"], r["Rate"])
                    for key in b["Refs"]
                    for r in [d.Receipts[d.Statements[key]]]
                )
        elif op == "enqueue":
            b = get(d.Batches, w.Ref)
            authorize(b["Site"], "broker")
            same(b["Status"] == "sealed")
            fresh(d.Messages, k)
            b["Status"] = "queued"
            d.Messages[k] = dict(
                Batch=w.Ref,
                Owner="",
                Remote="",
                Status="ready",
                Due=now,
                Until=0,
                Attempts=0,
            )
        elif op in ("lease", "replay", "ack", "nack", "reap"):
            m = get(d.Messages, k)
            b = d.Batches[m["Batch"]]
            authorize(b["Site"], "auditor" if op == "replay" else "broker")
            same(m["Status"] == {"lease": "ready", "replay": "dead"}.get(op, "leased"))
            if op == "lease":
                check(now >= m["Due"], "early")
                m.update(
                    Owner=w.Actor,
                    Until=now + 2,
                    Attempts=m["Attempts"] + 1,
                    Status="leased",
                )
            elif op == "replay":
                perms(w.Actor != b["Clerk"])
                m.update(Status="ready", Due=now)
            else:
                if op == "reap":
                    check(now >= m["Until"], "early")
                else:
                    perms(w.Actor == m["Owner"])
                    check(w.Version == m["Attempts"], "stale")
                    check(now < m["Until"], "expired")
                m.update(Owner="", Until=0)
                if op == "ack":
                    fresh({other["Remote"] for other in d.Messages.values()}, w.Ref)
                    m.update(Remote=w.Ref, Status="delivered")
                    b["Status"] = "exported"
                else:
                    m.update(
                        Due=now + m["Attempts"],
                        Status="ready" if m["Attempts"] % 3 else "dead",
                    )
        elif op == "audit":
            site = w.From
            authorize(site, "auditor")
            fresh(d.Snapshots, k)
            d.Snapshots[k] = dict(
                Site=site,
                Day=now,
                Stock=sum(
                    b["OnHand"] * b["Cost"]
                    for b in d.Bins.values()
                    if b["Site"] == site
                ),
                Committed=sum(
                    c["Price"] * c["Units"]
                    for c in d.Contracts.values()
                    if c["Status"] in ("approved", "ordered")
                    and d.Policies[c["Policy"]]["Site"] == site
                ),
                WIP=sum(
                    value(j)
                    for j in d.Jobs.values()
                    if j["Status"] == "running" and j["Site"] == site
                ),
                Exported=sum(
                    b["Value"]
                    for b in d.Batches.values()
                    if b["Status"] == "exported" and b["Site"] == site
                ),
                Pending=sum(
                    m["Status"] != "delivered" and d.Batches[m["Batch"]]["Site"] == site
                    for m in d.Messages.values()
                ),
                Debt=sum(e["Debtors"] for e in d.Journal),
            )
        else:
            raise AssertionError(op)


def value(record):
    return sum(line["Cost"] * line["Units"] for line in record["Lines"])


def invariants(state):
    def rows(k):
        return state.get(k, {}).values()

    entries = state.get("Journal", [])
    for entry in entries:
        require(
            sum(v for k, v in entry.items() if k not in ("Key", "Action", "Day")) == 0,
            "posting balance",
        )
    require(
        sum(e["Debtors"] for e in entries)
        == sum(
            money(i["Open"], state["Offers"][k]["Rate"])
            for k, i in state.get("Invoices", {}).items()
        ),
        "receivables",
    )
    require(
        -sum(e["Holding"] for e in entries)
        == sum(money(r["Free"], r["Rate"]) for r in rows("Receipts")),
        "unapplied cash",
    )
    reserved = Counter()
    for job in [*rows("Jobs"), *rows("Picks")]:
        if job["Status"] in ("scheduled", "running", "held"):
            for line in job["Lines"]:
                reserved[line["Bin"]] += line["Units"]
    occupancy = Counter()
    for k, b in state.get("Bins", {}).items():
        require(0 <= b["Held"] == reserved[k] <= b["OnHand"], "stock balance")
        occupancy[b["Site"]] += b["OnHand"]
    for m in rows("Moves"):
        if m["Status"] == "transit":
            occupancy[m["To"]] += m["Units"]
    require(
        all(0 <= n <= state["Depots"][site]["Limit"] for site, n in occupancy.items()),
        "depot limit",
    )
    deliveries = [m["Remote"] for m in rows("Messages") if m["Remote"]]
    require(len(deliveries) == len(set(deliveries)), "duplicate delivery")
    for b in rows("Batches"):
        require(
            b["Value"]
            == sum(
                money(r["Amount"], r["Rate"])
                for k in b["Refs"]
                for r in [state["Receipts"][state["Statements"][k]]]
            ),
            "batch total",
        )


def trace(scale, tables, seq):
    m = Network(scale, tables)
    prior = m.observe({"Op": "report"})["State"]
    result = []
    for cmd in seq:
        out = m.observe(cmd)
        if out["Code"] != "ok":
            require(out["State"] == prior, "rejection changed state")
        prior = out["State"]
        result.append(out)
    return result
