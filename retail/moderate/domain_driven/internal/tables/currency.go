package tables

func (Directory) Currency(locale, key string) string {
	var items map[string]struct{ Name string }
	if !load("currency", locale, &items) {
		return ""
	}
	return items[key].Name
}
