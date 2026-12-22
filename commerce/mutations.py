"""Offline rule-site controls in disposable single-treatment copies.
One changed constant or operator per mutant. Never mutate host or truth.
"""

from pathlib import Path
import difflib
import subprocess
import json
import re
import shutil
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from .build import ARMS, check, digest, environment, inventory
from .cases import histories, s, sale
from .factory import f
from .freight import h
from .hire import rent
from .metering import u
from .repairs import d
from .collisions import history
from .qualification import run


def edges():
    return [
        d("policy", "last", SKU="s", Units=1, Amount=5, Day=3650),
        rent("class", "last", SKU="s", Day=3650, Units=36500, Amount=10),
        sale("customer", "last", Kind="USD", Day=90, Amount=5),
        s("supplier", "last", Kind="domestic", Day=120, Amount=5),
        s("terms", "last", Ref="last", Amount=10, Units=5, SKU="s", Tax=5000, Day=10),
        f("recipe", "last", Actor="a", SKU="s", Units=600),
        f("ingredient", "last", Ref="last", SKU="p", Units=100, Amount=10, Tax=5000),
        u("plan", "last", SKU="s", Day=90, Amount=10),
        h("terminal", "a", Kind="dry", Units=10),
        h("terminal", "b", Kind="dry", Units=10),
        h("lane", "last", Site="a", Ref="b", Day=60, Tax=300, Amount=1),
        h("vehicle", "last", Kind="dry", Units=10, Amount=5),
        h("license", "last", Kind="local", Day=365, Units=800),
        h("run", "last", Ref="last", Key="last", Actor="last", Day=1),
    ]


# Semantic coordinates. An anchor must identify one compiled rule per arm.
def sites(arm):
    def at(paths):
        return paths.split()[ARMS.index(arm)]

    recipe = at(
        "recipes.go plant/engineering.go internal/domain/recipes.go engineering/revisions.go"
    )
    fleet = at(
        "fleet/planning.go fleet/planning.go internal/domain/dispatch.go haulage/planning.go"
    )
    partner = at(
        "suppliers.go supply/partners.go internal/domain/suppliers.go sourcing/partners.go"
    )
    tariff = at(
        "subscription/tariff.go subscription/tariffs.go internal/domain/metered_rates.go metering/tariff.go"
    )
    gates = {
        "term": (
            3650,
            at(
                "coverage.go depot/enrollment.go internal/domain/coverage.go warranty/register.go"
            ),
        ),
        "life": (
            36500,
            at(
                "rental/equipment.go rental/assets.go internal/domain/rental_assets.go equipment/register.go"
            ),
        ),
        "credit": (
            90,
            at(
                "customers.go sales/credit.go internal/domain/trade_credit.go receivables/credit.go"
            ),
        ),
        "supplier": (120, partner),
        "purchase": (
            5000,
            at(
                "suppliers.go supply/agreements.go internal/domain/suppliers.go sourcing/partners.go"
            ),
        ),
        "labor": (
            600,
            at(
                "recipes.go plant/engineering.go internal/application/production_planning.go engineering/revisions.go"
            ),
        ),
        "shrinkage": (5000, recipe),
        "cycle": (90, tariff),
        "transit": (
            60,
            at(
                "fleet/network.go fleet/network.go internal/domain/routes.go depots/network.go"
            ),
        ),
        "distance": (300, fleet),
    }
    for name, (limit, path) in gates.items():
        yield "range", name, path, r"\b" + str(limit) + r"\b", str(limit - 1), "bounds"
    quality = at(
        "quality.go plant/quality.go internal/domain/inspection.go production/inspection.go"
    )

    changes = [
        (
            "tax",
            at(
                "bidding.go supply/pricing.go internal/domain/competition.go sourcing/tenders.go"
            ),
            r"5000",
            "0",
            "sourcing",
        ),
        ("ceiling", recipe, r"9999", "0", "manufacture"),
        ("sample", quality, r"\b4\b", "5", "manufacture"),
        (
            "defects",
            quality,
            r"(?<=100\*q.Defects) > |(?<=100) > ",
            " >= ",
            "manufacture",
        ),
        (
            "delay",
            at(
                "fleet/costs.go fleet/economics.go internal/domain/freight_costs.go freight/cost.go"
            ),
            r"/ 100\b",
            "/ 200",
            "freight",
        ),
        (
            "thermal",
            at(
                "fleet/climate.go fleet/temperature.go internal/domain/climate.go haulage/climate.go"
            ),
            r"> 80\b",
            "> 81",
            "freight",
        ),
        ("variable", tariff, r"/ 10_000", "/ 100_000", "metering"),
        (
            "grace",
            at(
                "subscription/invoices.go subscription/billing.go internal/domain/subscription.go billing/invoice.go"
            ),
            r"\+ 7\b",
            "+ 8",
            "metering",
        ),
        (
            "overdue",
            at(
                "rental/billing.go rental/billing.go internal/domain/rental_billing.go hire/tariff.go"
            ),
            r"\b2 \*",
            "3 *",
            "hire",
        ),
        (
            "salvage",
            at(
                "rental/capital.go rental/depreciation.go internal/domain/rental_assets.go equipment/capital.go"
            ),
            r"Cost - ([a-z]+\.Salvage)",
            "Cost + \\1",
            "hire",
        ),
    ]
    for item in changes:
        yield "rule", *item
    yield "valid", "alternative", recipe, r"9999", "(10000-1)", "manufacture"
    yield "valid", "irrelevant", recipe, r"\A", "// Offline comment.\n", "manufacture"
    yield "valid", "original", recipe, None, None, "manufacture"


