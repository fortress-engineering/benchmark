package treasury

// Ports expose business operations independent of the wire protocol.
// A delivery with uncertain outcome returns deferred.
type Directory interface {
	Unit(id string) (company string, active bool, code string)
}

type Authority interface {
	Sign(request, mandate, unit, holder, role string, principal int) string
}

type Instruction struct {
	Source, Target, Channel string
	Principal, Toll         int
}

type Clearing interface {
	Commit(id string, i Instruction) string
	Find(id string, i Instruction) string
	Reverse(id string, i Instruction) string
	Record(id string) (i Instruction, status, code string)
}
