package reporting

import (
	"crypto/sha256"
	"encoding/json"

	"network/group/reporting/domain"
	"network/group/reporting/usecase"
)

// A checksum binds the snapshot to its authority. A nil payload alone may
// initialize an empty journal or register.
type snapshot struct {
	Service string
	Data    json.RawMessage
	Digest  [sha256.Size]byte
}

func marshal(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func encode(service string, v any) []byte {
	data := marshal(v)
	return marshal(snapshot{Service: service, Data: data, Digest: sha256.Sum256(data)})
}

func decode(service string, payload []byte, v any) bool {
	var s snapshot
	return json.Unmarshal(payload, &s) == nil && s.Service == service &&
		s.Digest == sha256.Sum256(s.Data) && json.Unmarshal(s.Data, v) == nil
}

type agreementFile struct {
	domain.Contract
	Price    json.RawMessage
	Original int `json:",omitempty"`
}

// Override the journal's in-memory agreements with the versioned price layout.
type journalFile struct {
	usecase.Journal
	Agreements map[string]agreementFile
}

func saveJournal(j *usecase.Journal) []byte {
	file := journalFile{Journal: *j, Agreements: make(map[string]agreementFile, len(j.Agreements))}
	for id, a := range j.Agreements {
		record := agreementFile{Contract: a.Contract}
		if j.Schema == 1 {
			record.Price = marshal(a.Original)
		} else {
			record.Original = a.Original
			record.Price = marshal(a.Price)
		}
		file.Agreements[id] = record
	}
	return encode("recognition", file)
}

func loadJournal(payload []byte) *usecase.Journal {
	if payload == nil {
		return usecase.NewJournal()
	}
	var file journalFile
	if !decode("recognition", payload, &file) || (file.Schema != 1 && file.Schema != 2) ||
		file.Today < 1 || file.Today > 365000 || file.Closed < 0 || file.Closed > file.Today ||
		file.Books == nil || file.Lines == nil || file.Cuts == nil || file.Movements == nil ||
		file.Proposals == nil || file.Agreements == nil {
		return nil
	}
	j := &file.Journal
	j.Agreements = make(map[string]*domain.Agreement, len(file.Agreements))
	for id, record := range file.Agreements {
		a := &domain.Agreement{Contract: record.Contract, Original: record.Original}
		if j.Schema == 1 {
			if a.Original != 0 || json.Unmarshal(record.Price, &a.Original) != nil {
				return nil
			}
			a.Current = a.Original
		} else if json.Unmarshal(record.Price, &a.Price) != nil || a.Revision < 1 {
			return nil
		}
		if !domain.Positive(a.Current) || !domain.Positive(a.Original) || a.Current > a.Original {
			return nil
		}
		j.Agreements[id] = a
	}
	return j
}

func loadRegister(payload []byte) *usecase.Register {
	if payload == nil {
		return usecase.NewRegister()
	}
	var register usecase.Register
	if !decode("consolidation", payload, &register) || register.Groups == nil ||
		register.Members == nil || register.Packs == nil {
		return nil
	}
	return &register
}
