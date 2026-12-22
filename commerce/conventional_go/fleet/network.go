package fleet

import "network/wire"

type terminal struct {
	Kind     string
	Capacity int
	Unloaded map[int]int
}

type lane struct {
	From, To             string
	Days, Toll, Distance int
	Blocked              bool
}

func validKind(kind string) bool { return kind == "cold" || kind == "dry" }
func positive(n int) bool        { return n >= 1 && n <= 1_000_000 }

func (f *fleet) network(c wire.Command) wire.Result {
	switch c.Op {
	case "terminal":
		if f.Terminals[c.ID] != nil {
			return result("duplicate")
		}
		if !validKind(c.Kind) || !positive(c.Units) {
			return result("invalid")
		}
		f.Terminals[c.ID] = &terminal{Kind: c.Kind, Capacity: c.Units, Unloaded: make(map[int]int)}
	case "lane":
		if f.Lanes[c.ID] != nil {
			return result("duplicate")
		}
		if f.Terminals[c.Site] == nil || f.Terminals[c.Ref] == nil {
			return result("missing")
		}
		if c.Site == c.Ref || c.Day < 1 || c.Day > 60 || !positive(c.Amount) || c.Tax < 1 || c.Tax > 10000 {
			return result("invalid")
		}
		f.Lanes[c.ID] = &lane{From: c.Site, To: c.Ref, Days: c.Day, Toll: c.Amount, Distance: c.Tax}
	case "embargo", "reopen":
		l := f.Lanes[c.ID]
		if l == nil {
			return result("missing")
		}
		block := c.Op == "embargo"
		if block == l.Blocked {
			return result("conflict")
		}
		l.Blocked = block
	case "handling":
		t := f.Terminals[c.ID]
		if t == nil {
			return result("missing")
		}
		if c.Day < 1 || c.Day > lastDay {
			return result("invalid")
		}
		used := t.Unloaded[c.Day]
		return row(c.ID, t.Capacity, used, t.Capacity-used)
	}
	return result("ok")
}
