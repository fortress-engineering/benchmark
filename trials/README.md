# One controlled trial

Use Python 3.13+ from the repository root. Keep every archive, prompt, rubric,
signature and result under private custody. No module here launches a campaign
or contacts a provider on import. The scheduler owns assignment equivalence,
block order, predecessor eligibility, grading, withheld cases and release
coordination. Run one participant at a time.

## Offline

```python
from campaigns.archive import Archive
from trials import configuration, rehearse

db = Archive(private_path)
source = db.capture(clean_export)
config = configuration(db, source, prompt, 15, readonly=True, hidden=hidden_blob_ids)
result = rehearse(db, config, ['{"action":"list"}', '{"action":"finish","answer":"fixture"}'])
raw = db.load(result["receipt"], "trial-session/1")
```

`source` is a snapshot/1 digest. Supply the isolated Go export only. `hidden`
contains forbidden exact blob digests. Independently inspect content and names
for indirect disclosure. Set minutes to 15, 30 or 60 according to the frozen
assignment. A rehearsal has no admission path. Script exhaustion simulates an
outstanding request at timeout. Native commands still use the pinned offline
Docker worker. Run `python -B -m unittest trials.test_trials` for scripted tests.

## Prospective amendment Ãƒâ€šÃ‚Â· observable-service/1

This rule applies to newly registered studies only. Preserve the previous
protocol, release denials and archived conditions with their original
revisions. An earlier observation does not become eligible through a new
registration.

Before registration, independently inspect the installed client's visible
model catalog with pagination. Require exactly one matching Astra 6.3 entry
supporting Low. Set `BENCHMARK_SERVICE` to the lowercase SHA-256 of that
complete canonical JSON model row. Store a dated capture, the pinned binary
identity, exact worker image and reviewed controller sources in private
custody. Registration and preparation fail closed on an absent pin.

Compare the catalog digest before thread setup and every model request.
Require the same designation, effort, provider, default service tier,
isolation, client and experimental settings. A missing or duplicate entry,
metadata drift, fallback, model change or reroute stops the attempt. Preserve
the observation and withhold comparison until independent review. A material
change requires requalification and a separate comparison series. This
control cannot detect a silent internal provider revision. State that
uncertainty alongside all findings.

Account sharing is allowed. Run benchmark participants serially. Apply
[capacity checks](../execution/README.md) before setup, before every request
and on quota updates. Record delays, interruptions and censored observations
under the [interference policy](../measurements/README.md). A slow response
alone cannot identify an infrastructure failure or a competing consumer.
Keep the original deadlines and denominators. Require the randomized
interleaving and periodic control sequence in the [campaign
protocol](../campaigns/README.md) before comparison.

The first neutral reading must give the exact ordered answer array and
complete required counters. Independently review its evidence before the
editing position can start. Under `fingerprint([first_authority,"reading"])`
seal a `neutral-reading/1` record with the result digest in `result`, the
registration's `reviewer`, `passed` true and an authenticated `evidence`
digest. This post-reading gate remains mandatory even if both release
identities were prepared in advance. Neither digest grants permission.

### Confirmation after a partial quota notification

