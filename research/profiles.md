# Competitor selection and scope

The unit of comparison is one reviewed implementation of an explicit profile. Hold language, interface, behavior, development budget, dependencies and task population constant. Measure the effect of the whole profile including native tooling. A single implementation confounds author and architecture, so results cannot establish general superiority or isolate a single principle. Require equivalent professional review of idiom, correctness, tests, discoverability and dead abstractions before freezing a revision. Record reviewer affiliations and unresolved objections.

| Profile | Public basis | Required structure and review probe |
|---|---|---|
| Conventional Go | [Go module organization](https://go.dev/doc/modules/layout) | A directly invoked internal package with cohesive operations and explicit state. Trace cancellation without needing a generic dependency framework. |
| Hexagonal | [AWS ports and adapters guidance](https://docs.aws.amazon.com/prescriptive-guidance/latest/hexagonal-architectures/overview.html) | Application owns the driving Commands and driven Store interfaces. Substitute a storage adapter without modifying policies. Core cannot import adapters. |
| Clean | [Martin's dependency rule](https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html) | Inner Sale policy is independent of application DTOs. Interactor owns orchestration and output boundary. Check presenter replacement and inward imports. |
| Domain-driven | [Microsoft domain modeling](https://learn.microsoft.com/en-us/dotnet/architecture/microservices/microservice-ddd-cqrs-patterns/microservice-domain-model) | Sales Order protects lifecycle and payment, warehouse Item protects capacity. Commerce coordinates releases from accepted changes. Check business invariants directly on each aggregate. |

These are research interpretations. Hexagonal and Clean overlap. Preserve the distinction between capability-oriented ports with application policies and a separately testable entity layer, use cases and presenters. DDD can coexist with both. A reviewer finding indistinguishable treatments must trigger profile reconsideration before collection.

[Google code review](https://google.github.io/eng-practices/review/reviewer/standard.html) informs common review practice. [Netflix Conductor](https://github.com/Netflix/conductor) introduces orchestration and distributed topology as extra variables. Public examples cannot represent any company's internal process. [eShop](https://github.com/dotnet/eshop) and [Online Boutique](https://github.com/GoogleCloudPlatform/microservices-demo) provide commercial precedents but inherit service boundaries, ecosystem choices and publicly exposed source. Prefer independently authored implementations of the same order service for comparable exposure and control. Limit generalization to one business domain until replicated elsewhere.

## Qualification evidence

Public core checks use a Python ledger deriving balances from order status and receipts. Its decimal pricing is independent of Go integer arithmetic. Six lifecycle paths crossed with four actions and two decline flags produce 48 sessions. Five prices, eight quantities and four stock levels produce 160. Two explicit edge sequences and ten seeded mixed sessions complete 220. The same input is tested in fresh processes against all four profiles. A hand-calculated refund trace anchors the model. An intentionally broken refund must fail. These are synthetic instrument tests only. They do not establish complete service parity, treatment fidelity, developer effectiveness or comparative results.

## Fulfillment extension qualification

The additional public fixture in evaluation/fulfillment.py covers 68 sessions with 872 commands spanning stock amendments, price changes, time boundaries, deterministic batch expiry, dispatch holds and notification retries. The trading day adds 269 commands for 12 customer accounts, eight SKUs and 48 orders. Together with the 220 core sessions this is 289 sessions and 3,436 response comparisons per project. These counts describe test inputs, never research outcomes. Use the full canonical command sequence as the fixture identity. Never draw different data for different profiles.

Each standalone project contains four matched Go behavior tests using its own application entry boundary. The external harness requires those tests to pass by name and checks the reference package graph against the intended direction. These are baseline-only checks. They do not restrict legitimate solution layout or act as hidden behavioral ground truth. The operator still needs to assess qualitative fidelity, including whether changed responsibilities are expressed naturally within each approach.

The reference workload models one serial order desk with concurrent HTTP submission serialized by a shared durable transport. It supports complex interactions among inventory, sales, timing, payments and notification delivery, while bounding compilation and evidence costs. It does not model independent distributed services, real payment gateways or human teams. The trading fixture emphasizes interacting decisions over load volume because every request emits full state and replay stores exact replies. Use purpose-designed larger workloads for throughput, scale or distributed coordination research.

## Edition 1 fidelity review

This is a project-side source review with independent test oracles. No external endorsement or third-party sign-off is implied. The four designs meet the selected structural probes. [Boundary checks](../verification/test_profiles.py) enforce import direction. [Disposable probes](../verification/test_fidelity.py) exercise the following distinctions outside the treatment trees.

* Conventional Go routes operations through shop.Store.Apply. Store.transition handles cancellation, stock restoration and compensation directly. The probe rejects double restoration. The shared store requires serial access.
* Hexagonal core.New receives a Store and returns Commands. The probe replaces memory with an independent implementation of the account interaction. Core imports neither stream nor memory. The borrowed view still requires discipline.
* Clean separates entity.Sale from usecase.Interactor, Gateway and Output. The probe checks capture and release directly on the entity, then exercises the test presenter in place of JSON. Book projection and gateway coordination remain application responsibilities.
* Domain-driven sales.Order.Apply emits compensation and release information. warehouse.Item owns stock and guards capacity. The probe interacts with both aggregates and checks duplicate cancellation. Commerce coordinates them within one process. This tests tactical modeling only.

A live stock balance and a balance projected from orders can incur different costs despite identical observable outputs. Shared transport and persistence are qualified separately and excluded from agent workspaces. Scope claims to that bounded core. Record changed treatment fidelity and any reviewer conflicts with each release.
