// Package costing values production and owns the immutable factory books.
package costing

// Batch is a valuation input, independent of the shop floor's workflow.
// A finished batch can have costs before it has a final disposition.
type Batch struct {
	Planner, Team, Signer        string
	StandardMaterials, Materials int
	Reserved, Minutes, Rate      int
	Due, Finished, Good          int
	Waste, Stocked               bool
}

type Variance struct {
	Standard, MaterialDelta, LaborDelta, Actual int
	UnitCost, Remainder, Loss, LateDays         int
}

func (b Batch) Actual() int {
	return b.Materials + b.Minutes*b.Rate
}

func (b Batch) Variance() Variance {
	v := Variance{
		Standard:      b.StandardMaterials + b.Reserved*b.Rate,
		MaterialDelta: b.Materials - b.StandardMaterials,
		LaborDelta:    (b.Minutes - b.Reserved) * b.Rate,
		Actual:        b.Actual(), LateDays: max(0, b.Finished-b.Due),
	}
	if b.Good > 0 {
		v.UnitCost, v.Remainder = v.Actual/b.Good, v.Actual%b.Good
	}
	if b.Waste {
		v.Loss = v.Actual
	}
	return v
}