For `capacity_confirmation` use the separately registered `direct-recheck/2`
for new sessions and preserve `direct-recheck/1` in earlier evidence. Apply the [direct revalidation protocol](../execution/README.md#direct-revalidation-during-a-turn).
The original service amendment and independent reading gate remain in force.
A recheck belongs to one acknowledged turn and its request-specific capacity
read. It must bind each raw notification to a new affirmative direct read,
a timely delivered action and matching usage. Replay rejects reuse,
unlinked confirmations, missing timing and records from a different
protocol. Preserve invalid attempts and their evidence even when they
cannot establish entitlement. Reproduce earlier conditions with their
original revision. A new registration needs its own independent decision,
approval digests and explicit user authorization.

## Release sequence

```python
from campaigns.replica import Replicated
from trials import register, prepare, dispatch
from campaigns.population import plan

db = Replicated(primary, mirror)
# Capture inputs through this store, then freeze the ordered configurations.
study_digest = db.save(plan(private_seed))
registration = register(db, configs, study=study_digest, slots=slot_ids,
                        truths=truth_digests, operator=operator,
                        reviewer=reviewer, neutral=False, tariff=None)
# After independent verification, the custodian pins the reviewed registration.
db.pin("seal", registration, registration)
authority = prepare(db, registration, index, configs[index], gates)
# Stop here. Obtain explicit approval for this exact release digest.
# In a separate operator action, supply the independently retained digest.
result = dispatch(db, approved_authority, evaluate)
```

The study digest identifies the complete canonical balanced design. Each
registration selects distinct slot IDs from that design. Supply aligned,
nonempty lists of slot IDs, configurations and truth digests. Index these
lists starting at zero. One immutable plan pin per study and slot prevents
re-enrollment under a different registration. The scheduler independently
reviews treatment, allocation, timing, controls, budget and qualification.
Neutral calibration uses a separate neutral-pair/1 commitment, `neutral=True`,
no slots or truths and no grader. Store source and rubric digests and the
two config digests in order under `configs`. Both start from the same
snapshot. The first is read-only for 15 minutes and the second allows
editing for 30. The neutral-truth/1 rubric contains answers, criteria
and a guard digest. Hide both the rubric and the guard on each config.
Pin a single registration for this pair. Independently review the actual
neutral-method/1 record binding that registration and the nonempty map of
procedure files to content addresses. On approval only, seal the method
digest at `fingerprint([registration,"method"])`. An incident, missing
telemetry or an absent submission on the first exercise blocks the next.
Assess neutral outcomes separately against the sealed rubric. Its outcomes cannot enter scored cells.

Save and independently seal one private truth record per scored position.

```python
from campaigns.archive import fingerprint

truth = dict(schema="trial-truth/1", study=study_digest, slot=slot_id,
             configuration=fingerprint(config), judge=judge_digest,
             task=task_digest, oracle=oracle_digest, protocol=protocol_digest,
             checks=dict(primary=primary_ids, hidden=hidden_ids,
                         native=native_ids, adverse=adverse_ids,
                         compatibility=compatibility_ids))
key = db.save(truth)
# Only after independent review of the exact record and its inputs
db.pin("seal", key, key)
```

Each group lists distinct nonempty check names. Every group is required.
Only read-only assignments can omit native execution by supplying an empty
native list. Include the private judge and oracle digests in the configuration's
hidden list. Retain all inputs and evidence on both stores. A sealed task
defines the specific assignment and obligations. The reviewer verifies that
these match the real grader and the independently established truth.

To freeze a handoff or maintenance fork,
pass `predecessor=parent_authority` to configuration and use the accepted final
submission's exact snapshot as source. Freeze these realized inputs separately.
For information transfer, register the author as predecessor, use the original
clean baseline and include only the reviewed card in the prompt. Pin the
reviewer's `trial-card/1` record under `seal` at
`fingerprint([parent_authority, "card"])`. It contains the author's result
digest in `result`, the registered `reviewer`, Boolean `usable`, an `evidence`
digest and, if usable, `prompt` equal to the SHA-256 of the final UTF-8 prompt.
Both preparation and start replay the complete ancestry, including the
frozen client and conditions in each registration, gates, artifacts,
snapshots and verdicts. A correction on either store withdraws the affected
chain. The starting release separately checks current conditions and client.

`gates` maps each required name to the digest of this canonical JSON record
(saved through db.save). Use the fields of the pinned trial-registration/1
record `r = db.load(registration, "trial-registration/1")`.

```python
from campaigns.archive import fingerprint

record = dict(schema="trial-gate/1", gate=name, registration=registration,
              client=r["client"], conditions=fingerprint(r["conditions"]),
              tariff=fingerprint(r["tariff"]), owner=r["reviewer"],
              passed=True, evidence=evidence_digest)
```

The operator and independent reviewer must differ. The reviewer attests
continuity, capacity, custody, truth_release, fidelity, consent, environment,
calibration, isolation, subscription and safety. Only a separately frozen
neutral calibration population omits calibration. Consent includes population
and budget approval. No gate record authenticates its author. Check signatures,
scope, timestamps and revocation outside the archive, including the independent
reviewer's qualification, before releasing an authority. Record a withdrawal
with a correction pin on the affected identity. Never reissue a started slot.

Before a scored start the operator supplies the independently verified
callable whose `evaluate.judge` equals the frozen judge digest. After closure
it receives `evaluate(db, candidate, authority)`. The candidate contains
source and answer digests and elapsed ns. Each returned verdict contains
`candidate=fingerprint(candidate)`, Boolean `accepted` and `evidence` equal to
the digest of a `trial-grade/1` record. That record contains `authority`,
`candidate`, `truth` (the sealed truth digest), and `checks` mapping group
name to a dictionary of check names and their `trial-check/1` digests.
Each check repeats the three identities and contains `group`, `name`,
Boolean `passed` and an `artifact` digest. Retain every required result,
including failures. Acceptance requires every check to pass. Grading errors
invalidate the run. The rehearsal-only callback retains its two-argument
form and simple evidence digest. Authenticating a grader executable, reviewers
and the scientific meaning of evidence remains an independent obligation.

## Evidence and recovery

```python
from campaigns.archive import fingerprint
from trials import verify

digest = fingerprint(result)
assert verify(db, digest) == result
```

Independently retain the result digest. Verify the restored archive against
that external anchor. Replay checks the recorded prompt, response pairs,
journal, snapshots, candidate bytes and times, linked verdicts, aggregate
acceptance, usage deltas and recorded timing totals. This is structural
verification. A separate evaluator must rerun grading and check the validity
of the treatment, task and concealed criteria.

The private `trial-session/1` contains the visible transcript, journal head,
process receipts, tool results, time components, navigation, submissions,
service metadata, raw token totals and per-turn deltas. No reasoning content
or account identifiers are requested for archival. Tool payloads are capped
at 16,000 characters per page. Complete identifiable lines in read and search
responses share a path, number and content key. Split lines are excluded.
Native processes use a common 180-second allowance per action, limited by
time remaining. Each module runs against its own explicit package list.
Workers have no network or archive mount. The build writes to /dev/null so
library-only modules and executables both compile without modifying source.

A temporarily invalid module layout can prevent command construction.
Replay checks the exact input error, unchanged snapshot and absence of worker
processes. The participant can correct the layout within the time limit.
A worker interruption instead invalidates the session. Its last journal
step records the outstanding action, a null reply, the interruption reason
and the indices and digest of the completed processes for that action.
Replay checks that these form a prefix of the expected commands and that
the transcript ends without a reply. Preserve those costs as incident
overhead.

The monotonic task clock starts after opening the isolated client and
includes all turns, subsequent quota checks, tools and persistence. A candidate
must have been recorded strictly before the ceiling. A timeout retains earlier
eligible submissions. Task overrun, initial setup, cleanup and grading are
reported separately. A failure during evaluation leaves the raw session and
any earlier judgments intact. Unmeasured cost or token counters remain null.
A frozen optional tariff has integer nanodollars per token for uncached,
cached, writes and output. The resulting API equivalent is an estimate.
Subscription expense and supplementary credits are never inferred from it.

Use `db.lookup("start", authority)` to find the one-time claim. A claim without
a final receipt is an interruption requiring review. Read consecutive
`db.lookup("receipt", fingerprint([authority, "step", i]))` starting at one.
The closed session is pinned under `fingerprint([authority, "raw"])` before
the grader runs. The final `trial-result/1` digest is pinned directly under
the authority in the receipt namespace. Do not automatically retry or infer a
candidate from a partial edit. Check included capacity before the scheduler
calls dispatch. A refusal after claiming the slot is retained as an incident.
The live adapter rechecks eligibility before inference and on rate updates.
Quota timestamps are observations and do not alter a frozen release identity.

Set `TRIALS_DOCKER=1` when running the unit tests to include the two-module
integration fixture. It requires a running local Docker engine, the previously
qualified image already on disk and a filesystem supporting hard links. All
provider protocol tests use scripted packets and never launch a client.

Registrations with `message_diagnostics=message-incident/1` require a
replayable trace for an ambiguous message. Replay checks the interrupted
turn, item linkage, partial text, feasible event timing and first violated
rule. The trace begins just after turn acknowledgement and ends at rejection.
Contiguous accepted deltas for the same item occupy one frame. A completion
that reaches text validation carries a completion digest (null for empty
text) only if its text is a string. Historical receipts without this
instrument cannot establish the rejection branch. Never backfill them.
A rejected message consumes its release and blocks dependent work. A new
instrument requires independent requalification and separate authorization.

### Prospective terminal handling and standing authority

The matched-echo/1 registration preserves the legacy single response path for
an unlabelled or final answer. A labelled start must keep its phase. A
streamed commentary item may precede exactly one streamed final answer
with a fresh identity on the same request. Each must have start, matching
deltas and completion. Both texts must decode independently to the same
permitted action. Only the final answer drives the controller. A missing
terminal at completed turn, phase drift, partial answer, unmatched actions
or further items block delivery. Time limits and the initial visible event
span both items. Replay binds the public prefix and terminal frames to one
usage row, or reconstructs the rejection or interrupted handoff. The earlier
different-ID rule remains applicable to the historical instrument.

External custody may use an authenticated standing mandate prospectively
when it delegates individual releases. Retain its exact scope and identity.
For each registration independently verify conditions, frozen order and
prerequisites. Bind the permission to prepare seals to that review. Before
dispatch require a separate authenticated reviewer confirmation of the
exact derived authorities and their scope. Store both decisions and the
mandate on both volumes. Check eligibility immediately before each claim.
Each release is single-use. Require independent outcome review before
dependent work. A hold consumes the claimed identity. Remediation requires
fresh evidence, registration and review. Never reinterpret previous consent.

### Repeated commentary

The matched-echo/2 live guide asks for the same single JSON object in
the final answer only. No prompt, tool, assignment or rubric content is
added to distinguish participants. Keep the synthetic guide unchanged
and replay older live sessions with their recorded guide.

The controller permits one through seven explicit, fully streamed
commentary items preceding a single matching final answer. The limit
reserves one terminal position in an eight-item sequence. Total completed
commentary carried across handoffs may occupy at most 16 MiB of UTF-8,
matching the output budget. The limit applies to retained prefixes.
Keep the current partial response independently on interruption. Exceeding
either limit blocks the new identity before further delivery. Every item
must use a fresh identity, complete its own matching stream and decode
to the same valid action as the final answer. Rejection, metering, quota
and deadline rules otherwise follow version 1. Preserve the complete chain
under the original first-visible event. Include the added guide and
instrument version in the condition comparison and requalify before use.

### Startup order

Under bound-lifecycle/1 each sent request has one startup record. Until
the matching RPC reply, permit up to eight item start or completion notices
for the user message or reasoning lifecycle only. Their nonempty thread
and provisional turn must agree with the open client and a fresh turn in
the reply. An early visible response, delta, token update, turn completion,
foreign identity, RPC identifier on a notice or ninth event blocks admission.
Keep subscription, service and activity checks active throughout. Delivery
and action parsing still require acknowledgement. Neither early notices nor
the reply reset a clock.

Retain only method, allowlisted item class, opaque thread and turn links,
RPC-ID presence and elapsed nanoseconds relative to the local send marker.
Record a ninth rejected notice if present. The bound concerns recorded
metadata. No private reasoning, prompt echo or packet body is collected by
this instrument. Replay checks event timing, rejection and acknowledgement
bindings. The prior unexpected-event code by itself cannot identify the
notice or establish whether it was related to the current request.
