package transit

// Once approved, the quantity is fixed. Warehouse retries only replay
// the operation associated with the current durable shipment state.
func (t Control) Reserve(id string) string {
	s := t.Shipments[id]
	if err := s.Require("securing"); err != "" {
		return err
	}
	b := t.Batches[s.Batch]
	if err := t.Partners.Reserve(id, b.Site, b.SKU, s.Units); err != "" && err != "duplicate" {
		return err
	}
	s.Status = "loaded"
	return ""
}
func (t Control) Recall(id string) string {
	s := t.Shipments[id]
	if err := s.Require("loaded"); err != "" {
		return err
	}
	s.Status = "cancelling"
	return ""
}
func (t Control) Release(id string) string {
	s := t.Shipments[id]
	if err := s.Require("cancelling"); err != "" {
		return err
	}
	if err := t.Partners.Cancel(id); err != "" && err != "conflict" {
		return err
	}
	t.rights(s).Release(s.Units)
	s.Status = "cancelled"
	return ""
}
func (t Control) Depart(id string) string {
	s := t.Shipments[id]
	if err := s.Require("loaded"); err != "" {
		return err
	}
	s.Status = "dispatching"
	return ""
}
func (t Control) Dispatch(id string) string {
	s := t.Shipments[id]
	if err := s.Require("dispatching"); err != "" {
		return err
	}
	if err := t.Partners.Dispatch(id); err != "" && err != "conflict" {
		return err
	}
	t.rights(s).Dispatch(s.Units)
	s.Status = "enroute"
	return ""
}
func (t Control) Receive(id, actor string, units int) string {
	s := t.Shipments[id]
	if err := s.Require("enroute"); err != "" {
		return err
	}
	return s.Receive(actor, t.Carriers[s.Carrier].Dispatcher, units, t.Today)
}
func (t Control) Survey(id, actor string, price int) string {
	s := t.Shipments[id]
	if err := s.Require("short"); err != "" {
		return err
	}
	return s.Survey(actor, t.Carriers[s.Carrier].Dispatcher, price)
}
func (t Control) Recover(id string, units int) string { return t.Shipments[id].Recover(units) }
func (t Control) Settle(id string, amount int) string { return t.Shipments[id].Settle(amount) }

type Arrival struct{ Day, Delay, Received, Missing int }

func (t Control) Arrivals(carrier string) (map[string]Arrival, string) {
	if t.Carriers[carrier] == nil {
		return nil, "missing"
	}
	arrived := make(map[string]Arrival)
	for id, s := range t.Shipments {
		if s.Carrier == carrier && s.Arrived != 0 {
			arrived[id] = Arrival{s.Arrived, s.Arrived - s.Day, s.Received, s.Missing()}
		}
	}
	return arrived, ""
}
