package adapter

import "orders/internal/tables"

func (*Memory) Language(locale, key string) string { return tables.Directory{}.Language(locale, key) }
