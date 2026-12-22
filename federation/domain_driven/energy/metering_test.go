package energy_test

import (
	"bytes"
	"testing"

	"network/group/energy"
)

func facility(id string) exchange {
	return exchange{"outage", cmd{Op: "facility", ID: id}, "ok", "Asset:Unit:Custodian:9:Plant:operating:0"}
}

func TestDeviceControls(t *testing.T) {
	s := scenario{t: t, handle: energy.Metering}
	s.fails(cmd{Op: "install", ID: "M", Ref: "F", Actor: "O"}, "invalid")
	install := cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 10}
	peer := facility("F")
	peer.code = "lost"
	s.fails(install, "deferred", peer)
	peer.code = "ok"
	peer.row = "A:U:C:9:Plant:down:5"
	s.fails(install, "conflict", peer)
	s.ok(install, facility("F"))
	s.fails(cmd{Op: "install", ID: "M2", Ref: "F", Actor: "O"}, "duplicate")
	s.fails(cmd{Op: "packet", ID: "P", Ref: "M", Day: 0, Version: 2}, "invalid")
	s.fails(cmd{Op: "packet", ID: "P", Ref: "M", Day: 1, Amount: 11, Version: 2}, "upgrade")
	s.fails(cmd{Op: "packet", ID: "P", Ref: "M", Day: 1, Tax: 1}, "invalid")
	s.ok(cmd{Op: "packet", ID: "P", Ref: "M", Day: 1, Amount: 8})
	s.fails(cmd{Op: "packet", ID: "Q", Ref: "M", Day: 1, Version: 4}, "duplicate")
	s.read(cmd{Op: "reading", ID: "P"}, rows{"P": "M:1:8:valid:8:0"})
	s.fails(cmd{Op: "upgrade", ID: "M", Actor: "X"}, "conflict")
	s.ok(cmd{Op: "isolate", ID: "M"})
	s.fails(cmd{Op: "upgrade", ID: "M", Actor: "X"}, "denied")
	s.ok(cmd{Op: "upgrade", ID: "M", Actor: "O"})
	s.fails(cmd{Op: "upgrade", ID: "M", Actor: "O"}, "conflict")
	s.fails(cmd{Op: "packet", ID: "Q", Ref: "M", Day: 2}, "conflict")
	s.ok(cmd{Op: "adjust", ID: "Q", Ref: "P", Amount: 1, Tax: 10, Actor: "O"})
	s.fails(cmd{Op: "adjust", ID: "R", Ref: "P", Actor: "X"}, "conflict")
	s.fails(cmd{Op: "validate", ID: "Q", Actor: "O"}, "separation")
	s.ok(cmd{Op: "validate", ID: "Q", Actor: "X"})
	s.ok(cmd{Op: "reconnect", ID: "M"})
	s.ok(cmd{Op: "packet", ID: "V", Ref: "M", Day: 2, Amount: 2, Version: 1})
	s.ok(cmd{Op: "packet", ID: "Z", Ref: "M", Day: 3, Amount: 10, Tax: 10, Version: 2})
	if bytes.Contains(s.snapshot, []byte(`"Scalar"`)) {
		t.Fatal("legacy storage after upgrade")
	}
	s.read(cmd{Op: "trace", ID: "P"}, rows{"P": "-:replaced", "Q": "P:valid"})
	s.read(cmd{Op: "reading", ID: "Q", Version: 1}, rows{"Q": "M:1:-9:valid"})
	s.ok(cmd{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 3})
	s.ok(cmd{Op: "propose", ID: "W", Actor: "O"})
	s.ok(cmd{Op: "seal", ID: "W", Actor: "X"})
	s.read(cmd{Op: "consumption", ID: "W", Version: 1}, rows{"W": "Unit:F:1:3:-7"})
	s.read(cmd{Op: "consumption", ID: "W"}, rows{"W": "Unit:F:1:3:13:20:2:0"})
}

