# Project delivery with earned value

Service project. Contracted capital improvements for the group. Budget
control, task dependencies, late-risk forecasting and acceptance.
Dates are positive days. Today starts at 1. Money in base cents.

## Project baseline

* advance Day — strictly later (stale), valid date.
* charter ID Site Actor Amount Day — new project in charter unit Site,
  positive authorized budget Amount, promised date Day >= today valid.
  Read charter.unit ID=Site, active. Save company and manager Actor.
  State defining.
* task ID Ref Kind Units Amount — new activity on defining project Ref.
  Kind labor, materials or external (invalid). Duration Units in 1..3650
  whole days, positive planned cost Amount. State unstarted.
* precede ID Ref — unstarted ID depends on existing unstarted prerequisite
  Ref. Same project (mismatch), defining. No duplicate directed edge
  (duplicate), no cycle including self (cycle). Dependencies finish to start.
* detach ID Ref — existing tasks same project (mismatch), defining,
  existing dependency (missing). Remove.
* plan ID Day — defining project. Day valid date >= today. Return map
  activity IDs to Earliest:Finish:Latest:Float. Earliest starts from Day
  or one day after every predecessor finishes, whichever is later. Finish
  inclusive. Latest start must allow all successors to finish by project
  promise, may be negative. Float = Latest minus Earliest. No weekend rules.
* freeze ID Day — same guards and calculation as plan. Nonempty activities
  (empty). Planned cost sum at most budget (budget). No negative float
  (late). Freeze schedule. State scheduled.
* baseline ID — frozen project, same map as plan. Original dates never
  change even after amendment.
* project ID — row Unit:Company:Manager:Budget:Promise:Status:AuthorizedCost.
  AuthorizedCost zero until freeze, then scheduled cost plus approved
  changes.

## Delivery and earned value

* release ID Actor Ref — scheduled project. Actor distinct from manager
  (separation). Call charter.sign ID, Actor, Ref, Site=project unit,
  Key=project, Kind=procure, Amount=authorized cost. Enter delivering.
* start ID Actor — unstarted task of delivering project, today >= earliest
  (early), every predecessor accepted and accepted strictly before today
  (blocked). Record lead Actor and actual start. State running.
* update ID Units Actor — running, lead only (denied), cumulative
  percentage Units strictly greater than prior (stale), <=100 (invalid).
  At 100 enter ready.
* check ID Actor Kind — ready. Actor neither lead nor manager (separation).
  Kind pass or rework (invalid). Pass enters accepted, record accepted day.
  Rework returns to running and resets percentage to 50.
* post ID Ref Key — new cost against running or ready task Ref. Source
  Key unused within this activity kind anywhere (duplicate). Read one fact.
  - labor reads roster.record ID=Key. Same company (mismatch), charge
    Wage times actual hours. Premiums remain central overhead.
  - materials reads plant.entry ID=Key. Charge Materials plus Labor.
  - external reads treasury.wire ID=Key, require final (waiting), charge
    Principal plus Toll.
  Require positive charge <=1000000 (invalid), cumulative actual cost on
  task <= current task budget (budget). Record charge.
* cost ID — posting row Task:Key:Charge.
* activity ID — task row Project:Kind:Duration:Budget:Status:Lead:Start:Percent:Accepted:Actual.
* report ID — frozen project. Row Planned:Earned:Actual:ScheduleVariance:CostVariance.
  Planned sums original task budgets for original finish dates <=today.
  Earned sums floor(current task budget times percent divided by 100) per
  task. Schedule and cost variance = Earned minus Planned and Actual
  respectively. Before delivery earned and actual zero.

## Change and close

* change ID Ref Actor Amount — new order on unstarted or running task
  Ref in delivering project. Manager only (denied), positive incremental
  Amount. State proposed. Capture current task budget.
* decide ID Actor Kind — proposed. Actor distinct from manager
  (separation). Kind deny or accept (invalid). Deny enters denied.
  Accept requires task still unstarted or running and project delivering
  (conflict), budget unchanged since proposal (stale), revised authorized
  cost within project budget (budget). Raise task budget, enter approved.
* variation ID — row Task:Captured:Increase:Status.
* close ID — delivering project. All tasks accepted (incomplete), no
  proposed changes (pending). Enter closed, freeze final performance and
  closing day.
* certificate ID — closed project row Company:Unit:Start:Closed:Budget:Actual:Manager.
  Start = scheduled start. Version 1 ends at Actual.
* archive ID — closed. Enter archived. All reads including certificate
  remain available after archival.
