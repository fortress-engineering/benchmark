// Package plant owns the engineering, shop floor and accounting decisions
// of a single manufacturing authority.
package plant

import "network/application"

type Factory struct {
	Today       int
	Recipes     map[string]*Recipe
	Ingredients map[string]Ingredient
	Shifts      map[string]*Shift
	Jobs        map[string]*Job
	Slips       map[string]*Slip
	Samples     map[string]Sample
	Journal     map[string]Entry
	Statements  map[string]Statement
}

func New() *Factory {
	return &Factory{
		Today:       1,
		Recipes:     make(map[string]*Recipe),
		Ingredients: make(map[string]Ingredient),
		Shifts:      make(map[string]*Shift),
		Jobs:        make(map[string]*Job),
		Slips:       make(map[string]*Slip),
		Samples:     make(map[string]Sample),
		Journal:     make(map[string]Entry),
		Statements:  make(map[string]Statement),
	}
}

const lastDay = 365000

func (f *Factory) Advance(day int) application.Status {
	if day <= f.Today || day > lastDay {
		return "stale"
	}
	f.Today = day
	return application.OK
}
