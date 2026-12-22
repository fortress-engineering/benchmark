// Package application defines the shared transaction boundary for one authority.
package application

type Status string

const (
	OK        Status = "ok"
	Duplicate Status = "duplicate"
	Invalid   Status = "invalid"
	Missing   Status = "missing"
	Conflict  Status = "conflict"
	Shortage  Status = "shortage"
	Forbidden Status = "forbidden"
	Disputed  Status = "disputed"
	Waiting   Status = "waiting"
	Unknown   Status = "unknown"
)

// Repository loads an isolated working copy. Commit stages the replacement
// for the host's atomic write while the same authority lock is still held.
type Repository[T any] interface {
	Load() *T
	Commit(*T)
}

func Update[T any](store Repository[T], change func(*T) Status) Status {
	state := store.Load()
	status := change(state)
	if status == OK {
		store.Commit(state)
	}
	return status
}
