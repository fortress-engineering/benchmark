package memory

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (*Inventory) Currency(locale, key string) string {
	return tables.Directory{}.Currency(locale, key)
}
func (s *Inventory) SaveCase(key string, c forms.Claim) {
	if s.data.Claims == nil {
		s.data.Claims = map[string]forms.Claim{}
	}
	s.data.Claims[key] = c
}
