// Package pikchr draws Pikchr diagrams (https://pikchr.org) as SVG with
// gopikchr, a translation of the C Pikchr, guarding against what a source
// written by a stranger can do to it (.specs/aldvs-pikchr.md).
package pikchr

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/gopikchr/gopikchr"
)

// MaxSource is the longest source drawn, and MaxDiagrams the most different
// diagrams a Cache draws (T-PK-02).
const (
	MaxSource   = 64 << 10
	MaxDiagrams = 64
)

// Error is why a diagram cannot be drawn; Code is the diagnostic code.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// IsBlock says a block is a diagram: a listing or literal block with the
// style pikchr, or a source block in the language pikchr.
func IsBlock(name, style, language string) bool {
	return (name == "listing" || name == "literal") && (style == "pikchr" || language == "pikchr")
}

// Draw returns the SVG of a diagram, or an *Error.
func Draw(src string) ([]byte, error) {
	if len(src) > MaxSource {
		return nil, fail("pikchr.limit", "the source is longer than %d KiB", MaxSource>>10)
	}
	out, w, h, err := convert(src)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(out, "<svg ") {
		return nil, fail("pikchr.invalid", "the diagram is empty")
	}
	// the size Pikchr means, its scale included; the root has only a viewBox
	out = fmt.Sprintf(`<svg width="%d" height="%d" `, w, h) + out[len("<svg "):]
	if err := wellFormed(out); err != nil {
		return nil, fail("pikchr.markup", "the SVG is not well-formed: %v", err)
	}
	return []byte(out), nil
}

// convert runs gopikchr, which can panic on some sources (T-PK-01).
func convert(src string) (out string, w, h int, err error) {
	defer func() {
		if p := recover(); p != nil {
			out, err = "", fail("pikchr.panic", "Pikchr failed on this source: %v", p)
		}
	}()
	out, w, h, err = gopikchr.Convert(src, gopikchr.WithPlaintextErrors())
	if err != nil {
		return "", 0, 0, fail("pikchr.invalid", "%s", message(out))
	}
	return out, w, h, nil
}

var lineRx = regexp.MustCompile(`^/\*\s*(\d+) \*/`)

// message is "line N: reason" from Pikchr's text, which quotes the source
// lines up to the error and ends with "ERROR: reason".
func message(out string) string {
	line, reason := "", "invalid diagram"
	for l := range strings.Lines(out) {
		if m := lineRx.FindStringSubmatch(l); m != nil {
			line = m[1]
		} else if r, ok := strings.CutPrefix(l, "ERROR: "); ok {
			reason = strings.TrimSpace(r)
		}
	}
	if len(reason) > 200 {
		reason = reason[:200]
	}
	if line == "" {
		return reason
	}
	return "line " + line + ": " + reason
}

// wellFormed says the SVG is one well-formed <svg> element (T-PK-03).
func wellFormed(s string) error {
	dec := xml.NewDecoder(strings.NewReader(s))
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if roots++; roots > 1 || t.Name.Local != "svg" {
					return errors.New("the root is not one <svg>")
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return errors.New("text outside <svg>")
			}
		}
	}
	return nil
}

type entry struct {
	svg []byte
	err error
}

// Cache draws each different source once, and at most MaxDiagrams of them.
// The zero value is ready to use.
type Cache struct {
	m map[[32]byte]entry
}

// Draw is the package's Draw, reused for the same source.
func (c *Cache) Draw(src string) ([]byte, error) {
	sum := sha256.Sum256([]byte(src))
	if e, ok := c.m[sum]; ok {
		return e.svg, e.err
	}
	if len(c.m) >= MaxDiagrams {
		return nil, fail("pikchr.limit", "more than %d diagrams in the document", MaxDiagrams)
	}
	if c.m == nil {
		c.m = map[[32]byte]entry{}
	}
	svg, err := Draw(src)
	c.m[sum] = entry{svg, err}
	return svg, err
}
