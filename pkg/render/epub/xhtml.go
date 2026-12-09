package epub

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var (
	voidRx  = regexp.MustCompile(`<(br|hr|img|col|input|link|meta|wbr|source|area|base|embed|param|track)\b([^<>]*?)\s*/?>`)
	mediaRx = regexp.MustCompile(`(?s)<(video|audio|iframe)\b.*?</(video|audio|iframe)>`)
	rootNS  = ` xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xmlns:m="http://www.w3.org/1998/Math/MathML"`
)

// xhtml turns what the HTML renderer wrote into markup an XML parser reads:
// void elements closed, the named entity of a no-break space numeric, the
// elements a reading system may not play taken out, and the marks of notes.
// The second result tells that media were taken out.
func xhtml(s string) (string, bool) {
	cut := false
	s = mediaRx.ReplaceAllStringFunc(s, func(string) string { cut = true; return "" })
	s = tagRx2.ReplaceAllStringFunc(s, boolAttrs)
	s = voidRx.ReplaceAllString(s, "<$1$2 />")
	s = strings.ReplaceAll(s, "&nbsp;", "&#160;")
	s = strings.ReplaceAll(s, `<a class="footnote" href=`, `<a class="footnote" epub:type="noteref" href=`)
	s = strings.ReplaceAll(s, `<div class="footnote" id=`, `<div class="footnote" epub:type="footnote" id=`)
	return s, cut
}

var (
	tagRx2 = regexp.MustCompile(`<[a-zA-Z][^<>]*>`)
	boolRx = regexp.MustCompile(`\s(reversed|checked|disabled|open|hidden)(\s|/?>|$)`)
)

// boolAttrs writes the boolean attributes of a tag as XML wants them
// (reversed="reversed"), outside the quoted values.
func boolAttrs(tag string) string {
	parts := strings.Split(tag, `"`)
	for i := 0; i < len(parts); i += 2 {
		parts[i] = boolRx.ReplaceAllString(parts[i], ` $1="$1"$2`)
	}
	return strings.Join(parts, `"`)
}

// wellFormed reports why a piece of XHTML is not well formed XML.
func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader("<r" + rootNS + ">" + s + "</r>"))
	for {
		if _, err := d.Token(); err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("%w (near: %s)", err, near(s, int(d.InputOffset())))
		}
	}
}

func near(s string, off int) string {
	off -= len("<r" + rootNS + ">")
	lo, hi := max(off-40, 0), min(off+40, len(s))
	if lo > hi {
		return ""
	}
	return strings.ReplaceAll(s[lo:hi], "\n", " ")
}

var (
	idRx   = regexp.MustCompile(`\sid="([^"]+)"`)
	hrefRx = regexp.MustCompile(`href="#([^"]+)"`)
	h1Rx   = regexp.MustCompile(`(?s)<h1\b[^>]*>.*?</h1>`)
	tagRx  = regexp.MustCompile(`<(/?)div\b[^>]*>|<h1\b[^>]*\bsect0\b[^>]*>`)
)

// split cuts the body of the document into the text before the first
// chapter and the chapters: a chapter starts at a section of level 1, and a
// part (level 0) goes with the chapter that follows it.
func split(body string, level int) (front string, chapters []string) {
	if level == 0 {
		return "", []string{body}
	}
	depth, last := 0, -1
	var cuts []int
	lastIsPart := false
	for _, m := range tagRx.FindAllStringIndex(body, -1) {
		tag := body[m[0]:m[1]]
		switch {
		case strings.HasPrefix(tag, "</div"):
			depth--
		case strings.HasPrefix(tag, "<div"):
			if depth == 0 && strings.HasPrefix(tag, `<div class="sect1`) {
				// a chapter right after its part heading is the part's
				if !lastIsPart || strings.TrimSpace(h1Rx.ReplaceAllString(body[last:m[0]], "")) != "" {
					cuts, last = append(cuts, m[0]), m[0]
				}
				lastIsPart = false
			}
			depth++
		default:
			if depth == 0 {
				cuts, last, lastIsPart = append(cuts, m[0]), m[0], true
			}
		}
	}
	if len(cuts) == 0 {
		return "", []string{body}
	}
	front = body[:cuts[0]]
	for i, c := range cuts {
		end := len(body)
		if i+1 < len(cuts) {
			end = cuts[i+1]
		}
		chapters = append(chapters, body[c:end])
	}
	return front, chapters
}
