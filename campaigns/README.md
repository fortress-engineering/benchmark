# Comparative study design

The experimental unit is a fresh subject working on one isolated snapshot.
The inferential unit for primary task variation is a matched scenario block,
one subject per profile. The profiles represent four particular implementations.
Use architecture as the exposure, retaining methodology-essential tools.
A tooling intervention on identical bytes or an end-to-end product comparison
requires a separate registration and its own estimand.

## Ordered stages

Use [population.py](population.py) with a private, independently drawn
256-bit seed. Save the complete schedule before allocation. For each scenario
randomize profile labels and scale order. Four rows of a balanced Latin square
give each profile each serial position once and each distinct ordered adjacency
once across scales. Preserve realized order, human interruptions and dates.
A neutral qualification of the client precedes any competitive wave.
Keep that initial qualification separate from comparative controls. Start
each position in its frozen Williams order. Never batch by profile or move
a slot to a quieter period. A blocked descendant retains its ordinal.

| Stage | Purpose | Slots per profile and scale | Maximum minutes per cell |
|---|---|---:|---:|
| A | Disposable feasibility for onboarding, feature, diagnosis and restructuring | 4 | 135 |
| B | Three fresh scenarios per family, with a matched anchor and a held-out scenario | 12 | 405 |
| D | Four additional independent attempts on the feature and restructuring anchors | 8 | 360 |
| C | Two continuing maintenance chains, a transfer triad and a dependency replacement | 8 | 225 |

Four scales and four profiles give 512 positions and 300 participant-hours
at ceiling. Qualification, grading and neutral calibration are separate.
No automatic replacement of unsuccessful attempts. Use a separately registered
amendment for an independently diagnosed infrastructure problem or censored
assignment. Keep the original series intact. Apply any changed assignment to
every profile under the original ceilings and replication rule.

## Repeated neutral controls

For the amended Astra 6.3 Low study, `plan(seed)` commits to an unscored
pair before each group of 16 positions and once after position 512. Offsets
count completed or structurally blocked positions, starting at zero. These
33 pairs add 1,485 minutes at ceiling, separate from the 300 scored hours
and initial qualification. An incident requires another 45-minute pair
before continuing. If it coincides with a scheduled boundary, one pair
serves both purposes. A new pair never moves later boundaries.

1. After the preceding receipts and any required advancement decisions,
   add the fields from `control_context(db, study, offset)` to a fresh
   `neutral-pair/1`. The fields bind the study, offset, preceding receipt
   (or last review if intervening positions were blocked) and any incident
   decision. Both references are null at opening. Independently seal this
   pair digest at `fingerprint([study, "control", offset])`. Register,
   seal and release the pair under the [neutral protocol](../trials/README.md).
   Keep the source, prompts, rubric, guard and method files identical.
2. Run the 15-minute reading exercise then the 30-minute edit in separate
   fresh threads. The registered independent reviewer checks each final
   submission against its sealed rubric and reviews continuity with the
   opening baseline and prior pair. Retain two correctness evidence
   digests in exercise order and one comparison evidence digest. Seal a
   `study-control/1` record at `fingerprint([pair, "review"])` with fields
   `pair`, `registration`, `method`, ordered result digests in `results`,
   `reviewer`, two Boolean verdicts in `correct`, Boolean `continuous`,
   ordered digests in `evidence` and the digest in `comparison`. The
   scheduler requires both correct and continuous. Verify signer identity,
   review timing and the substance of each assessment independently.
3. Stop on a failed, missing or withdrawn control. Preserve all attempts.
   For an invalid or incomplete scored session, observable drift or a pause
   signal from [interference monitoring](../measurements/interference.py),
   require the incident decision below and a fresh pair under the frozen
   conditions before resuming. A changed client, service identity, tariff
   or instrument requires a separately frozen study. Passing controls
   cannot establish that unobservable provider behavior stayed constant.

Each start replays the preceding schedule, including both control results,
the order of claims and session times, and distinct thread and request IDs.
The final study close requires the trailing pair. The closure keeps
cumulative `controls` by decimal offset and `incidents` by position ID as
separate maps of review digests. Only scored positions appear in `sources`.

