package tables

func (Directory) Language(locale, key string) string {
	var labels map[string]string
	if !load("language", locale, &labels) {
		return ""
	}
	return labels[key]
}
