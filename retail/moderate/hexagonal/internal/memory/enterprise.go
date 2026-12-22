package memory

import (
	"orders/internal/core"
	"orders/internal/trade"
)

func (s *Inventory) SaveGrant(key string, g trade.Grant) { put(&s.data.Grants, key, g) }

func (s *Inventory) SaveVendor(key string, v trade.Vendor) { put(&s.data.Vendors, key, v) }

func (s *Inventory) SaveContract(key string, c trade.Contract) { put(&s.data.Contracts, key, c) }

func (s *Inventory) Unload(key string, c trade.Contract, b trade.Bin) {
	s.SetBin(c.Bin, b)
	s.SaveContract(key, c)
}

func (s *Inventory) SavePart(key string, p trade.Part) { put(&s.data.Parts, key, p) }

func (s *Inventory) RemovePart(key string) { delete(s.data.Parts, key) }

func (s *Inventory) SaveJob(key string, j trade.Job, changes core.BinChanges) {
	s.writeBins(changes)
	put(&s.data.Jobs, key, j)
}

func (s *Inventory) RecordTrace(key string, t trade.Trace, changes core.BinChanges) {
	s.writeBins(changes)
	put(&s.data.Traces, key, t)
}

func (s *Inventory) SaveBatch(key string, b trade.Batch) { put(&s.data.Batches, key, b) }

func (s *Inventory) SaveSnapshot(key string, snapshot trade.Snapshot) {
	put(&s.data.Snapshots, key, snapshot)
}

func (s *Inventory) SaveMessage(key string, m trade.Message) { put(&s.data.Messages, key, m) }

func (s *Inventory) PublishStatus(key string, m trade.Message, b trade.Batch) {
	s.SaveBatch(m.Batch, b)
	s.SaveMessage(key, m)
}
