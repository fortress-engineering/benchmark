package energy_test

import (
	"bytes"
	"maps"
	"testing"

	"network/group/energy"
	"network/wire"
)

type cmd = wire.Command
type rows = map[string]string

type scenario struct {
	t        *testing.T
	handle   wire.Handler
	snapshot []byte
}

type exchange struct {
	service   string
	request   cmd
	code, row string
}

func (s *scenario) expect(c cmd, code string, expected rows, calls ...exchange) {
	s.t.Helper()
	count := 0
	call := func(service string, request cmd) wire.Result {
		s.t.Helper()
		if count >= len(calls) || service != calls[count].service || request != calls[count].request {
			s.t.Fatalf("%+v unexpected peer request %s %+v", c, service, request)
		}
		x := calls[count]
		count++
		reply := wire.Result{Code: x.code}
		if x.row != "" {
			reply.Rows = rows{request.ID: x.row}
		}
		return reply
	}
	before := bytes.Clone(s.snapshot)
	next, reply := s.handle(s.snapshot, c, call)
	if count != len(calls) || reply.Code != code || (reply.Rows == nil) != (expected == nil) || !maps.Equal(reply.Rows, expected) {
		s.t.Fatalf("%+v got %+v with %d calls, want %q %v with %d calls", c, reply, count, code, expected, len(calls))
	}
	if (code != "ok" || expected != nil) && !bytes.Equal(before, next) {
		s.t.Fatalf("%+v changed payload", c)
	}
	s.snapshot = next
}

func (s *scenario) ok(c cmd, calls ...exchange) {
	s.t.Helper()
	s.expect(c, "ok", nil, calls...)
}

func (s *scenario) read(c cmd, expected rows) {
	s.t.Helper()
	s.expect(c, "ok", expected)
}

func (s *scenario) fails(c cmd, code string, calls ...exchange) {
	s.t.Helper()
	s.expect(c, code, nil, calls...)
}

func TestArchiveRejectsCorruptOrWrongAuthority(t *testing.T) {
	s := scenario{t: t, handle: energy.Metering}
	s.ok(cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 50}, facility("F"))
	check := func(h wire.Handler, data []byte) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatal("accepted invalid storage")
			}
		}()
		h(data, cmd{Op: "instrument", ID: "M"}, nil)
	}
	check(energy.Grid, s.snapshot)
	check(energy.Metering, []byte{})
	check(energy.Metering, bytes.Replace(s.snapshot, []byte("online"), []byte("offline"), 1))
}