def core(arm):
    # Separate mandatory custody checks. No percentage statistic on three seeds.
    i = ARMS.index(arm)
    stock = (
        "warehouse.go",
        "warehouse/intake.go",
        "internal/domain/stock.go",
        "inventory/facility.go",
    )[i]
    money = (
        "transfers.go",
        "merchant/clearing.go",
        "internal/domain/ledger.go",
        "treasury/account.go",
    )[i]
    yield (
        "critical",
        "quarantine",
        stock,
        r"\.Quarantine \+=",
        ".Quarantine -=",
        "financial",
    )
    yield "critical", "cash", money, r"\.Cash -=", ".Cash +=", "financial"
    yield (
        "critical",
        "reporting",
        money,
        r"\.PostedTax \+=",
        ".PostedTax -=",
        "financial",
    )


def one(build, out, arm, seeds=sites, cases=None, oracle=history):
    root = out / arm
    source = root / "network"
    baseline = build / arm / "source/network"
    shutil.copytree(baseline, source)
    initial = inventory(source)
    env = environment(build / "go-cache")
    a = root / "candidate.exe"
    data = dict(histories(), bounds=edges()) if cases is None else cases
    results = {}
    for family, name, path, pattern, replacement, group in seeds(arm):
        start = time.monotonic()
        target = source / path
        original = target.read_bytes()
        before = original.decode()
        edited = before
        if pattern:
            edited, count = re.subn(pattern, replacement, before)
            check(count == 1 and edited != before, (name, path, count))
            target.write_bytes(edited.encode())
        diff = "".join(
            difflib.unified_diff(
                before.splitlines(True),
                edited.splitlines(True),
                fromfile=path,
                tofile=path,
            )
        )
        record = dict(family=family, path=path, diff=diff, group=group)
        results[name] = record
        try:
            p = subprocess.run(
                ["go", "build", "-trimpath", "-o", a, "."],
                cwd=source,
                env=env,
                capture_output=True,
                timeout=240,
            )
            if p.returncode:
                record.update(verdict="compile failure", stderr=p.stderr.decode())
                continue
            seq = data[group]
            truth = oracle(seq)
            got = run(a, seq, root / name)
            check(len(got) == len(seq), "partial mutant")
            divergence = next(
                (i for i, (x, y) in enumerate(zip(got, truth, strict=True)) if x != y),
                None,
            )
            correct = divergence is None
            record.update(
                verdict="accepted" if correct else "rejected",
                index=divergence,
                observed=got,
                binary=digest(a),
            )
        finally:
            target.write_bytes(original)
            check(target.read_bytes() == original, "rollback")
            record["seconds"] = time.monotonic() - start
            (root / "report.json").write_text(json.dumps(results))
    check(initial == inventory(source), "drift")
    failed = [
        key
        for key, v in results.items()
        if v["verdict"] != ("accepted" if v["family"] == "valid" else "rejected")
    ]
    print(arm, "unexpected decisions", failed, flush=True)
    check(not failed, failed)


if __name__ == "__main__":
    source, target = map(lambda x: Path(x).absolute(), sys.argv[1:3])
    target.mkdir(parents=True)
    with ThreadPoolExecutor(3) as pool:
        list(
            pool.map(
                lambda a: one(
                    source, target, a, core if sys.argv[3:] == ["core"] else sites
                ),
                ARMS,
            )
        )
