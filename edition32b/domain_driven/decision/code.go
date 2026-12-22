// Package decision defines the shared vocabulary for command outcomes.
package decision

type Code string

const (
	OK        Code = "ok"
	Unknown   Code = "unknown"
	Missing   Code = "missing"
	Invalid   Code = "invalid"
	Duplicate Code = "duplicate"
	Conflict  Code = "conflict"
	Forbidden Code = "forbidden"
	Waiting   Code = "waiting"
	Disputed  Code = "disputed"
)
