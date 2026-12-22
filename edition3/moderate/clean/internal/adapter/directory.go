package adapter

import "orders/internal/tables"

func (*Memory) Country(locale, key string) string { return tables.Directory{}.Country(locale, key) }
func (*Memory) Region(country, book, key string) string {
	return tables.Directory{}.Region(country, book, key)
}
