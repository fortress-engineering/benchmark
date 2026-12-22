package filing

// A sender owns its whole series. Allocation spans periods, while replacement
// and supersession are local to a single period within that series.
type sender struct {
	Unit, Company, Officer, Status string
	Protocol, LastSerial           int
	Returns                        map[string]*taxReturn
}

func (s *sender) suspend() string {
	if s.Status != "enabled" {
		return "conflict"
	}
	s.Status = "suspended"
	return ""
}

func (s *sender) restore() string {
	if s.Status != "suspended" {
		return "conflict"
	}
	s.Status = "enabled"
	return ""
}

func (s *sender) modernize() string {
	if s.Protocol != 1 {
		return "conflict"
	}
	s.Protocol = 2
	return ""
}

// A live child blocks another draft even after rejection. Only voiding
// the child releases its place in the series.
func (s *sender) prepare(id, parent, preparer string, period int) string {
	if parent != "" {
		prior := s.Returns[parent]
		if prior.Status != "accepted" {
			return "conflict"
		}
		period = prior.Period
	}
	if s.Status != "enabled" {
		return "conflict"
	}
	if period < 1 || period > 365000 {
		return "invalid"
	}
	if preparer == s.Officer {
		return "separation"
	}
	for _, r := range s.Returns {
		if r.Period == period && r.Parent == parent && r.Status != "void" {
			return "duplicate"
		}
	}
	s.Returns[id] = &taxReturn{
		Period: period, Protocol: s.Protocol, Parent: parent, Preparer: preparer, Status: "draft",
		Items: make(map[string]*item),
	}
	return ""
}

func (s *sender) submit(senderID, id string) string {
	r := s.Returns[id]
	if r.Status != "draft" {
		return "conflict"
	}
	included := r.included()
	if len(included) == 0 {
		return "empty"
	}
	if len(included) > 64 {
		return "limit"
	}
	s.LastSerial++
	r.Serial = s.LastSerial
	r.Payload = r.envelope(senderID, included)
	r.Status = "submitted"
	return ""
}

type decision struct{ State, Reason string }

func (s *sender) poll(id string, status func() (decision, string)) string {
	r := s.Returns[id]
	if r.Status != "pending" {
		return "conflict"
	}
	d, err := status()
	if err != "" {
		return err
	}
	switch d.State {
	case "pending":
		return "waiting"
	case "rejected":
		r.Status, r.Reason = "rejected", d.Reason
	case "accepted":
		if r.Parent != "" {
			s.Returns[r.Parent].Status = "superseded"
		}
		r.Status = "accepted"
	default:
		return "corrupt"
	}
	return ""
}
