# Order desk · domain-driven design

Model business invariants in the aggregates that own them. Sales owns order lifecycle and monetary values, Warehouse controls stock commitments, and Notifications controls subscriptions and delivery attempts. Commerce coordinates interactions and projects observable state. Use domain terms in APIs. Keep the business contexts independent from the wire format and from each other's private state.

Apply one command at a time. Check prerequisites before changing an aggregate. When multiple contexts participate, perform fallible work before irreversible updates and deliver each accepted business change once. Preserve deterministic event order across replays.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.
