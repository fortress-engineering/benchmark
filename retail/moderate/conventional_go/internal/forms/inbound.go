package forms

type Purchase struct {
	SKU, Supplier, Buyer, Approver, Status, Bill         string
	Units, Price, Received, Accepted, Rejected, Invoiced int
}
type Lot struct {
	PO, Receiver, Inspector string
	Units, Accepted         int
}
type Supply struct {
	Purchases map[string]Purchase `json:",omitempty"`
	Lots      map[string]Lot      `json:",omitempty"`
}
