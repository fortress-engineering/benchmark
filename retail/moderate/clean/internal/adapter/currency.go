package adapter

import "orders/internal/tables"

func (*Memory) Currency(locale, key string) string { return tables.Directory{}.Currency(locale, key) }
