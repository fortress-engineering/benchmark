package scheduler

import "network/wire"

var actions = map[string]struct{ service, op string }{
	"payment":   {"merchant", "send"},
	"dock":      {"merchant", "collect"},
	"label":     {"merchant", "tender"},
	"payVendor": {"supply", "remit"},
	"restock":   {"supply", "putaway"},
	"sale":      {"sales", "export"},
	"repair":    {"service", "release"},
	"produce":   {"plant", "store"},
	"freight":   {"fleet", "receive"},
	"receipt":   {"subscription", "export"},
	"relief":    {"assurance", "issue"},
	"hire":      {"rental", "settle"},
}

func (s *scheduler) deliver(l *lease, call wire.Call) wire.Result {
	j := s.Jobs[l.Job]
	action := actions[j.Kind]
	// A replacement worker must address the same peer effect after a lost reply.
	reply := call(action.service, wire.Command{Op: action.op, ID: j.Key})
	switch reply.Code {
	case "offline", "lost":
		return result("deferred")
	case "ok":
		s.finish(l, "done")
		j.Status = "succeeded"
		r := s.Runs[j.Run]
		for _, id := range r.Jobs {
			if s.Jobs[id].Status != "succeeded" {
				return result("ok")
			}
		}
		r.Status = "complete"
	}
	return result(reply.Code)
}
