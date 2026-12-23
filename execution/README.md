# Execution boundary

## Turn identity

Visible deltas and completions must name the active thread and turn and
one unambiguous message ID. A partial stream must agree with the completed
text. Usage and turn completion must refer to that same request. Unexpected
or ambiguous activity raises a provider incident. Receipts retain the
validated identifiers, action digest and usage totals. If the client emits
no delta the first-visible time is unknown. This protocol requires offline
qualification and independent continuity review before use with any client.

## Worker and subscription

The [trial session](../trials/README.md) controls a disposable workspace.
Only the snapshot, approved input stream and a fixed native command cross
into a fresh worker. An inactive container holds the anonymous source
volume. The controller streams regular files there, attaches it read-only
to a disposable worker and removes both containers and the volume at the
end. Capture, setup and teardown are part of elapsed command cost. Worker
CPU excludes the operator's volume transfer.
[Sandbox checks](sandbox.py) verify the actual mount and container constraints
before the command runs. Keep the image pinned by digest. An absent image or
insufficient capacity is an infrastructure condition. Never run a submitted
command directly on the operator host or mount private storage in the worker.

[Subscription access](subscription.py) binds a qualified Codex client and
rejects other authentication, supplementary credits, ambiguous billing state
and exhausted reserve. Before opening the subject thread and again before each model request,
require explicit permission for ordinary included usage. Disable reserve
fallback in the capacity query. Check the returned Codex bucket against
the main snapshot. Reject missing permission, conflicting quota data and
unknown or exhausted capacity. Bind each outgoing request to its own
read. Rate notifications may interrupt a session but cannot replace a
direct permission check. Other subscription consumers may be active.
Retain the five percent reserve and stop if any applicable quota window
reaches 95 percent or the provider reports a limit. Exclude separately
billed inference, extra credits, reserve fallback and model substitution.
A quota change does not establish how much a participant consumed.

Preserve earlier frozen controller identities and repeat registration and
independent review after any instrument change. The controller provides the editing actions. Participant access to
outside files, other agents, tools and previous sessions stays disabled.

Separate subject elapsed time, observed provider waits and worker occupancy.
Wait duration includes opaque provider and transport activity. It cannot
measure reasoning effort. Report reasoning token counters only where
available. Input includes cached tokens and output includes reasoning.
Do not add either subset again. Preserve interrupted streams and incomplete
counters with explicit missingness.

Developer tests of the provider protocol are offline. An operator must
independently authenticate dated signoffs, custody, the current subscription
state and the exact authorized subject release before any live call.

### Direct revalidation during a turn

The prospective `direct-recheck/1` procedure keeps the original affirmative
checks before setup and every model request. Inspect queued notifications
before sending, before delivery and at shutdown. Refuse an unexpected account
mode or plan, a conflicting route or bucket, a supplemental balance, a
fallback model, an unknown individual limit or a rate or spending stop.
Check reported account identifiers in memory only. No account identifier
belongs in the archive. This procedure cannot detect a silent provider
change or a notification that has yet to arrive.

Each applicable quota window must remain present, unexpired and below
95 percent used. Require consistent durations, nondecreasing usage and
reset times within two seconds of one another over the session. The two
seconds allow rounding of reset timestamps. They add no time to any task.
A reset spanning the session is a hold. A change of consumers alone
cannot explain an observed delay or a change in utilization.

Only an explicit null `spendControlReached` in an otherwise acceptable
notification during an acknowledged turn can enter revalidation. It grants
no permission. Withhold the action and finish receiving the existing stream.
At the turn boundary, under the same deadline, read the account and quota
once more with reserve fallback disabled. Require ordinary usage explicitly
allowed, an exact matching Codex bucket and spending control explicitly
clear. Check window continuity again. Release the action only on success.
A missing field, denial, repeated notification during this check, conflict,
timeout or unresolved update stops the attempt. Preserve the incident.
Never start another model request to resolve an update. The next model
request still requires a separate preflight and service check.

## Preparing the toolchain

Use the pinned Go base in [worker.py](worker.py). An optional local image
can supply a freshly unpacked Go standard library cache for every command.
Build without a project context, network access, external packages or private
files. On PowerShell run

```powershell
Get-Content -Raw execution/Dockerfile | docker build --network=none --pull=false --quiet -
```

Check the base layers and unchanged configuration, the added layer containing
only a read-only regular `standard.tar`, and cache provenance. Have the
reviewer record the actual image digest. Set `BENCHMARK_TOOLCHAIN` to that
full immutable image ID before importing the trial modules or preparing
the registration. A tag is refused. A different image or a change between
primed and unprimed commands requires requalification. Do not reuse writable
state or subject-specific compilations across commands. Run the positive
and adverse controls with the actual image and complete exported trees.
Use `TRIALS_DOCKER=1` to include the disposable worker integration test.

The `message-incident/1` instrument records which existing ambiguity check
stopped a turn. Invalid, reused or conflicting item identities, events after
completion, duplicate or late starts, invalid completion text and disagreement
with streamed text still stop delivery. Phase labels never select an answer.
The additional trace keeps only message frame types, allowlisted phases,
opaque item and text digests, relative nanoseconds and grouped delta counts.
It excludes raw packets and reasoning content. The existing partial response
remains private. Timing describes controller observations, not model effort.

Under matched-echo/1, an explicitly streamed commentary followed by a
streamed final answer can deliver one action only after independent parsing
agrees on both. Commentary alone cannot drive execution. Preserve the
public streams and timings privately, including partial terminal frames
on interruption. One request must have consistent gross input and output
counts before delivery. Absent optional breakdowns remain unknown. Preserve
the original time ceiling and every included-capacity check across phases.

The prospective matched-echo/2 controller permits multiple corroborating
commentary items under the [registered limits](../trials/README.md#repeated-commentary).
Each additional handoff retains the prior public message and its timing.
The initial visibility and the single invocation remain common to the
whole turn. Delivery still requires one terminal action and consistent
metering. Historical message rejections use their original rules.

The [startup-order protocol](../trials/README.md#startup-order) verifies
non-output lifecycle notices against the subsequent turn acknowledgement.
It applies only while waiting on a registered turn start. Other RPCs retain
the strict unexpected-event guard. No provisional output or usage is acted
upon. Report a failed session and its last affirmative capacity evidence
separately. The conservative monitor can signal unconfirmed capacity on
interruption even when earlier direct checks were affirmative.
