package stream

import "orders/internal/core"

type Sink interface{ Encode(any) error }
type Adapter struct{ Target core.Commands }

func (a Adapter) Dispatch(c core.Command, reply Sink) error {
	code, state := a.Target.Handle(c)
	return reply.Encode(struct {
		Code  string
		State core.State
	}{code, state})
}
