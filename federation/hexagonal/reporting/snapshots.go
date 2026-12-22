package reporting

import (
	"bytes"
	"encoding/json"
	"io"

	"network/group/reporting/internal/books"
	"network/group/reporting/internal/groups"
)

// wire protects the complete payload with its checksum. Reject malformed
// payloads and incompatible layouts before executing a command or contacting a peer.
func decode(data []byte, target any) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		panic(err)
	}
	if decoder.Decode(new(any)) != io.EOF {
		panic("trailing snapshot data")
	}
}

func encode(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

type revisedPrice struct {
	Current  int64
	Revision int
}

type ledgerImage struct {
	books.Facts
	Prices    json.RawMessage
	Originals map[string]int64 `json:",omitempty"`
}

func saveLedger(l *books.Ledger) []byte {
	originals := make(map[string]int64, len(l.Prices))
	for id, p := range l.Prices {
		originals[id] = p.Original
	}
	image := ledgerImage{Facts: l.Facts}
	if l.Schema == 1 {
		image.Prices = encode(originals)
	} else {
		prices := make(map[string]revisedPrice, len(l.Prices))
		for id, p := range l.Prices {
			prices[id] = revisedPrice{p.Current, p.Revision}
		}
		image.Prices = encode(prices)
		image.Originals = originals
	}
	return encode(image)
}

func loadLedger(data []byte) *books.Ledger {
	if data == nil {
		return books.New()
	}
	var image ledgerImage
	decode(data, &image)
	l := &books.Ledger{Facts: image.Facts, Prices: map[string]*books.Price{}}
	if l.Books == nil || l.Agreements == nil || l.Lines == nil || l.Cuts == nil || l.Entries == nil || l.Proposals == nil ||
		l.Today < 1 || l.Today > 365000 || l.Closed < 0 || l.Closed > l.Today {
		panic("invalid ledger")
	}
	switch image.Schema {
	case 1:
		if image.Originals != nil || len(l.Proposals) > 0 {
			panic("unexpected revised ledger data")
		}
		var amounts map[string]int64
		decode(image.Prices, &amounts)
		if amounts == nil {
			panic("missing original prices")
		}
		for id, value := range amounts {
			l.Prices[id] = &books.Price{Original: value, Current: value, Revision: 1}
		}
	case 2:
		var prices map[string]revisedPrice
		decode(image.Prices, &prices)
		if prices == nil || len(image.Originals) != len(prices) {
			panic("missing revised prices")
		}
		for id, p := range prices {
			l.Prices[id] = &books.Price{Original: image.Originals[id], Current: p.Current, Revision: p.Revision}
		}
	default:
		panic("unsupported ledger schema")
	}
	if len(l.Agreements) != len(l.Prices) {
		panic("incomplete prices")
	}
	for id, p := range l.Prices {
		if l.Agreements[id] == nil || p.Current < 1 || p.Current > p.Original || p.Original > 1000000 || p.Revision < 1 {
			panic("invalid agreement price")
		}
	}
	return l
}

func loadRegister(data []byte) *groups.Register {
	if data == nil {
		return groups.New()
	}
	var r groups.Register
	decode(data, &r)
	if r.Groups == nil || r.Members == nil || r.Packs == nil {
		panic("invalid consolidation register")
	}
	return &r
}
