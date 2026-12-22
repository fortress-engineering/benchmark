package warranty

// Lookup returns a copy. Logistics has no authority to amend an entitlement.
func (r *Register) Lookup(key string) (Authorization, bool) {
	a, ok := r.issued[key]
	return a, ok
}
