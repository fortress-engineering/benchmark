"""External command ledger. No Go code, competitor layout or subject tests."""

import json
from collections import Counter
from copy import deepcopy

from edition2.checkpoints import require
from evaluation.model import Ledger

SUPPLY = {
    "purchase": "buyer",
    "authorize": "manager",
    "void": "manager",
    "receive": "receiving",
    "grade": "quality",
    "invoice": "payables",
    "settle": "treasury",
}
ACTIVATION = {
    **dict.fromkeys(SUPPLY, 3),
    "route": 1,
    "pack": 1,
    "unpack": 1,
    "claim": 2,
    "approve": 2,
    "deny": 2,
    "redeem": 2,
    "interpret": 3,
    "countersign": 3,
    "budget": 3,
    "inspect": 3,
    "recover": 3,
}
BASE = {
    "Op",
    "ID",
    "SKU",
    "Customer",
    "Price",
    "Units",
    "Active",
    "Declined",
    "Day",
    "Failed",
}


def directory(files):
    tables = {}
    for path, raw in files.items():
        if not path.endswith(".json"):
            continue
        _, _, kind, name = path.split("/")
        rows = json.loads(raw)
        key = name[:-5]
        if kind == "subdivision":
            for area, obj in rows["subdivisions"].items():
                label = obj.get("name") if isinstance(obj, dict) else None
                tables[kind, key, rows["country_code"], area] = label or area
        else:
            for code, obj in rows.items():
                tables[kind, key, code] = obj["name"] if kind == "currency" else obj
    return tables


