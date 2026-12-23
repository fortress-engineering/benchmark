# Measurement contracts

Run from the repository root with Python 3.11 or newer.

```sh
python -B -m measurements.registry
python -B -m unittest discover -s measurements
```

[objectives.psv](objectives.psv) names the 68 objectives, populations, independent
truth, alternatives and guardrails. A leading minus denotes lower preference.
`registry.registry()` expands the original definitions without changing their
identity. The full canonical registry SHA-256 is
`afa514f5e431ebf589e39a3dc26bb9ace7dc30615f8fa8d76f12322622e8c678`.
A matching hash identifies a definition. Reuse of observations still requires
independent review of enrollment, versions, tasks, clocks, treatment, platform,
oracle and exclusions.

## Scope

| Channel | Evidence and permitted use |
| --- | --- |
| E01–E04, E08, A05, A07 | Timed submissions, turn partitions, tool outcomes, width and workflow treatments. Deadlines are exclusive at 900, 1800 or 3600 seconds. A timeout without a submission remains a failure. |
| E05 | Separately register first and final opportunities for each decision, cell, kind and vocabulary. Use the same enrolled editors at both checkpoints. |
| E06–E07, E09–E10 | Verified obligations, authored bytes, file paths, weighted tree distance, clean mutant replays and independently reviewed change scope. |
| A01–A04, A06, A08–A10 | Unseen transfer, keyed retrieval, blind review and repair, cumulative histories, substitution, fixed accepted workload, command discovery and isolated interventions. |
| X01–X04 | Fresh-editor continuation, factual accuracy, pre-edit predictions and dependency propagation. |
| F01–F15 and 23 Standard rules | Synthetic controls only. Migration, interruption, snapshot, impact, diagnostic and compatibility checks qualify the instruments. No Fortress evaluation is enabled. |
| R01–R06 | External studies only, including issue routing, deployment, accessibility, visual editing, language migration and adoption. R03 and R06 require consent. |

## Reproducible input

Use a **private** `campaigns.archive.Archive` for controls and external
studies. Scored sessions require the [replicated trial archive](../trials/README.md).
Save each record with `db.save`.
References below are returned content digests. Keep the registered plan digest,
review credentials and source receipts under independent custody. Never give a
participant access to the archive.

1. Save one `measurement-truth/1` per unit with `unit`, `objective`, `truth`
   and a `source` reference. State any predetermined exclusion in
   `inapplicable`. Register the challenge before collection.
2. Save a `measurement-plan/1` with `objective`, `definition` from
   `measure.coverage()[key]["definition"]`, `cell`, `arm`, `scale`, `protocol`
   reference, distinct `authors` and `reviewers` lists, and `units` mapping
   unit IDs to truth references. Select `control`, `competitor` or `field` for
   `mode`. A control is always synthetic.
3. Prepare a `measurement-record/1` payload with `plan`, `unit`, a unique
   `source` receipt, `events` and `status`. Use `valid` for all valid attempts,
   including unsuccessful attempts. An `invalid` record needs a `reason` and
   an `incident` reference. Preserve overhead in its receipt.
4. Two independent reviewers each save a `measurement-review/1` with
   `reviewer`, original sheet `source` reference and `payload` set to
   `campaigns.archive.fingerprint(payload)`. Add `reviews` mapping reviewer IDs
   to those digests and save the record. Authenticate reviewers externally.
   Resolve disagreements through `agreement.adjudicate` before endorsement.
5. Run `measure.measure(db, plan, observations)` with a record reference per
   planned unit. Supply explicit `None` for missing or inapplicable units.
   `measure.replay(db, result["source"])` reconstructs the cell. A blocked
   cell has an unresolved ratio, missing evidence or adverse readiness check.
   The report keeps exclusions, known subtotals, coverage and unit diagnostics.

## Scored session cells

