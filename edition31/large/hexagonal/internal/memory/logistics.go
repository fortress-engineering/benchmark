package memory

import (
	"orders/internal/core"
	"orders/internal/trade"
)

func (s *Inventory) SetDepot(key string, d trade.Depot) { put(&s.data.Depots, key, d) }

func (s *Inventory) SetBin(key string, b trade.Bin) { put(&s.data.Bins, key, b) }

func (s *Inventory) writeBins(changes core.BinChanges) {
	for key, b := range changes {
		s.SetBin(key, b)
	}
}

func (s *Inventory) RecordCount(c trade.Count, b trade.Bin) {
	s.SetBin(c.Bin, b)
	s.data.Counts = append(s.data.Counts, c)
}

func (s *Inventory) MoveStock(key string, m trade.Move, bin string, b trade.Bin) {
	s.SetBin(bin, b)
	put(&s.data.Moves, key, m)
}

func (s *Inventory) SavePick(key string, p trade.Pick, changes core.BinChanges) {
	s.writeBins(changes)
	put(&s.data.Picks, key, p)
}

func (s *Inventory) SaveRMA(key string, r trade.RMA, changes core.BinChanges) {
	s.writeBins(changes)
	put(&s.data.RMAs, key, r)
}

func (s *Inventory) RecordRecall(key string, r trade.Recall, changes core.BinChanges) {
	s.writeBins(changes)
	put(&s.data.Recalls, key, r)
}

func (s *Inventory) SetPolicy(key string, p trade.Policy) { put(&s.data.Policies, key, p) }

func (s *Inventory) SaveForecast(key string, f trade.Forecast) { put(&s.data.Forecasts, key, f) }