class Market:
    def __init__(self, level, tables):
        self.level, self.tables = level, tables
        self.core = Ledger()
        self.data = {
            key: {}
            for key in (
                "Routes",
                "Parcels",
                "Claims",
                "Budgets",
                "Languages",
                "Inspections",
                "Purchases",
                "Lots",
            )
        }

    def observe(self, cmd):
        op = cmd.get("Op")
        before = deepcopy(self.data)
        if op in ACTIVATION:
            code = "unknown_operation"
            if self.level >= ACTIVATION[op]:
                code = self.inbound(**cmd) if op in SUPPLY else self.apply(**cmd)
            view = self.core.observe(dict(Op="report"))
            view["Code"] = code
        else:
            key = cmd.get("ID", "")
            order = self.core.orders.get(key, {})
            if (
                op == "ship"
                and order.get("Status") == "paid"
                and key not in self.core.holds
                and key in self.data["Routes"]
                and order["Units"] != self.counts()[key]
            ):
                view = self.core.observe(dict(Op="report"))
                view["Code"] = "incomplete"
            else:
                view = self.core.observe({k: v for k, v in cmd.items() if k in BASE})
        require(view["Code"] == "ok" or self.data == before, "oracle failed atomicity")
        view["State"].update(deepcopy({k: v for k, v in self.data.items() if v}))
        return view

    def inbound(
        self,
        Op,
        Actor="",
        Role="",
        SKU="",
        Supplier="",
        PO="",
        Price=0,
        Units=0,
        Amount=0,
        Bill="",
        Lot="",
        **ignore,
    ):
        orders, lots = self.data["Purchases"], self.data["Lots"]
        if not Actor:
            return "forbidden"
        if Op != "purchase" and PO not in orders:
            return "unknown_purchase"
        if Role != SUPPLY[Op]:
            return "forbidden"
        if Op == "purchase":
            if SKU not in self.core.prices:
                return "unknown_product"
            if (
                not PO
                or not Supplier
                or not 1 <= Price <= 1000000
                or not 1 <= Units <= 1000000
            ):
                return "invalid"
            if PO in orders:
                return "duplicate"
            orders[PO] = dict(
                SKU=SKU,
                Supplier=Supplier,
                Buyer=Actor,
                Approver="",
                Bill="",
                Status="draft",
                Price=Price,
                Units=Units,
                Received=0,
                Accepted=0,
                Rejected=0,
                Invoiced=0,
            )
            return "ok"
        p = orders[PO]
        stage = p["Status"]
        if Op in ("authorize", "void"):
            if p["Buyer"] == Actor:
                return "forbidden"
            if stage != "draft" and not (
                Op == "void" and stage == "approved" and p["Received"] == 0
            ):
                return "conflict"
            p.update(Approver=Actor, Status="approved" if Op == "authorize" else "void")
        elif Op == "receive":
            if stage != "approved":
                return "conflict"
            if not Lot or not 1 <= Units <= p["Units"] - p["Received"]:
                return "invalid"
            if Lot in lots:
                return "duplicate"
            lots[Lot] = dict(
                PO=PO, Units=Units, Accepted=0, Inspector="", Receiver=Actor
            )
        elif Op == "grade":
            row = lots.get(Lot)
            if not row or row["PO"] != PO:
                return "unknown_lot"
            if Actor == row["Receiver"]:
                return "forbidden"
            if row["Inspector"]:
                return "conflict"
            if not 0 <= Units <= row["Units"]:
                return "invalid"
            if self.core.receipts[p["SKU"]] + Units > 1000000:
                return "capacity"
            self.core.receipts[p["SKU"]] += Units
            row.update(Inspector=Actor, Accepted=Units)
        elif Op == "invoice":
            if stage != "graded":
                return "conflict"
            if not Bill or Amount != p["Accepted"] * p["Price"]:
                return "mismatch"
            if any(
                o["Supplier"] == p["Supplier"] and o["Bill"] == Bill
                for o in orders.values()
            ):
                return "duplicate"
            p.update(Status="invoiced", Invoiced=Amount, Bill=Bill)
        else:
            if Actor in (p["Buyer"], p["Approver"]):
                return "forbidden"
            if stage != "invoiced":
                return "conflict"
            p["Status"] = "settled"
        if Op in ("receive", "grade"):
            arrivals = [r for r in lots.values() if r["PO"] == PO]
            p["Received"] = sum(arrival["Units"] for arrival in arrivals)
            p["Accepted"] = sum(arrival["Accepted"] for arrival in arrivals)
            p["Rejected"] = sum(
                arrival["Units"] - arrival["Accepted"]
                for arrival in arrivals
                if arrival["Inspector"]
            )
            if p["Rejected"] + p["Accepted"] == p["Units"]:
                p["Status"] = "graded"
        return "ok"

    def counts(self):
        packed = Counter()
        for p in self.data["Parcels"].values():
            packed[p["ID"]] += p["Units"]
        return packed

    def apply(
        self,
        Op,
        ID="",
        Parcel="",
        Units=0,
        Country="",
        Book="",
        Region="",
        Locale="",
        Currency="",
        Case="",
        Actor="",
        Role="",
        Language="",
        Points=0,
        **unused,
    ):
        d = self.data
        routes, parcels, claims, limits, inspections = [
            d[k] for k in ("Routes", "Parcels", "Claims", "Budgets", "Inspections")
        ]
        o = self.core.orders.get(ID)
        stage = o and o["Status"]
        if Op in ("route", "pack", "unpack", "claim", "inspect") and not o:
            return "unknown_order"
        if Op in ("route", "pack", "unpack"):
            if stage != "paid":
                return "conflict"
            if Op == "route":
                if self.counts()[ID]:
                    return "conflict"
                label = self.tables.get(("country", Locale, Country))
                area = self.tables.get(
                    ("subdivision", Book or Country, Country, Region)
                )
                if not label or not area:
                    return "destination"
                routes[ID] = dict(
                    Country=Country, Region=Region, Label=label, Area=area
                )
            else:
                if ID not in routes:
                    return "unrouted"
                if not Parcel:
                    return "invalid"
                if Op == "pack":
                    if Parcel in parcels:
                        return "duplicate"
                    if not 0 < Units <= o["Units"] - self.counts()[ID]:
                        return "capacity"
                    parcels[Parcel] = dict(ID=ID, Units=Units)
                else:
                    if parcels.get(Parcel, {}).get("ID") != ID:
                        return "unknown_parcel"
                    del parcels[Parcel]
            return "ok"
        if Op == "inspect":
            if stage != "returned":
                return "conflict"
            if not Actor or Role != "quality":
                return "forbidden"
            if ID in inspections:
                return "duplicate"
            if not 0 <= Units <= o["Units"]:
                return "invalid"
            inspections[ID] = dict(Inspector=Actor, Damaged=Units, Recovered=0)
            return "ok"
        if Op == "recover":
            if ID not in inspections:
                return "unknown_inspection"
            row = inspections[ID]
            if not Actor or Role != "supplier" or Actor == row["Inspector"]:
                return "forbidden"
            if not 0 < Units <= row["Damaged"] - row["Recovered"]:
                return "capacity"
            row["Recovered"] += Units
            return "ok"
        exposure, market = Counter(), Counter()
        for x in claims.values():
            if x["Status"] != "denied":
                exposure[x["ID"]] += x["Points"]
                market[routes[x["ID"]]["Country"]] += x["Points"]
        if Op == "budget":
            if Role != "treasury" or not Actor:
                return "forbidden"
            if (
                not self.tables.get(("country", "en", Country))
                or not 1 <= Points <= 10**9
            ):
                return "invalid"
            if Points < market[Country]:
                return "capacity"
            limits[Country] = Points
            return "ok"
        if Op == "claim":
            if stage not in ("returned", "shipped"):
                return "conflict"
            if ID not in routes:
                return "unrouted"
            if not Actor or not Case or Points < 1:
                return "invalid"
            if Case in claims:
                return "duplicate"
            currency = self.tables.get(("currency", Locale, Currency))
            if not currency:
                return "denomination"
            if exposure[ID] + Points > o["Total"]:
                return "capacity"
            code = routes[ID]["Country"]
            if code in limits and market[code] + Points > limits[code]:
                return "budget"
            claims[Case] = dict(
                ID=ID,
                Actor=Actor,
                Currency=currency,
                Points=Points,
                Due=self.core.day + 7,
                Status="open",
            )
            return "ok"
        if Case not in claims:
            return "unknown_case"
        x = claims[Case]
        state = {"countersign": "audited", "redeem": "approved"}.get(Op, "open")
        if state != x["Status"]:
            return "conflict"
        if Op in ("interpret", "redeem"):
            if Actor != x["Actor"]:
                return "forbidden"
            if Op == "interpret":
                label = self.tables.get(("language", Locale, Language))
                if not label:
                    return "language"
                d["Languages"][Case] = label
            else:
                x["Status"] = "redeemed"
        else:
            if not Actor or Actor == x["Actor"]:
                return "forbidden"
            if Op == "countersign":
                if Role != "payments" or Actor == x["Reviewer"]:
                    return "forbidden"
                x["Status"] = "approved"
            else:
                if Role != ("supervisor" if self.core.day > x["Due"] else "service"):
                    return "forbidden"
                if Op == "deny":
                    x["Status"] = "denied"
                elif routes[x["ID"]]["Country"] in limits:
                    x.update(Status="audited", Reviewer=Actor)
                else:
                    x["Status"] = "approved"
        return "ok"


def trace(level, tables, commands):
    ledger = Market(level, tables)
    return [ledger.observe(c) for c in commands]
