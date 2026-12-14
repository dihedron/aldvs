// Package locale holds the words aldvs adds to a document that its author
// did not write: the label of an admonition, "Figure" before a numbered
// title, "Table of Contents". They come from language packs, plain YAML files
// named after a language tag, some embedded in the program and some in a
// directory the person gives; see .specs/aldvs-locales.md.
package locale

// KeyInfo describes one label.
type KeyInfo struct {
	// Key is the name in a language file: the group, a dot, the label.
	Key string
	// Attribute is the Asciidoctor attribute that sets the same label.
	Attribute string
	// English is the label in English, the language every other falls back to.
	English string
}

var keys = []KeyInfo{
	{"admonition.note", "note-caption", "Note"},
	{"admonition.tip", "tip-caption", "Tip"},
	{"admonition.important", "important-caption", "Important"},
	{"admonition.warning", "warning-caption", "Warning"},
	{"admonition.caution", "caution-caption", "Caution"},
	{"caption.figure", "figure-caption", "Figure"},
	{"caption.table", "table-caption", "Table"},
	{"caption.example", "example-caption", "Example"},
	{"caption.listing", "listing-caption", "Listing"},
	{"caption.appendix", "appendix-caption", "Appendix"},
	{"signifier.chapter", "chapter-signifier", "Chapter"},
	{"signifier.part", "part-signifier", "Part"},
	{"reference.section", "section-refsig", "Section"},
	{"title.toc", "toc-title", "Table of Contents"},
	{"title.lof", "lof-title", "List of Figures"},
	{"title.lot", "lot-title", "List of Tables"},
	{"title.preface", "preface-title", "Preface"},
	{"label.untitled", "untitled-label", "Untitled"},
	{"label.version", "version-label", "Version"},
	{"label.last-update", "last-update-label", "Last updated"},
	{"signature.label", "signature-label", "Signature"},
	{"signature.date", "signature-date-label", "Date"},
	{"signature.location", "signature-location-label", "Place"},
}

// Keys returns the labels, in the order of a language file.
func Keys() []KeyInfo { return append([]KeyInfo(nil), keys...) }

// KeyOf returns the key of an Asciidoctor attribute.
func KeyOf(attribute string) (string, bool) {
	for _, k := range keys {
		if k.Attribute == attribute {
			return k.Key, true
		}
	}
	return "", false
}

// AttributeOf returns the Asciidoctor attribute of a key.
func AttributeOf(key string) (string, bool) {
	for _, k := range keys {
		if k.Key == key {
			return k.Attribute, true
		}
	}
	return "", false
}

// English returns the English label of a key.
func English(key string) (string, bool) {
	for _, k := range keys {
		if k.Key == key {
			return k.English, true
		}
	}
	return "", false
}
