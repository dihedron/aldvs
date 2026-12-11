// Package render is the contract between the parsed document and the code
// that writes it in a format: the Renderer interface, the Host a renderer does
// its input and output through, and the registry the command finds renderers
// in.
//
// The interface is process-agnostic by design (specification ADR-4): a
// Request is plain data, all I/O goes through the Host, and renderers are
// found by name. Today every renderer is built into the command; a renderer
// in another process would need only an adapter.
package render

import (
	"context"
	"io"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// Renderer writes a document in one output format.
type Renderer interface {
	// Info describes the renderer.
	Info(ctx context.Context) (Info, error)
	// Render writes the document through the host. It returns an error and
	// never panics; it stops when ctx is done.
	Render(ctx context.Context, req Request, host Host) error
}

// Info describes a renderer.
type Info struct {
	// Name is the name of the format ("html5", "pdf"), as -f takes it.
	Name string
	// Version is the version of the renderer.
	Version string
	// Extensions are the file extensions it writes, with the dot, in lower case.
	Extensions []string
	// Options are the options it understands.
	Options []OptionInfo
}

// OptionInfo describes one renderer option.
type OptionInfo struct {
	Name        string
	Description string
	Default     string
}

// Request is what a renderer is given: the document and its options. It is
// plain data: no functions, channels or shared pointers.
type Request struct {
	Document *ast.Document
	// Options are the renderer's options, by name.
	Options map[string]string
	// Theme is the theme file, in the format of the renderer's Themer; nil
	// for the renderer's default theme.
	Theme []byte
	// ThemeRef names the theme, "name" or "name@1.0.3"; empty for the default.
	// The packs it is made of, but the built-in default, are in ThemePacks.
	ThemeRef string
	// ThemePacks are the theme packs ThemeRef needs, with what it extends.
	ThemePacks []ThemePack
	// Labels are the words the renderer adds to the document (the label of an
	// admonition, "Figure", "Table of Contents"), by key, as pkg/locale names
	// them. A key that is missing is English; an attribute of the document
	// (note-caption, toc-title) wins over a label.
	Labels map[string]string
	// LabelLang is the language tag of Labels ("tr", "pt-BR"), which sets the
	// case of a label (Turkish has a dotted capital I); empty: the language of
	// the document.
	LabelLang string
}

// ThemePack is the files of a theme pack: theme.yaml, fonts/ and images/.
type ThemePack struct {
	// Path is where the pack came from, for messages.
	Path string
	// Files maps a slash-separated path in the pack to its content.
	Files map[string][]byte
}

// Themer is implemented by a renderer whose output is themed by a file
// supplied from outside: a YAML theme, a CSS file (specification
// §6.5).
type Themer interface {
	Renderer
	// ThemeFormat is the file extension of the theme, with the dot (".yaml").
	ThemeFormat() string
	// DefaultTheme returns the facsimile of the renderer's built-in look: a
	// complete, commented, valid theme that a user copies and edits. Rendering
	// with it gives the same output as rendering with no theme.
	DefaultTheme(ctx context.Context) ([]byte, error)
	// CheckTheme compiles a theme: it parses and validates it. It returns the
	// problems found, with the position in the theme, and an error only when
	// the theme cannot be used at all.
	CheckTheme(ctx context.Context, theme []byte) ([]Diagnostic, error)
}

// Host is the only way a renderer reaches the outside (FR-14). The host
// enforces the safe mode and confines output to the destination.
type Host interface {
	// Asset opens an input the document refers to (an image, a font, a
	// file) by the reference the document gave.
	Asset(ctx context.Context, ref string) (io.ReadCloser, error)
	// Create starts an output file with a relative name. The file is not
	// visible to the world until the conversion succeeds.
	Create(ctx context.Context, name string) (io.WriteCloser, error)
	// Report records a diagnostic.
	Report(d Diagnostic)
}

// Watcher is told how a conversion goes, by a host that has one; the
// command line shows it. A renderer reaches it with ObserverOf.
type Watcher interface {
	// Theme says a theme was loaded, or the error that stopped it.
	Theme(name string, err error)
	// Begin gives the size of the work in blocks; Step says how many are done.
	Begin(total int)
	Step(done int)
	// Phase names what is done now, for example "pass 2".
	Phase(name string)
	// Pages says how many pages the document has, once it is laid out.
	Pages(n int)
	// Diagnostic is told every diagnostic the host receives.
	Diagnostic(d Diagnostic)
}

// Observer is the part of a Watcher that a renderer calls.
type Observer interface {
	Theme(name string, err error)
	Begin(total int)
	Step(done int)
	Phase(name string)
	Pages(n int)
	// Diagnostic says a diagnostic as soon as the block that causes it is
	// built. The host is told again when the work is done, so a watcher that
	// shows both must not show one twice.
	Diagnostic(d Diagnostic)
}

type nobody struct{}

func (nobody) Theme(string, error)   {}
func (nobody) Begin(int)             {}
func (nobody) Step(int)              {}
func (nobody) Phase(string)          {}
func (nobody) Pages(int)             {}
func (nobody) Diagnostic(Diagnostic) {}

// diagnosticsOnly passes on the diagnostics of an Observer and ignores the
// rest: a box counts its blocks once, in the block that holds it, but a
// warning from inside it is shown at once.
type diagnosticsOnly struct {
	nobody
	o Observer
}

func (d diagnosticsOnly) Diagnostic(x Diagnostic) { d.o.Diagnostic(x) }

// DiagnosticsOnly is the Observer for a part of the work that is not counted.
func DiagnosticsOnly(o Observer) Observer {
	if o == nil {
		return nobody{}
	}
	return diagnosticsOnly{o: o}
}

// ObserverOf gives the host as an Observer if it is one, else one that
// ignores everything, so that a renderer need not ask.
func ObserverOf(h Host) Observer {
	if o, ok := h.(Observer); ok {
		return o
	}
	return nobody{}
}

// Severity is how serious a diagnostic is.
type Severity int

// The severities, in increasing order.
const (
	SeverityInfo Severity = iota
	SeverityWarning
	SeverityError
)

func (s Severity) String() string {
	switch s {
	case SeverityWarning:
		return "warning"
	case SeverityError:
		return "error"
	}
	return "info"
}

// Diagnostic is a message about the document or the conversion (FR-9).
type Diagnostic struct {
	Severity Severity
	Code     string
	Message  string
	Span     ast.Span
}

// PackChecker is implemented by a renderer that can check a theme pack in
// the context of the packs it extends.
type PackChecker interface {
	// CheckPack loads the theme ref names from the packs, as a request
	// would, and returns what is wrong with it.
	CheckPack(ctx context.Context, ref string, packs []ThemePack) error
}
