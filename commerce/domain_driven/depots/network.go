// Package depots owns the directed service network and daily unloading rights.
package depots

import "network/decision"

type Network struct {
	Terminals map[string]*Terminal
	Lanes     map[string]*Lane
}
type Terminal struct {
	Kind     string
	Capacity int
	Unloaded map[int]int
}
type Lane struct {
	From, To       string
	Days, Toll, KM int
	Blocked        bool
}

func New() Network { return Network{map[string]*Terminal{}, map[string]*Lane{}} }

func (n Network) Open(id, kind string, capacity int) decision.Code {
	if n.Terminals[id] != nil {
		return decision.Duplicate
	}
	if (kind != "dry" && kind != "cold") || capacity < 1 || capacity > 1000000 {
		return decision.Invalid
	}
	n.Terminals[id] = &Terminal{kind, capacity, map[int]int{}}
	return decision.OK
}

func (t *Terminal) Admit(day, pieces int) decision.Code {
	if t.Unloaded[day]+pieces > t.Capacity {
		return "capacity"
	}
	t.Unloaded[day] += pieces
	return decision.OK
}

func (n Network) Connect(id string, l Lane) decision.Code {
	if n.Lanes[id] != nil {
		return decision.Duplicate
	}
	if n.Terminals[l.From] == nil || n.Terminals[l.To] == nil {
		return decision.Missing
	}
	if l.From == l.To || l.Days < 1 || l.Days > 60 || l.Toll < 1 || l.Toll > 1000000 || l.KM < 1 || l.KM > 10000 {
		return decision.Invalid
	}
	n.Lanes[id] = &l
	return decision.OK
}

func (l *Lane) Embargo(block bool) decision.Code {
	if l == nil {
		return decision.Missing
	}
	if l.Blocked == block {
		return decision.Conflict
	}
	l.Blocked = block
	return decision.OK
}
