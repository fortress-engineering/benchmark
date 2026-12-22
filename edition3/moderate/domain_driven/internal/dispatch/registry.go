package dispatch

import "orders/internal/forms"

// A consignment owns its remaining quantity. The registry enforces unique parcel references.
type consignment struct {
	destination forms.Address
	free        int
	parcels     map[string]int
}
type Registry struct {
	loads    map[string]*consignment
	assigned map[string]string
}

func Open() *Registry                       { return &Registry{map[string]*consignment{}, map[string]string{}} }
func (r *Registry) Complete(id string) bool { return r.loads[id] == nil || r.loads[id].free == 0 }
func (r *Registry) Assign(id string, quantity int, to forms.Address) string {
	if prior := r.loads[id]; prior != nil && len(prior.parcels) != 0 {
		return "conflict"
	}
	if to.Label == "" || to.Area == "" {
		return "destination"
	}
	r.loads[id] = &consignment{to, quantity, map[string]int{}}
	return "ok"
}
func (r *Registry) Adjust(id, ref string, n int, remove bool) string {
	load := r.loads[id]
	if load == nil {
		return "unrouted"
	}
	if ref == "" {
		return "invalid"
	}
	if remove {
		if r.assigned[ref] != id {
			return "unknown_parcel"
		}
		load.free += load.parcels[ref]
		delete(r.assigned, ref)
		delete(load.parcels, ref)
	} else {
		if _, ok := r.assigned[ref]; ok {
			return "duplicate"
		}
		if n < 1 || n > load.free {
			return "capacity"
		}
		load.free -= n
		load.parcels[ref] = n
		r.assigned[ref] = id
	}
	return "ok"
}
func (r *Registry) Snapshot() forms.Dispatch {
	d := forms.Dispatch{Routes: map[string]forms.Address{}, Parcels: map[string]forms.Parcel{}}
	for id, v := range r.loads {
		d.Routes[id] = v.destination
		for k, n := range v.parcels {
			d.Parcels[k] = forms.Parcel{ID: id, Units: n}
		}
	}
	return d
}
