# Durable commercial workflows · revision 1

Register scheduler. This is an independently committed product service,
with its own clock, work grants, graph and receipt records. Use contract.md.
Ticks 1..365000 start at 1. All peer commands dispatched through wire,
at most one per step, all local state committed by the same mechanism as
other authorities. Delivery semantics at least once. The application must
avoid duplicate business effects despite worker interruption. Do not hide
retries. Jobs request only the following explicitly retryable actions.
Kind to peer operation mapping, with peer ID from job Key.

    payment    merchant send
    dock       merchant collect
    label      merchant tender
    payVendor  supply remit
    restock    supply putaway
    sale       sales export
    repair     service release
    produce    plant store
    freight    fleet receive
    receipt    subscription export
    relief     assurance issue
    hire       rental settle

Payment Key may also be P:billID or Q~grantID. Wire only prohibits
creation or withdrawal of those intents. Dash for absent IDs, zero
for absent numbers. No cross-authority reading of private state.

## Lanes and dependency graph

* advance Day — today < Day <=365000 else stale. Never implicitly
  revoke a lease or run work.
* lane ID Units Day Amount Tax — new work queue. Concurrency Units
  1..100, lease duration Day 1..30 ticks, attempt cap Amount 1..12,
  storage capacity Tax in 1..1000 jobs per run. Initially open.
* pause ID / resume ID — open / paused lane only. A pause prevents
  new leases. Existing execution and renewal still allowed.
* run ID Ref Actor — new workflow in existing lane Ref. Actor owner.
  Draft initially. Can plan on paused lane.
* task ID Ref Kind Key Amount Day — new job for draft run Ref,
  Kind above, priority Amount 1..100 (higher first), earliest dispatch
  today <= Day <=365000 else invalid. Unique Kind and Key pair in
  same run (duplicate). Enforce lane capacity per run (limit).
  Task status waiting. Never implicitly create peer facts.
* depend ID Ref — existing job ID requires existing job Ref. Draft
  run of ID only. Same run (mismatch). Duplicate edge duplicate.
  Self or cycle gives cycle. Allow redundant acyclic edges.
* detach ID Ref — same existence and scope checks as depend, existing
  edge required (missing). Remove only that edge.
* plan ID — run map by job ID with Direct:Ancestors:Depth:Descendants.
  Count distinct jobs. Depth 0 for roots, else longest predecessor
  chain length in edges. Map empty if no tasks.
* publish ID Actor — draft run, only owner (forbidden). At least one
  task (empty). Seal graph and mark active. Waiting jobs can now run.
* cancel ID Actor — draft or active run, only owner (forbidden).
  Cannot cancel with leased jobs (busy), even expired leases.
  Mark all unsucceeded tasks cancelled, keep successful jobs. Mark
  run cancelled. Past peer effects, including lost replies, may remain.
* progress ID — run row Lane:Owner:Status:Waiting:Leased:Dead:Succeeded:Cancelled.
  Completed run status complete once all jobs succeeded. Version 1
  ends at Status.

## Leases, fairness and execution

* register ID Ref Kind Day — new worker ID for lane Ref. Kind one of
  listed action kinds or all. Authorized through Day inclusive, Day
  in today..365000 (invalid). Start active.
* suspend ID / reinstate ID — existing active / suspended worker.
  A suspended worker cannot claim, renew, fail or deliver. Existing
  leases remain until explicit reaping or authorized resolution.
* next ID — active worker whose authorization has not expired
  (forbidden for either condition). Lane open (paused), no live or
  expired lease held by worker (busy), fewer leased jobs than lane
  concurrency including expired (capacity). Eligible jobs are waiting
  on active runs in lane, matching worker Kind or all, ready day <=
  today, every direct predecessor succeeded. Rank by descending
  Amount + floor((today - ready day)/3), then ascending ready day
  then ASCII job ID. Empty gives empty. Worker ID row Job:Score:Ready.
* claim ID Ref Actor — new globally unique lease ID, job Ref exists.
  Same eligibility checks as next for worker Actor, including empty.
  Ref must be winning job (priority). Lease covers today through
  min(today+duration-1,authorization end). Increment attempt count,
  mark leased. No automatic expiration. Retain history forever.
* renew ID Actor — active lease ID by original worker (forbidden),
  not expired (expired), active worker (forbidden), not already renewed
  (limit). Extend from previous end by lane duration, capped at worker
  authorization end. If no gain give horizon. At most one extension.
* deliver ID Actor — same checks as renew through active worker.
  Invoke peer. Lost or offline gives deferred, other peer errors
  propagate. No local change until ok. On success mark job succeeded,
  release lease as done, complete run if last success. Replay of done
  lease by same worker always ok before any other checks. Completion
  is final even if an independently authorized later reversal occurs.
* fail ID Actor Kind — same checks as deliver except no replay.
  Kind transient or permanent else invalid. No peer call. End lease
  with this status. Permanent exhausts immediately. Transient exhausts
  when attempts >= cap, otherwise retry.
* reap ID — active lease. Today strictly after inclusive end
  (early). End lease as expired. Retry or exhaust as transient.
  No admin ability to reassign an active lease before expiry.
The retry rule — set waiting with ready day today +
  2^(attempts - 1), capped at 30 ticks of delay. Exhaustion instead
  sets dead leaving ready unchanged. Never issue another lease with
  same ID. A dead prerequisite blocks descendants without changing them.
* redrive ID Actor Day — dead task in active run. Actor different from
  run owner and last worker (forbidden). Day between today and 365000
  (invalid). Restore waiting, ready Day, reset attempts to zero for new
  budget and increment redrives.
* job ID — row Run:Kind:Key:Status:Ready:Attempts:Redrives:CurrentLease.
  For payment Key with P: prefix output P~ instead. Version 1 ends
  at Status. CurrentLease dash once relinquished.
* lease ID — row Job:Worker:Start:End:Renewed:Status:FinishedDay.
  Renewed 0 or 1. FinishedDay zero if active.
* impact ID — task. Map all transitive successors by job ID to
  Status:Depth:Blocking, where Depth as plan and Blocking number of
  direct prerequisites not yet succeeded.
* snapshot ID Ref — new lane statement ID for lane Ref. Count all
  leases ever issued, currently active, ended by expiry, ended by
  failure (permanent + transient), done, plus summed occupied ticks
  across ended leases (FinishedDay minus Start plus one), and total
  current dead tasks. No subsequent change.
* history ID — row Lane:Day:Issued:Active:Expired:Failed:Done:Occupied:Dead.
  Version 1 ends at Done.

If the scheduler clock reaches its last day some unfinished jobs may
be stranded. Preserve them. No liveness claim beyond authorized time.