## Continuing after an interrupted neutral control

An incomplete neutral exercise cannot pass. Preserve its original seal
allocation and every claim, journal, result, review and partial usage row.
A passing reading in a failed pair grants no credit toward a new pair.
[The original recovery rule](recovery.py) recognizes only an independently reviewed interruption
of included-capacity confirmation before any submission in that exercise.
Bind a `trial-control-hold/1` to the pair, registration, method, reviewer,
ordered results and evidence at `fingerprint([pair, "hold"])`. Require
`allow_new_registration` true and `dispatch_authorized` false. Independently
authenticate the dated evidence and both custody copies. A hold cannot
authorize a start, erase an observation or clear a control.

A change to the quota instrument during feasibility requires a separate
study. [Continuation](continuation.py) supports a single transition from
`direct-recheck/1` to `direct-recheck/2` at a scheduled interior A boundary.
Rebuild `plan(seed, continuation=link)` with the original seed. The link
contains the original study digest in `parent`, the consumed prefix length
in `offset` and the exact interrupted control decision in `hold`.
Retain the full order and replay every original claim, approval, intervention
and advancement. No position in that prefix may be enrolled again.

1. Independently qualify the new instrument with two fresh exercises after
   the hold. Preserve the complete qualification, including independently
   authenticated verdicts, in both stores. Freeze the successor pilot with
   the same subjects, protocol and task records. Review the evaluator and
   the registration-only change in its roster validation.
2. Bind both waves, the new qualification, method, conditions and reviewed
   evidence in a `study-continuation/1` at
   `fingerprint([parent, "continuation"])`. This decision permits preparation
   only. The successor must separately pass its own boundary pair, beginning
   with reading. Register and release only the remaining positions.
3. For a later eligible neutral interruption in the successor, keep the
   prior allocation. After fresh evidence and a separate independent hold
   decision, reconstruct `control_context` including `replaces`. Use the
   immutable key `fingerprint([study, "control", offset, replaces])` for
   that fresh pair. The replay checks every link in order. A valid adverse
   outcome or other unresolved failure still blocks progression.
4. Report controller cohorts separately. Reconciliation across the boundary
   serves custody and enrollment accounting only. Include all holds and
   original evidence references. Show missingness by serial position,
   complete blocks, pairs with both observations, the effect of omitting
   one serial position uniformly, and bounds for missing outcomes. Retain
   every position in the primary record and avoid causal claims from these
   diagnostics.

## Prospective recovery with a separate execution study

Use [reviewed-interruption/1](resumption.py) only under a prospective
mandate for a distinct execution study. Retain the original balanced design,
stage waves, protocols, assertions, anchors, order and measurement plans.
Preserve the original archives and all denials. Restore two independent
working copies and verify them against the externally pinned manifest.
Use a single custodian. Never expose private records to the worker.

1. At an independently reviewed scored incident during B, reconstruct the
   controls and all preceding positions. [Inspect](interruptions.py) both
   exercises under the old rules. An observed provider interruption or
   pending confirmation can support review only on an acknowledged,
   unfinished, unexpired request without submission, answer, visible
   fragment or withheld action. Verify the last direct permission, earlier
   deliveries, isolation and any pending notifications separately. Neither
   diagnostic labels nor an incomplete record alone establish eligibility.
   An interrupted opening, a valid failure, a timeout or an ambiguous record
   cannot enter this path. Retain every scored result, including losses.
2. Supply the signed mandates, original control and release decisions,
   preregistration and qualification plan to `proposal`. Bind the exact
   schedule, unused B authorities, changed client and instrument digests,
   unchanged participant settings and independently reviewed analysis
   split in a new `execution-study/1`. Authenticate the operator and two
   distinct reviewers outside the archive. Preserve their separate
   `execution-review/1` records and seal the positive `recovery-approval/1`
   under `fingerprint([pair, "recovery"])`. This only permits preparation.
