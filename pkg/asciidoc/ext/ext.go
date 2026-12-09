// Package ext is the registry of the extensions of aldvs to AsciiDoc: block
// macros that other AsciiDoc processors read as text. A document may use them
// unless the run is strict (see aldvs-extensions.md).
package ext

// Extension is one extension of the language.
type Extension struct {
	Name  string
	Since string // the version of aldvs that added it
}

var registry = map[string]Extension{
	"pagebreak-odd": {Name: "pagebreak-odd", Since: "0.4.0"}, // what follows starts a right-hand page
	"lof":           {Name: "lof", Since: "0.4.0"},           // the list of figures
	"lot":           {Name: "lot", Since: "0.4.0"},           // the list of tables
	"index":         {Name: "index", Since: "0.4.0"},         // the entries of the index, where the macro stands
}

// styles are the extensions that are a style of a block, not a macro:
// [footnote] on an open block.
var styles = map[string]Extension{
	"footnote": {Name: "footnote", Since: "0.5.0"}, // a footnote of blocks, defined where it is written and set at the foot of the page
}

// LookupStyle finds the extension that is the style of a block.
func LookupStyle(name string) (Extension, bool) {
	e, ok := styles[name]
	return e, ok
}

// Lookup finds the extension of a block macro name.
func Lookup(name string) (Extension, bool) {
	e, ok := registry[name]
	return e, ok
}
