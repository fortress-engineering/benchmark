// Package tables is the read-only data adapter. Each book has its own namespace.
package tables

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed country subdivision currency language
var resources embed.FS

type Directory struct{}

func load(kind, book string, target any) bool {
	if book == "" || strings.ContainsAny(book, "/\\") {
		return false
	}
	raw, err := resources.ReadFile(kind + "/" + book + ".json")
	return err == nil && json.Unmarshal(raw, target) == nil
}
func (Directory) Country(locale, key string) string {
	var names map[string]string
	if !load("country", locale, &names) {
		return ""
	}
	return names[key]
}
func (Directory) Region(country, book, region string) string {
	if book == "" {
		book = country
	}
	var data struct {
		CountryCode  string `json:"country_code"`
		Subdivisions map[string]json.RawMessage
	}
	if !load("subdivision", book, &data) || data.CountryCode != country {
		return ""
	}
	row, ok := data.Subdivisions[region]
	if !ok {
		return ""
	}
	var entry struct{ Name string }
	if json.Unmarshal(row, &entry) == nil && entry.Name != "" {
		return entry.Name
	}
	return region
}