3. Require a standalone client qualification with `qualification_for` set
   to the execution digest. Seal this pair at
   `fingerprint([execution, "qualification"])`. Require a new registration,
   reviewed gates, an independently confirmed release, a reading decision
   before editing, and a passing `client-qualification/1` at the pair's
   review key. Preserve the exact neutral materials and exercise method.
   Require a separate complete incident pair at the unchanged boundary
   using `control_context`, including `execution` and `replaces`. Follow
   the same approval steps and require a passing `study-control/1`.
   Any unsuccessful valid exercise stops advancement.
4. Pass the new `execution` digest to registration and nomination. Obtain
   independent permission for the exact new scored authorities only after
   both passes. Every retired original slot retains its original pin. Its
   sole renewal lives at `fingerprint([old_authority, "renewal"])` in
   `plan`. Resolve it with `slot_authority` for enrollment and measurement.
   Match the original configuration and truth byte for byte. Any claim,
   permission, partial receipt or contradictory evidence on either volume
   blocks retirement. Do not change the next scheduled boundary.
5. Under an unchanged qualified execution study a later eligible neutral
   interruption may receive a single whole fresh pair only after separate
   independent disposition. Bind a `neutral-interruption/1` at that pair's
   recovery key. An interrupted replacement, changed environment, conflicting
   decision or failed qualification requires another investigation.

The [availability monitor](availability.py) can repeat only metadata reads
with no assignment. It limits rapid retries, retains each observation and
rechecks exhaustion after a delay. Unknown billing, conflicting capacity,
or environment drift requires investigation. Hold its exclusive lease
through each dispatch and its grading. Acquire a new direct subscription
confirmation for every attempt and preserve the participant clock. Recovery
must never count as a successful measurement. Keep versions separate for
analysis and show missingness, split blocks and cross-version dependencies.

## Separately authorized suffix after a terminal control failure

A completed incorrect control is terminal for its registered series.
No capacity exception applies. Never clear it, rerun it, carry forward a
passing reading or count a control as an experimental position.

An independently authorized new study can use the remaining schedule after
primary onboarding. This transition requires a previously validated pilot
continuation and a verified complete but incorrect edit at that exact boundary.
Preserve the original stores. In separate replicas, retain the original
failure and both signed assessments. Bind a `neutral-failure/1` record
to the failed pair with a `failure` seal. Its only effect is to document
the terminal outcome for replay. Retain the original registration, method,
ordered results and reviewer. Require explicit negative dispatch and retry
flags. An interruption, unresolved incident or contradiction is ineligible.

Rebuild the exact order with the same seed and original pilot link in
`previous`. Bind the predecessor digest, prefix length and terminal failure
digest in the successor plan. Preserve both wave definitions, assignment
contents, clocks, acceptance rules, neutral materials, service, isolation and
spending constraints. The only instrument changes permitted at this join
concern schedule validation, boundary replay and disjoint enrollment.
Independently verify the actual changes. Verify all consumed positions,
all retired unused permissions, signer identities and evidence before
sealing a `study-successor/1` at the predecessor's `successor` key.

Require one fresh, independently released opening pair. Require another
independent decision between exercises. Any opening failure stops this
study. Preserve the ordinary absolute cadence thereafter. All remaining
positions need fresh study-specific authorities in original order. Forbid
any new enrollment of the prefix or use of its obsolete permissions.
Replay its timing, thread and turn history to enforce isolation. Exclude
the prefix from the new study's measurement plans, sources, exclusions
and denominators. Report each series separately, including its controls,
interruptions, valid failures, uncertainty and reasons for termination.
Never interpret an opening pass as proof of hidden model continuity.

## Historical replay during release

New designs add `validation` with value `guarded-replay/1`. To recover a
previous allocation use `plan(seed, validation=False)` here or
`plan(seed)` at its original revision. A new controller requires a separate design and new qualification.
An administrative change before the first scored position must preserve
the existing seed and every scheduled position. Retain all earlier
nomination, control and incident records. Never transfer a release.

A Windows replay acquires separate read-only leases on both archives.
Each lease verifies the actual file handle and holds it against writes and
deletion. A recursive change notification on each root invalidates the
read on observed changes, including new withdrawal records. Linked archive
entries, sharing failures and monitor errors stop validation. Reserve both
local volumes for a single custodian. This is a consistency check on a
trusted host, with no protection against a privileged host operator.

