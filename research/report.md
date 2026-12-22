# Private study reports

Use one restricted directory for each study, protocol, revision and type of
evidence. Run at the repository root with Python 3.11 or newer. The generator
uses only the standard library and opens no archive or network connection.

```powershell
python -B -m unittest research.test_report
python -B -m research.report .private/normalized.json .private/review-01
```

Supply an existing normalized input and a **fresh** destination. Python callers
can use `research.report.build(document, destination)` to get the resulting
`index.html` path. Output inside this checkout is restricted to `.private/`.
Choose a location with restricted access even outside the checkout. Keep inputs,
outputs and browser downloads out of Git and away from participants.

Open `index.html` directly in a browser with JavaScript enabled. The page embeds
the complete study and uses no external resources. Choose a metric and filter
rows by stage, scale, arm, task or status. Select a row to reveal evidence
digests. The axis covers zero and the full metric range, including supplied
bounds and intervals, across all pages and filters. Counts refer to rows.
They cannot substitute for planned populations or independent sample sizes.

A separate website can read `findings.json`, the canonical UTF-8 JSON document.
The browser download includes **all** rows even when filters are active and
may encode angle brackets as Unicode escapes. Filtering provides no redaction.
Treat labels as plain text in every consumer. Review the whole document before
any separate release decision. Generating this export grants no publication
permission.

## Input contract

All listed fields are required. Unknown fields and duplicate JSON keys are
rejected. Labels are printable strings of 1–128 characters with no leading or
trailing whitespace. Use public-safe codes or short descriptions. Never include
prompts, transcripts, answer keys, identities, secrets or private paths.
Validation cannot determine the sensitivity or truth of a label.

| Document field | Meaning |
| --- | --- |
| `schema` | `research-report/1` |
| `family` | `current` or `historical`. Preserve historical scale and stage labels. |
| `kind` | `inventory` for offline measurements or `scored` for reviewed study findings |
| `study` | Study label |
| `protocol` | SHA-256 of the protocol, 64 lowercase hexadecimal characters |
| `revision` | Full source commit, 40 lowercase hexadecimal characters |
| `rows` | Nonempty array of observations in the intended display order |

Each row has the following fields. The first five together identify a unique
observation. Keep one unit per metric. Use distinct metric labels for different
clocks, denominators, cohorts and checkpoints.

| Row field | Meaning |
| --- | --- |
| `stage` | Stage label, such as A, B, D, C or inventory |
| `scale` | Scale label from the registered design |
| `arm` | Treatment label or concealed code |
| `task` | Task label including version and repetition, or a defined aggregate scope |
| `metric` | Metric label including the objective and measure when applicable |
| `unit` | Unit label for the displayed number |
| `status` | `observed`, `missing`, `invalid`, `blocked-parent`, `blocked-card`, `blocked`, `unavailable`, `inapplicable` or `undefined` |
| `value` | Number for `observed`, otherwise JSON `null` |
| `evidence` | Nonempty array of distinct SHA-256 digests in lowercase hex. For absent data, reference the plan, ledger or exclusion record. |
| `uncertainty` | Object described below |

For an exact count use `{"method":"exact"}`. Use `{"method":"unavailable"}`
when uncertainty is unknown and `{"method":"not-applicable"}` when irrelevant.
For an interval or bounds supply `method` (`interval` or `bounds`), numeric `low`
and `high` endpoints and a `label` describing the procedure and level where
applicable. Endpoints must be ordered and contain any point value. Only bounds
may accompany a null value with endpoints. Exact counts require observations.
All numbers must be finite with magnitude at most 9,007,199,254,740,991.
Choose suitable units upstream to preserve precision.

## Interpretation and custody

Follow the [measurement contracts](../measurements/README.md) and
[campaign design](../campaigns/README.md) before normalizing results. Export
explicit rows for missing units, exclusions, blocked descendants and undefined
ratios. Keep known subtotals distinct from complete totals. Retain valid failed
attempts in denominators, with observed zero where the instrument defines it.
Include assigned, eligible and observed counts as separate metrics alongside
rates. Keep unconditional chain completion separate from conditional outcomes.

Do not pool historical studies or mix inventory with scored evidence. Preserve
the original [historical protocol](preservation.md) in its own export. Keep
feasibility separate, preserve repeated anchor identities and retain dissent,
guardrails and coverage. The renderer makes no estimates, ranks or claims of
superiority. It checks document structure only. Independent review must verify
scope, comparability, completeness, protocol, source identities, evidence,
uncertainty and permission to disclose.
