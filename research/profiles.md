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

## Applying the profiles beyond retail

The order desk supplies the named probes in the table. Within a network
service, check the same dependency direction against its actual responsibilities.
A Go driving port can be a concrete exported set of application methods.
A driven port must admit a real alternative, including persistence and retry.
Test changes to provider behavior, not just nominal interface conformance.
A typed return owned by a Clean use case can serve as an output boundary
when a separate outer presenter converts it to the transport. Test that a
different presenter can consume the result without moving business rules.
An adapter deciding eligibility is a defect.

Record overlap and exceptions. In particular, distinguish a shared pure record
with serialization tags from an inward dependency on an application command,
transport implementation or gateway. Shared shapes still create coupling.
Count them and preserve the review judgment. Do not infer a layer boundary
from a directory name. Classify profiles before looking at performance data.

## File and responsibility review

Review each exported treatment, including its ancestors and shared host. Record
the exact path and byte identity, supported operation, responsible concept,
reachable entry point or conditional requirement, dependency direction and
candidate simplification for every production file. Trace at least one change
from a business requirement through the public observation in each service.
A file count, successful compile or package name cannot establish fidelity.

Independently review each profile twice. First inspect the ownership of decisions
without using performance results. Then challenge apparent differences against
viable simpler alternatives within that profile. Keep disagreements, corrected
files and rechecks. A reviewer cannot certify their own implementation. A shared
host or transport driver belongs to the environment inventory. Check that it
does not implement policy on behalf of one profile. Record exceptions such as
OS-specific locking separately from application code.

Do not impose extra indirection to make treatments look different. A candidate
is ineligible if its defining responsibilities are absent, if a purported port
cannot be replaced, if an inner rule depends on a presentation or transport
package contrary to its profile, or if effective policy is reduced to duplicated
wrappers around a common implementation.
