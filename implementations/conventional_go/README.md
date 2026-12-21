# Order desk · conventional Go

The command-line program owns JSON framing. Business operations live in the internal shop package. Store holds the live data for one serial session. Use direct package calls and small functions grouped by business operation. Keep validation and each complete state update together. The calling process serializes commands. A rejection must leave every observable collection unchanged.

Use integer cents and ordinary maps. Reuse the existing pricing rule when changing a reservation. Clearing a reservation must extinguish outstanding timers. A successful shipping transition is responsible for any corresponding announcement. Preserve observable event order, including ties on a business day.

## Development

Use a 64-bit Go toolchain. Run `go test ./...`, `go vet ./...` and `go build .` from the module root. Format Go sources with gofmt. The isolated controller exposes equivalent test, vet, build and format checks. Standard library only. Keep the JSON-lines interface stable and emit a complete response per command. Add focused regression tests and update guidance for changed behavior.
