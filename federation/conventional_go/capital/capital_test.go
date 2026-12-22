package capital

import (
	"bytes"
	"reflect"
	"testing"

	"network/wire"
)

type session struct {
	t        *testing.T
	handle   wire.Handler
	snapshot []byte
	call     wire.Call
}

func (s *session) peer(service string, request wire.Command, status, value string) {
	s.t.Helper()
	s.call = func(to string, c wire.Command) wire.Result {
		s.t.Helper()
		if to != service || c != request {
			s.t.Fatalf("unexpected peer call %s %+v, want %s %+v", to, c, service, request)
		}
		s.call = nil
		r := wire.Result{Code: status}
		if value != "" {
			r.Rows = map[string]string{c.ID: value}
		}
		return r
	}
}

func (s *session) run(c wire.Command, want string) map[string]string {
	s.t.Helper()
	next, r := s.handle(bytes.Clone(s.snapshot), c, func(to string, q wire.Command) wire.Result {
		s.t.Helper()
		if s.call == nil {
			s.t.Fatalf("unplanned call %s %+v", to, q)
		}
		return s.call(to, q)
	})
	if s.call != nil {
		s.t.Fatalf("no peer call for %+v", c)
	}
	if r.Code != want {
		s.t.Fatalf("%+v got %+v, want %s", c, r, want)
	}
	if (want != "ok" || r.Rows != nil) && !bytes.Equal(next, s.snapshot) {
		s.t.Fatalf("snapshot changed on %+v", c)
	}
	if want != "ok" && r.Rows != nil {
		s.t.Fatalf("error with rows on %+v", c)
	}
	s.snapshot = next
	return r.Rows
}

func (s *session) ok(commands ...wire.Command) {
	s.t.Helper()
	for _, c := range commands {
		if s.run(c, "ok") != nil {
			s.t.Fatalf("mutation returned rows on %+v", c)
		}
	}
}

func (s *session) rows(c wire.Command, want map[string]string) {
	s.t.Helper()
	if got := s.run(c, "ok"); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("%+v got %v, want %v", c, got, want)
	}
}

func (s *session) read(op, id, value string) {
	s.t.Helper()
	s.rows(wire.Command{Op: op, ID: id}, map[string]string{id: value})
}
