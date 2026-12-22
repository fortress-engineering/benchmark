"""Render one normalized study as a self-contained, private report."""

import argparse
import json
import math
import re
from pathlib import Path

from campaigns.archive import canonical, check_id

ROOT = Path(__file__).resolve().parents[1]
DIMENSIONS = ("stage", "scale", "arm", "task", "metric")
STATUSES = (
    "observed",
    "missing",
    "invalid",
    "blocked-parent",
    "blocked-card",
    "inapplicable",
    "undefined",
    "blocked",
    "unavailable",
)


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def fields(obj, *names):
    require(type(obj) is dict and obj.keys() == set(names), "unexpected fields")


def label(value):
    require(
        type(value) is str
        and 0 < len(value) <= 128
        and value.isprintable()
        and value == value.strip(),
        "invalid label",
    )


def number(value):
    # The browser must preserve integer counts and handle axis arithmetic.
    require(
        type(value) in (int, float)
        and abs(value) <= 2**53 - 1
        and math.isfinite(value),
        "expected a finite, browser-safe number",
    )


def validate_row(row):
    fields(row, *DIMENSIONS, "unit", "status", "value", "evidence", "uncertainty")
    for key in (*DIMENSIONS, "unit"):
        label(row[key])
    require(row["status"] in STATUSES, "unknown status")
    refs = row["evidence"]
    require(type(refs) is list and refs, "missing evidence")
    for ref in refs:
        check_id(ref)
    require(len(set(refs)) == len(refs), "duplicate evidence")

    value = row["value"]
    if row["status"] == "observed":
        number(value)
    else:
        require(value is None, "unobserved values must be null")

    uncertainty = row["uncertainty"]
    require(type(uncertainty) is dict, "missing uncertainty")
    method = uncertainty.get("method")
    if method in ("interval", "bounds"):
        fields(uncertainty, "method", "low", "high", "label")
        label(uncertainty["label"])
        low, high = uncertainty["low"], uncertainty["high"]
        number(low)
        number(high)
        require(low <= high, "reversed endpoints")
        if value is None:
            require(method == "bounds", "interval requires a value")
        else:
            require(low <= value <= high, "value outside range")
    else:
        fields(uncertainty, "method")
        require(method in ("exact", "unavailable", "not-applicable"), "unknown method")
        require(method != "exact" or value is not None, "exact requires a value")


def validate(document):
    fields(
        document, "schema", "family", "kind", "study", "protocol", "revision", "rows"
    )
    require(document["schema"] == "research-report/1", "unknown schema")
    require(document["family"] in ("current", "historical"), "unknown family")
    require(document["kind"] in ("inventory", "scored"), "unknown kind")
    label(document["study"])
    check_id(document["protocol"])
    revision = document["revision"]
    require(
        type(revision) is str and re.fullmatch("[0-9a-f]{40}", revision),
        "expected a full source revision",
    )
    rows = document["rows"]
    require(type(rows) is list and rows, "expected explicit rows")
    seen, units = set(), {}
    for index, row in enumerate(rows, 1):
        try:
            validate_row(row)
            key = tuple(row[k] for k in DIMENSIONS)
            require(key not in seen, "duplicate observation")
            seen.add(key)
            require(
                units.setdefault(row["metric"], row["unit"]) == row["unit"],
                "mixed metric units",
            )
        except ValueError as exc:
            raise ValueError(f"row {index}: {exc}") from exc


def build(document, destination):
    """Write validated findings and a standalone view to a new directory."""
    validate(document)
    payload = canonical(document)
    template = Path(__file__).with_name("report.html").read_text(encoding="utf-8")
    require(template.count("@@REPORT@@") == 1, "invalid report template")
    # Even inert JSON in a script element is scanned for HTML closing tags.
    embedded = payload.decode().replace("<", r"\u003c")
    page = template.replace("@@REPORT@@", embedded)
    directory = Path(destination).resolve()
    if directory.is_relative_to(ROOT):
        require(directory.is_relative_to(ROOT / ".private"), "tracked report path")
    directory.mkdir(mode=0o700, parents=True, exist_ok=False)
    for name, data in (("findings.json", payload), ("index.html", page.encode())):
        with (directory / name).open("xb") as handle:
            handle.write(data)
    return directory / "index.html"


def unique_fields(pairs):
    result = dict(pairs)
    require(len(pairs) == len(result), "duplicate JSON key")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="normalized research-report/1 JSON")
    parser.add_argument("destination", type=Path, help="fresh private directory")
    args = parser.parse_args()
    with args.source.open(encoding="utf-8") as handle:
        document = json.load(handle, object_pairs_hook=unique_fields)
    print(build(document, args.destination))


if __name__ == "__main__":
    main()
