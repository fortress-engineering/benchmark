package memory

import (
	"orders/internal/forms"
	"orders/internal/tables"
)

func (*Inventory) HasMarket(country string) bool {
	return tables.Directory{}.Country("en", country) != ""
}
func (*Inventory) Language(locale, key string) string {
	return tables.Directory{}.Language(locale, key)
}
func (s *Inventory) SetBudget(country string, n int) {
	if s.data.Budgets == nil {
		s.data.Budgets = map[string]int{}
	}
	s.data.Budgets[country] = n
}
func (s *Inventory) AssignLanguage(ticket, label string) {
	if s.data.Languages == nil {
		s.data.Languages = map[string]string{}
	}
	s.data.Languages[ticket] = label
}
func (s *Inventory) AuditReturn(id string, r forms.Inspection) {
	if s.data.Inspections == nil {
		s.data.Inspections = map[string]forms.Inspection{}
	}
	s.data.Inspections[id] = r
}