The verifier hashes each referenced object on each required volume before
reusing bytes within that call. It rechecks the ordered history, eligibility,
relationships, session records and decisions. It discards both views before
a claim, on failure and between independent cell reconciliations. No replay
state enters timed work, participant tools, grading or a later start.
Other systems use direct reads. The physical release environment still
requires the registered Windows host and two distinct disks.

## Decision points

1. Perform a complete onboarding block as an interface test. Stop on interface
   failure or truth contradiction. Review feasibility before B, pooling family
   outcomes with profile names concealed. Flag 0–3 or 15–16 accepted of 16,
   eight or more stopping at one point, or over two invalid sessions. These
   are review triggers. A ceiling can be useful as a control. Always retain
   the A outcomes separately.
2. Freeze B before revealing allocation. Use identical business consequences
   and resource budgets across architectures. Match cross-scale anchors by
   obligation and require profile-independent tests. Analyze larger integration
   changes as a distinct stratum. Never constrain changed paths or require an
   inefficient topology. Subjects cannot see other profiles or old outcomes.
3. Use each nominated B anchor once in its five-observation convergence cell.
   D supplies four further attempts with exactly the same brief, tests and
   baseline. Never treat them as five distinct scenarios. Compare first
   submission, final submission and missingness separately. Keep failures in
   completion denominators. Report pairwise agreement and underlying decision
   distributions. Show uncertainty and comparable solution counts.
4. C starts from each accepted B anchor for maintenance, then passes the
   accepted result to a different developer. A missing or failed parent
   blocks the descendant. Use a separate clean starting snapshot to produce
   a handoff card, with and without that reviewed card for two new readers.
   Keep the underlying questions identical. Never pass a transcript, answer
   key or hidden evaluation. Replacement concerns a software dependency.

Record the unconditional probability of traversing each chain alongside
results conditional on an accepted predecessor. Report separate numbers for
unavailable and failed slots. First-attempt, total and conditional costs
answer different questions. No superiority claim follows from a single
structural measure, conditioning on successes alone or forced ranks.

## Study custody

The [study coordinator](study.py) freezes a map of scale and profile to
complete snapshot and a map of scale, family and scenario to stimulus.
Both arms of the transfer contrast use the same examination. Each stimulus
binds a single brief and check plan, plus per-profile base, actual export,
oracle and independent qualification. The exported version may vary from
the base only for diagnosis. Seal the wave after independent review, then
nominate positions in the original order and use the
[trial release protocol](../trials/README.md). A reviewed predecessor may
supply a changed snapshot or a transfer card. Neither has a digest until
its own result has closed. Never approve a placeholder.

The scheduler checks the wave binding and prior receipts before each scored
start. Unresolved incidents stop advancement. At the first monitoring block
and each full stage, reconcile all positions. Independently seal the
measurement-close/1 at the study, stage and scope key. A study-decision/1
must reference that exact closure, record the review evidence and explicitly
authorize advancement. Seal the decision at `fingerprint([closure,"advance"])`.

A study-incident/1 records result, evidence and a Boolean continue decision
under the independent seal at `fingerprint([authority,"incident"])`. A
decision to continue never converts an incident into a successful result.

## Independent grading

The [behavioral judge](judge.py) binds a task-oracle/1 to an immutable
implementation digest. For reading, require a keyed JSON response including
source evidence and check independently reviewed alternatives. For changes,
identify one affected module and allowed file classes. Require the original
tests and module files intact, additive test files, a complete native pass,
and a failing assertion on a reviewed preimage or adverse control. See
[native assessment](native.py). Run external command histories against the
result in separate workers. Compare complete ordered replies, distinguishing
null, empty, Boolean and numeric values. Missing worker evidence is an
incident. A failed prerequisite blocks downstream checks and retains the
reason. Preserve independent assessment of semantics, genuine test attribution,
scope, architectural decisions and legitimate alternate answers. Do not use
a strict answer key alone to decide claims about architectural quality.
