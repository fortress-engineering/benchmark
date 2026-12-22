package finance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"network/group/finance/charter"
	"network/group/finance/treasury"
)

// The host owns atomic replacement. The adapter checks integrity and
// service identity before exposing a working copy to either application.
func seal(name string, state any) []byte {
	payload, err := json.Marshal(state)
	if err != nil {
		panic(err)
	}
	body := append([]byte(name+"\n"), payload...)
	sum := sha256.Sum256(body)
	return append(append([]byte(hex.EncodeToString(sum[:])), '\n'), body...)
}

func openSnapshot(data []byte, name string, dst any) bool {
	digest, body, found := bytes.Cut(data, []byte("\n"))
	if !found {
		return false
	}
	sum := sha256.Sum256(body)
	if string(digest) != hex.EncodeToString(sum[:]) {
		return false
	}
	authority, payload, found := bytes.Cut(body, []byte("\n"))
	return found && string(authority) == name && json.Unmarshal(payload, dst) == nil
}

func loadBook(data []byte) *treasury.Book {
	if data == nil {
		return treasury.New()
	}
	var b treasury.Book
	if !openSnapshot(data, "treasury", &b) || b.Today < 1 || b.Today > 365000 || b.Pockets == nil || b.Deposits == nil || b.Facilities == nil || b.Payments == nil {
		return nil
	}
	return &b
}

type journal map[string]map[string]charter.Signature

func (j journal) Lookup(k charter.Request) (charter.Signature, bool) {
	s, ok := j[k.Consumer][k.ID]
	return s, ok
}

func (j journal) Append(k charter.Request, s charter.Signature) {
	if j[k.Consumer] == nil {
		j[k.Consumer] = make(map[string]charter.Signature)
	}
	j[k.Consumer][k.ID] = s
}

func (j journal) Visit(f func(charter.Request, charter.Signature)) {
	for consumer, receipts := range j {
		for id, s := range receipts {
			f(charter.Request{Consumer: consumer, ID: id}, s)
		}
	}
}

// Exactly one of Grants and Mandates is persisted. Empty maps must
// survive a round trip, including an upgrade of an empty company.
type directorySnapshot struct {
	Today     int
	Companies map[string]*charter.Company
	Units     map[string]*charter.Unit
	Receipts  journal
	Grants    *map[string]charter.Grant    `json:",omitempty"`
	Mandates  *map[string]*charter.Mandate `json:",omitempty"`
}

func loadRegistry(data []byte) *charter.Registry {
	if data == nil {
		return charter.New(make(journal))
	}
	var s directorySnapshot
	if !openSnapshot(data, "charter", &s) || s.Today < 1 || s.Today > 365000 || s.Companies == nil || s.Units == nil || s.Receipts == nil {
		return nil
	}
	r := charter.New(s.Receipts)
	r.Today, r.Companies, r.Units = s.Today, s.Companies, s.Units
	switch {
	case s.Grants != nil && s.Mandates == nil:
		for id, g := range *s.Grants {
			r.Mandates[id] = &charter.Mandate{Grant: g}
		}
	case s.Mandates != nil && s.Grants == nil:
		r.Generation, r.Mandates = 2, *s.Mandates
	default:
		return nil
	}
	return r
}

func saveRegistry(r *charter.Registry) []byte {
	s := directorySnapshot{Today: r.Today, Companies: r.Companies, Units: r.Units, Receipts: make(journal)}
	r.Receipts.Visit(s.Receipts.Append)
	if r.Generation == 1 {
		grants := make(map[string]charter.Grant, len(r.Mandates))
		for id, m := range r.Mandates {
			grants[id] = m.Grant
		}
		s.Grants = &grants
	} else {
		s.Mandates = &r.Mandates
	}
	return seal("charter", s)
}
