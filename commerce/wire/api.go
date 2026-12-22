// Package wire implements the shared command and snapshot transport.
// It contains no merchant, warehouse or refund policy.
package wire

type Command struct {
	Op, ID, Ref, Key, SKU, Site, Actor, Kind string
	Units, Amount, Tax, Day, Version         int
}

type Result struct {
	Code string
	Rows map[string]string
}

type Call func(service string, request Command) Result
type Handler func(previous []byte, c Command, call Call) ([]byte, Result)

type envelope struct {
	Command
	Service, Fault, Cut string
	Format              int
}

func result(code string) Result { return Result{Code: code} }
