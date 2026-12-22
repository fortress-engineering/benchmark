package adapter

import (
	"encoding/json"

	"pilot/internal/settlement"
)

// Snapshot holds only the host's current or staged merchant bytes.
type Snapshot struct {
	Data []byte
}

func (s *Snapshot) Load() settlement.Ledger {
	if len(s.Data) == 0 {
		return settlement.NewLedger()
	}
	var ledger settlement.Ledger
	if err := json.Unmarshal(s.Data, &ledger); err != nil {
		panic(err)
	}
	return ledger
}

func (s *Snapshot) Save(ledger settlement.Ledger) {
	data, err := json.Marshal(ledger)
	if err != nil {
		panic(err)
	}
	s.Data = data
}
