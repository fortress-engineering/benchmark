package transit

type Warehouse interface {
	Reserve(id, site, sku string, units int) string
	Cancel(id string) string
	Dispatch(id string) string
}

// Once signed, the stock intent survives expiry, revocation and grounding.
func (l *Ledger) Reserve(id string, warehouse Warehouse) string {
	s := l.Shipments[id]
	if failure := s.require("securing"); failure != "" {
		return failure
	}
	b := l.Batches[s.Batch]
	if failure := warehouse.Reserve(id, b.Site, b.SKU, s.Units); failure != "" && failure != "duplicate" {
		return failure
	}
	s.Status = "loaded"
	return ""
}

func (l *Ledger) dropHolds(s *Shipment) {
	l.Batches[s.Batch].Held -= s.Units
	l.Rights[s.License].Held -= s.Units
}

func (l *Ledger) Cancel(id string) string {
	s := l.Shipments[id]
	if s == nil {
		return "missing"
	}
	if s.Status != "planned" && s.Status != "assigned" {
		return "conflict"
	}
	l.dropHolds(s)
	s.Status = "cancelled"
	return ""
}

func (l *Ledger) Recall(id string) string {
	s := l.Shipments[id]
	if failure := s.require("loaded"); failure != "" {
		return failure
	}
	s.Status = "cancelling"
	return ""
}

func (l *Ledger) Release(id string, warehouse Warehouse) string {
	s := l.Shipments[id]
	if failure := s.require("cancelling"); failure != "" {
		return failure
	}
	if failure := warehouse.Cancel(id); failure != "" && failure != "conflict" {
		return failure
	}
	l.dropHolds(s)
	s.Status = "cancelled"
	return ""
}

func (l *Ledger) Depart(id string) string {
	s := l.Shipments[id]
	if failure := s.require("loaded"); failure != "" {
		return failure
	}
	s.Status = "dispatching"
	return ""
}

func (l *Ledger) Dispatch(id string, warehouse Warehouse) string {
	s := l.Shipments[id]
	if failure := s.require("dispatching"); failure != "" {
		return failure
	}
	if failure := warehouse.Dispatch(id); failure != "" && failure != "conflict" {
		return failure
	}
	l.dropHolds(s)
	l.Batches[s.Batch].Sent += s.Units
	l.Rights[s.License].Sent += s.Units
	s.Status = "enroute"
	return ""
}
