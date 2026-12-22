package trade

type Grant struct {
	Site, Holder, Job, Parent string
	Until                     int
	Revoked                   bool
}
type Vendor struct {
	Limit, Lead int
	Frozen      bool
}
type Contract struct {
	Policy, Vendor, Buyer, Officer, External, Bin, Remittance, Status string
	Version, Units, Price, Due                                        int
	Late                                                              bool
}
type Part struct {
	SKU, Material string
	Units         int
}
type Job struct {
	Site, SKU, Planner, Operator, Output, Status string
	Lines                                        []Line
	Units, Due, Value                            int
}
type Trace struct {
	Origin      string
	Bins, Picks []string
}
type Batch struct {
	Site, Clerk, Auditor, Status string
	Refs                         []string
	Value                        int
}
type Message struct {
	Batch, Status, Owner, Remote string
	Due, Until, Attempts         int
}
type Snapshot struct {
	Site                                                string
	Day, Stock, Committed, WIP, Exported, Pending, Debt int
}
type Enterprise struct {
	Grants    map[string]Grant    `json:",omitempty"`
	Vendors   map[string]Vendor   `json:",omitempty"`
	Contracts map[string]Contract `json:",omitempty"`
	Parts     map[string]Part     `json:",omitempty"`
	Jobs      map[string]Job      `json:",omitempty"`
	Traces    map[string]Trace    `json:",omitempty"`
	Batches   map[string]Batch    `json:",omitempty"`
	Messages  map[string]Message  `json:",omitempty"`
	Snapshots map[string]Snapshot `json:",omitempty"`
}