func TestCancelledEstimatesAndPeriodIntegrity(t *testing.T) {
	s := scenario{t: t, handle: energy.Metering}
	s.ok(cmd{Op: "install", ID: "M", Ref: "F", Actor: "O", Amount: 10}, facility("F"))
	s.fails(cmd{Op: "window", ID: "W", Ref: "M", Day: 96, Units: 2}, "invalid")
	s.ok(cmd{Op: "window", ID: "W", Ref: "M", Day: 1, Units: 4})
	s.fails(cmd{Op: "window", ID: "A", Ref: "M", Day: 2, Units: 4}, "gap")
	s.fails(cmd{Op: "window", ID: "A", Ref: "M", Day: 1, Units: 1}, "pending")
	s.fails(cmd{Op: "estimate", ID: "E", Ref: "W", Day: 5, Actor: "X"}, "outside")
	s.ok(cmd{Op: "estimate", ID: "E", Ref: "W", Day: 1, Actor: "O", Amount: 10})
	s.fails(cmd{Op: "estimate", ID: "G", Ref: "W", Day: 2, Actor: "O", Amount: 11}, "invalid")
	s.fails(cmd{Op: "estimate", ID: "G", Ref: "W", Day: 2, Actor: "O"}, "quota")
	s.ok(cmd{Op: "packet", ID: "D", Ref: "M", Day: 4, Amount: 9})
	s.read(cmd{Op: "gaps", ID: "W"}, rows{"2": "missing", "3": "missing", "4": "suspect"})
	s.fails(cmd{Op: "adjust", ID: "B", Ref: "D", Actor: "X"}, "denied")
	s.fails(cmd{Op: "adjust", ID: "B", Ref: "D", Actor: "O", Amount: 11}, "frozen")
	s.fails(cmd{Op: "propose", ID: "W", Actor: "O"}, "incomplete")
	s.ok(cmd{Op: "packet", ID: "C", Ref: "M", Day: 3, Amount: 3})
	s.ok(cmd{Op: "packet", ID: "B", Ref: "M", Day: 2, Amount: 2})
	s.ok(cmd{Op: "isolate", ID: "M"})
	s.ok(cmd{Op: "validate", ID: "D", Actor: "I"})
	s.read(cmd{Op: "gaps", ID: "W"}, rows{})
	s.ok(cmd{Op: "propose", ID: "W", Actor: "O"})
	s.fails(cmd{Op: "seal", ID: "W", Actor: "O"}, "separation")
	s.ok(cmd{Op: "cancel", ID: "W"})
	s.ok(cmd{Op: "window", ID: "A", Ref: "M", Day: 1, Units: 1})
	s.fails(cmd{Op: "propose", ID: "A", Actor: "O"}, "quota")
	s.ok(cmd{Op: "cancel", ID: "A"})
	s.ok(cmd{Op: "adjust", ID: "R", Ref: "E", Actor: "O", Amount: 0})
	s.read(cmd{Op: "period", ID: "W"}, rows{"W": "M:1:4:cancelled:1:10"})
	s.ok(cmd{Op: "window", ID: "Z", Ref: "M", Day: 1, Units: 4})
	s.ok(cmd{Op: "propose", ID: "Z", Actor: "O"})
	s.ok(cmd{Op: "seal", ID: "Z", Actor: "I"})
	s.fails(cmd{Op: "adjust", ID: "Y", Ref: "D", Actor: "O"}, "sealed")
	s.ok(cmd{Op: "reconnect", ID: "M"})
	s.fails(cmd{Op: "packet", ID: "Y", Ref: "M", Day: 3, Version: 3}, "sealed")
	s.read(cmd{Op: "consumption", ID: "Z"}, rows{"Z": "Unit:F:1:4:14:0:9:0"})
	s.read(cmd{Op: "instrument", ID: "M"}, rows{"M": "F:Unit:O:online:10:1:4"})
}