For competitor E01–E04, E08 and A05, also set `study` to the balanced
design digest, `stage` to a single stage letter and `scope` to `stage`.
Include **every** position for that stage, arm and scale in `units`, keyed
by slot ID. Bind each truth to its assigned `limit_seconds`. Independently
seal the precommitted measurement plan with `db.pin("seal", plan, plan)`.
Only the first complete onboarding block in A supports a separate predeclared
`scope="onboarding"` checkpoint. That checkpoint remains blocked for
comparisons. A is a feasibility study and cannot establish profile rankings.

At closure the custodian reconstructs the full checkpoint across all arms
and scales. The resulting record binds scored sources, cumulative neutral
control reviews and incident decisions. A missing or withdrawn control
blocks the closure. Independently review the complete record before sealing.
A hand-built map of outcomes is insufficient.

```python
from campaigns.study import reconcile as replay_wave
from campaigns.archive import fingerprint

record = replay_wave(db, study, stage, monitor=scope == "onboarding")
if record["scope"] != scope:
    raise ValueError("unexpected checkpoint scope")
close = db.save(record)
# Only after independent review of this exact closure.
db.pin("seal", fingerprint([study, stage, scope]), close)
```

Use each trial-result digest as the observation's `source`. Reviewers derive
the `events` for a valid scored observation with
`enrollment.session_events(raw, result)`. The cell independently replays the
checkpoint against the approved releases and both stores, verifies grade
and assignment, and derives those events again. Neutral, synthetic,
ungraded and invalid sessions cannot supply a scored observation. Invalid
sessions require a reviewed incident. A separate assistance study such as
A07 uses its own externally reviewed workflow evidence.

The scored path also checks both copies of the measurement input, protocol,
unit truths, observation records, review records, incident evidence and
their supporting sources. A correction on either store withdraws the affected
evidence and prevents replay. Keep the original records under custody.
Single-store controls remain available for instrument tests.

Each task admits at most three timely submissions. Bounded elapsed seconds
equal the smaller of task elapsed and ceiling in ns divided by one billion.
Overrun never extends submission eligibility. A valid timeout retains earlier
grades and remains in the denominator. The enrollment ledger retains actual
task elapsed, overrun, the full session clock, review cost and invalid
overhead in ns. Missing evidence blocks comparisons. For a child unavailable
because of a failed ancestor or unusable reviewed card, supply `None` for
the observation. The ledger distinguishes `blocked-parent` and `blocked-card`
from missing, invalid and failed attempts. Report conditional results alongside
`enrollment.chains` by task kind, including delivered divided by all assigned
positions, with those unavailable children still in the denominator.

[Examples for every objective](test_measure.py) supply exact normalized truth
and event shapes, expected counts and archive construction. The controller and
reviewers must independently verify the original receipts, allocation, chronology
and coding. Digests alone cannot establish authorship or experimental validity.
`measure.instrument(key, truth, events)` isolates one calculation.
`registry.calculate(key, observations, evidence, expected, load)` verifies
aggregate handles and denominator arithmetic for existing consumers. Neither
low-level function authorizes a comparison or certifies a product.

## Shared subscription monitoring

Other authorized work may use the subscription during a study. Keep trial
dispatch serial. After each attempt, reconstruct the private monitoring row
from its independently retained result digest.

```python
from measurements.interference import assess, summarize
from trials import verify

rows = []
for digest in attempted_in_order:
    if digest is None:
        rows.append(None)
        continue
    result = verify(db, digest)
    rows.append(assess(db.load(result["receipt"], "trial-session/1"), result))
report = summarize(rows)
```

Reconcile the list against the start claims. A missing result or failed
verification requires a pause and incident review. Retain the claim and
available journal. Never retry the slot. Store all rows with their assigned
positions, even if a later review clears the incident. Keep calibration and
scored cohorts separate. Monitoring cannot certify completeness, authorize a
start, establish eligibility or replace enrollment.

