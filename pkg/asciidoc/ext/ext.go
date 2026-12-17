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
	"signature":     {Name: "signature", Since: "0.16.0"},    // a signature area (and interactive PDF /FT /Sig widget)
}

// styles are the extensions that are a style of a block, not a macro:
// [footnote] and [signatures] on an open block.
var styles = map[string]Extension{
	"footnote":   {Name: "footnote", Since: "0.5.0"},    // a footnote of blocks, defined where it is written and set at the foot of the page
	"signatures": {Name: "signatures", Since: "0.16.0"}, // a multi-column grid of signature:: macros
}

// codes are the QR code and barcode extensions (aldvs-barcodes.md): the
// [barcode] block, a [qrcode] block of another type than qr, and the
// qrcode: and barcode: inline macros. A [qrcode] block of type qr is
// Asciidoctor Diagram's, not an extension.
var codes = map[string]Extension{
	"qrcode":  {Name: "qrcode", Since: "0.20.0"},
	"barcode": {Name: "barcode", Since: "0.20.0"},
}

// LookupCode finds the extension of a QR code or barcode use.
func LookupCode(name string) (Extension, bool) {
	e, ok := codes[name]
	return e, ok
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
