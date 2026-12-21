# Order desk · ports and adapters

The application core defines the Commands input and Store output ports. Compose adapters in the process entry point. Keep application policies in core and transport or storage mechanics in adapters. Extend a port only when an interaction requires it. Never import adapters from the core.

The memory adapter provides a live view borrowed for one serial operation. Use store methods for writes. Check every precondition before issuing any changes. The outer service journals a command as one unit. Keep pricing, scheduling and notice decisions independent from encoding. Preserve deterministic event order across replays.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.