* Pause future starts on an invalid session, worker or provider interruption,
  grading error, service drift, explicit throttle, rate limit, reserve at
  95 percent used in either window, or uncertain included capacity. Inspect
  the recorded signals and recheck the affected conditions before resuming.
  Synthetic evidence also cannot support continuation. A historical incident
  stays visible in the summary after review.
* Keep all valid attempts, including slow failures, timeouts and timely
  submissions that earned credit before timeout. A monitoring flag never
  changes a verdict. Latency alone cannot identify throttling, shared use,
  model reasoning time or cause. Compare distributions by frozen condition,
  task and order alongside the full results. Avoid dropping outliers,
  subtracting waits or selecting replacements after observing outcomes.
* Capacity samples retain order, observed utilization, reset times when known
  and indexed direct checks. An asynchronous update has no direct check.
  Peaks describe sampled utilization. A change may cross a reset and includes
  activity outside this study. No per-user consumption or cost follows.
* The session components partition the full monotonic clock. Grading is
  separate. Request time sums acknowledgement, wait and delivery, including
  observed portions of unfinished requests. Without a visible delta, the
  wait component spans the unsplit response and first-visible latency stays
  unknown. Per-turn completion time runs from send to action. An unfinished
  request contributes a lower bound through timeout or interruption, listed
  separately from completed durations. The summary reports counts, missing
  values, median, median absolute deviation and range for valid live timings.
  Retain individual invalid rows and their full session plus review overhead.
  Missing receipts have unknown costs.

## Interpretation

Pool counts and costs before dividing. Include failed attempts, keep invalid
overhead separate, and leave unknowns and zero-denominator rates undefined.
Input tokens partition into uncached, cached and cache-write tokens. Never add
nested reasoning to gross output. Use one clock per comparison.

`agreement.convergence` reports all, accepted and accepted-adherent cohorts,
entropy in bits, fixed-size alignment, conditional agreement and bounds for
joint useful agreement. Pair counts share editors. Never treat pairs as
independent repetitions. The normalized ceiling splits classified decisions
as evenly as integer counts permit across the vocabulary. `agreement.graph`
preserves trace order and multiplicity.

Use `transfer.transfer` to allocate matched practice and `transfer.gains` for
same-minus-other gains and between-profile differences. Keep private context
out of fresh-editor handoffs. For maintenance, carry actual state across steps
and retain aborted chains.

Use `inference.matched` with the frozen plan and explicit missing rows. It reports
second arm minus first, averages repeats within task and tasks within project,
then weights projects equally. Missing values produce worst-case bounds.
Hierarchical bootstrap intervals require complete data, ten projects and two
tasks per project at minimum. Declare the contrast family in advance. These
thresholds cannot establish representativeness or power. Scales and repetitions
within one application are not independent projects. Treat observed sign
changes as descriptive unless adjacent matched intervals exclude zero in
opposite directions. Pass `inference.crossings(points, SCALES)` with the
registered ascending scale sequence. Missing intermediate ranks break adjacency.
Keep separate dimensions, guardrails and dissent visible.

### Subscription revalidation evidence

Under `direct-recheck/2` two matching partial quota notifications may
reference the same fresh direct confirmation. Preserve each index, record
the direct check and its duration once, and count the turn once. Treat
malformed or unresolved samples as a pause. Distinguish earlier controller
cohorts in every analysis. A continuation resolves historical unit identities
in the original study and carries the new boundary decision in the closure.

Under `direct-recheck/1` the ordered quota samples retain the unresolved
notification, its `confirmed_by` index on success and the separate direct
read. The session metadata stores the turn, original preflight index,
notification index, direct confirmation, UTC time and monotonic duration.
Count confirmation reads separately from model invocations. The reported
`recheck_ns` is already inside the request interval. Do not add it to the
elapsed total, subtract it from scored time or attribute it to reasoning.
A withheld response may have visible text and cumulative counters before
delivery. Retain them as incident evidence. Keep incomplete accounting
explicit, with no inferred submission or zero-cost replacement. Use
`trials.verify` before interpreting the monitor. Unresolved capacity
requires a pause and review.
