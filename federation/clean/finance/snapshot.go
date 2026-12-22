package finance

import (
	"crypto/sha256"
	"encoding/json"

	"network/group/finance/domain"
	"network/group/finance/usecase"
)

// The checksum covers the service discriminator as well as the complete
// document. A damaged snapshot must never be treated as a fresh authority.
type snapshot struct {
	Data   json.RawMessage
	Digest [sha256.Size]byte
}

func digest(service string, data []byte) [sha256.Size]byte {
	h := sha256.New()
	h.Write([]byte(service))
	h.Write(data)
	var result [sha256.Size]byte
	h.Sum(result[:0])
	return result
}

func encode(service string, state any) []byte {
	data, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	payload, err := json.Marshal(snapshot{Data: data, Digest: digest(service, data)})
	if err != nil {
		panic(err)
	}
	return payload
}

func decode(service string, previous []byte, state any) bool {
	var s snapshot
	return json.Unmarshal(previous, &s) == nil && s.Digest == digest(service, s.Data) && json.Unmarshal(s.Data, state) == nil
}

// Generation one records contain just the right. Generation two always
// writes all three terms, including the zero limits of unlimited grants.
type storedMandate struct {
	domain.Right
	*domain.Terms
}

type directoryFile struct {
	Generation, Today int
	Companies         map[string]*domain.Company
	Units             map[string]*domain.Unit
	Mandates          map[string]storedMandate
	Receipts          map[string]domain.Receipt
}

func saveRegistry(r *usecase.Registry) []byte {
	d := directoryFile{
		Generation: r.Generation, Today: r.Today,
		Companies: r.Companies, Units: r.Units, Receipts: r.Receipts,
		Mandates: make(map[string]storedMandate, len(r.Mandates)),
	}
	for id, m := range r.Mandates {
		record := storedMandate{Right: m.Right}
		if r.Generation == 2 {
			record.Terms = &m.Terms
		}
		d.Mandates[id] = record
	}
	return encode("charter", d)
}

func loadRegistry(previous []byte) *usecase.Registry {
	if previous == nil {
		return usecase.NewRegistry()
	}
	var d directoryFile
	if !decode("charter", previous, &d) || (d.Generation != 1 && d.Generation != 2) || !domain.ValidThrough(1, d.Today) ||
		d.Companies == nil || d.Units == nil || d.Mandates == nil || d.Receipts == nil {
		return nil
	}
	r := &usecase.Registry{
		Generation: d.Generation, Today: d.Today,
		Companies: d.Companies, Units: d.Units, Receipts: d.Receipts,
		Mandates: make(map[string]*domain.Mandate, len(d.Mandates)),
	}
	for id, record := range d.Mandates {
		if (record.Terms != nil) != (r.Generation == 2) {
			return nil
		}
		m := &domain.Mandate{Right: record.Right}
		if record.Terms != nil {
			m.Terms = *record.Terms
		}
		r.Mandates[id] = m
	}
	return r
}

func loadLedger(previous []byte) *usecase.Ledger {
	if previous == nil {
		return usecase.NewLedger()
	}
	var l usecase.Ledger
	if !decode("treasury", previous, &l) || !domain.ValidThrough(1, l.Today) ||
		l.Pockets == nil || l.Deposits == nil || l.Facilities == nil || l.Transfers == nil {
		return nil
	}
	return &l
}
