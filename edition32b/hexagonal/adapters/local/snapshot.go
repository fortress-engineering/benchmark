package local

import "encoding/json"

// Snapshot is scoped to one locked invocation. An unreadable snapshot must
// stop the invocation rather than silently reinitialize the authority.
type Snapshot[T any] struct {
	Bytes []byte
	Fresh func() *T
}

func (s *Snapshot[T]) Load() *T {
	state := s.Fresh()
	if s.Bytes != nil {
		if err := json.Unmarshal(s.Bytes, state); err != nil {
			panic(err)
		}
	}
	return state
}
func (s *Snapshot[T]) Commit(state *T) {
	next, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	s.Bytes = next
}
