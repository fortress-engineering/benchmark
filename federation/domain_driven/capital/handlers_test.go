package capital_test

import (
	"bytes"
	"reflect"
	"testing"

	"network/group/capital"
	"network/wire"
)

type command = wire.Command

type scenario struct {
	t      *testing.T
	handle wire.Handler
	state  []byte
}

func (s *scenario) run(c command, want wire.Result, peer wire.Call) {
	s.t.Helper()
	previous := bytes.Clone(s.state)
	called := false
	next, r := s.handle(s.state, c, func(service string, q command) wire.Result {
		if called || peer == nil {
			s.t.Fatalf("unexpected peer %s %+v", service, q)
		}
		called = true
		return peer(service, q)
	})
	if !reflect.DeepEqual(want, r) || called != (peer != nil) {
		s.t.Fatalf("%+v got %+v called=%t want %+v", c, r, called, want)
	}
	if (r.Code != "ok" || r.Rows != nil) && !bytes.Equal(previous, next) {
		s.t.Fatalf("%+v changed snapshot", c)
	}
	if !bytes.Equal(previous, s.state) {
		s.t.Fatal("input snapshot modified")
	}
	s.state = bytes.Clone(next)
}

func (s *scenario) write(c command) {
	s.t.Helper()
	s.run(c, wire.Result{Code: "ok"}, nil)
}

func (s *scenario) reject(c command, code string) {
	s.t.Helper()
	s.run(c, wire.Result{Code: code}, nil)
}

func (s *scenario) rows(c command, rows map[string]string) {
	s.t.Helper()
	s.run(c, wire.Result{Code: "ok", Rows: rows}, nil)
}

func (s *scenario) read(op, id, row string) {
	s.t.Helper()
	s.rows(command{Op: op, ID: id}, map[string]string{id: row})
}

func (s *scenario) fetch(c command, service, operation, id, row, want string) {
	s.t.Helper()
	s.run(c, wire.Result{Code: want}, func(name string, q command) wire.Result {
		if name != service || q != (command{Op: operation, ID: id}) {
			s.t.Fatalf("unexpected read %s %+v", name, q)
		}
		return wire.Result{Code: "ok", Rows: map[string]string{id: row}}
	})
}

// The issuing peer spends once. A lost acknowledgement leaves the next
// request bound to exactly the same service, identity and signature terms.
func (s *scenario) signAfterLoss(c, signature command) {
	s.t.Helper()
	signed := false
	peer := func(service string, q command) wire.Result {
		if service != "charter" || q != signature {
			s.t.Fatalf("bad signature %s %+v", service, q)
		}
		if !signed {
			signed = true
			return wire.Result{Code: "lost"}
		}
		return wire.Result{Code: "ok"}
	}
	s.run(c, wire.Result{Code: "deferred"}, peer)
	s.run(c, wire.Result{Code: "ok"}, peer)
}

func TestDamagedPayloadFailsBeforePeerContact(t *testing.T) {
	for _, handler := range []wire.Handler{capital.Factor, capital.Control} {
		t.Run("corrupt", func(t *testing.T) {
			state, _ := handler(nil, command{Op: "advance", Day: 2}, nil)
			state[len(state)-1] ^= 1
			defer func() {
				if recover() == nil {
					t.Fatal("accepted corrupted payload")
				}
			}()
			handler(state, command{Op: "advance", Day: 3}, nil)
		})
	}
}
