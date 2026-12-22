package application

import "network/internal/domain"

// The host supplies a private working copy per invocation. Only successful
// writes are committed. Remote calls can commit independently.
type Command struct {
	Op, ID, Ref, SKU, Site, Actor, Kind string
	Units, Amount, Tax, Day             int
}
type Result struct {
	Fault domain.Fault
	Key   string
	View  any
}

func outcome(f domain.Fault) Result { return Result{Fault: f} }
func read[T any](id string, value *T) Result {
	if value == nil {
		return outcome(missing)
	}
	return Result{Key: id, View: *value}
}

const (
	missing   domain.Fault = "missing"
	duplicate domain.Fault = "duplicate"
	unknown   domain.Fault = "unknown"
)

type Receiving interface {
	Dock(id string, expected domain.Intake) domain.Fault
	Receipt(id string) (domain.Receipt, domain.Fault)
}
type Clearing interface {
	Clear(id, kind string, amount int, reconcile bool) domain.Fault
}
type Shipping interface {
	Book(id, ref, site string, units int) domain.Fault
	Track(id string) domain.Fault
}
type Providers struct {
	Receiving
	Clearing
	Shipping
}
