# Order desk · Clean Architecture

Business entities own lifecycle and amount rules. Application use cases coordinate capabilities and present state. Source dependencies point inward. Keep entity code independent of application messages, storage and transport. The outer adapter implements the application's gateway and output boundary. Compose it in the executable.

Each request has a serial execution window. The gateway supplies a book whose maps can share storage with the live session. Finish validating before committing changes. Reports project commercial obligations into stock and revenue. Preserve deterministic event order and do not store a second mutable balance merely to simplify presentation.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.
