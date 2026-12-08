package pdf

import (
	"slices"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// overfullBadness is the badness the line packer gives a line that is wider
// than its column even with all its glue shrunk.
const overfullBadness = 1000000

// hasOverfull says whether a line of the paragraph is wider than its column.
func hasOverfull(vl *node.VList) bool { return overfullLines(vl) > 0 }

func overfullLines(vl *node.VList) int {
	n := 0
	for c := vl.List; c != nil; c = c.Next() {
		if hl, ok := c.(*node.HList); ok && hl.Badness >= overfullBadness {
			n++
		}
	}
	return n
}

// retryOverfull sets the paragraph again when a line was wider than its
// column, which happens when a word (a long name, an address) has no place to
// break. The words that are longer than the column holds get break points as a
// last resort: after a separator (_ / - . : ? & = # , ;) when there is one,
// else between two letters. It keeps the better of the two settings and
// reports the word.
func (b *builder) retryOverfull(first *node.VList, items []any, run func([]any, bag.ScaledPoint) (*node.VList, error), width, size bag.ScaledPoint) (*node.VList, error) {
	var words []string
	best, bestOver := first, overfullLines(first)
	// a letter is about half an em wide on average; capitals and the letters
	// m and w are wider, so the pieces get shorter until the line fits
	for _, em := range []float64{0.5, 0.65, 0.85} {
		most := max(int(float64(width)/(float64(size)*em))-1, 4)
		if !breakLongWords(items, most, &words) {
			continue
		}
		// a line with a long word in it has no glue to stretch: the emergency
		// stretch lets the breaker take it as it is, ragged
		again, err := run(items, width/2)
		if err != nil {
			break
		}
		if over := overfullLines(again); over < bestOver {
			best, bestOver = again, over
		}
		if bestOver == 0 {
			break
		}
	}
	b.reportOverfull(words, bestOver == 0)
	if len(words) == 0 {
		b.reportOverfull([]string{"(a word)"}, false)
	}
	return best, nil
}

func (b *builder) reportOverfull(words []string, fixed bool) {
	for _, w := range words {
		if b.warned["overfull:"+w] {
			continue
		}
		b.warned["overfull:"+w] = true
		if fixed {
			b.report(render.SeverityInfo, "pdf.overfull", ast.Span{}, "the word %q is wider than the line and has no place to break: it is broken where it fits", shorten(w))
		} else {
			b.report(render.SeverityWarning, "pdf.overfull", ast.Span{}, "a line with the word %q is wider than the column and could not be made to fit", shorten(w))
		}
	}
}

func shorten(w string) string {
	if r := []rune(w); len(r) > 40 {
		return string(r[:37]) + "..."
	}
	return w
}

// breakLongWords puts a zero width space (a place to break, not drawn) in the
// words of the strings in items that are longer than most letters, going into
// the spans. It adds each word it changed to words and tells whether it
// changed any.
func breakLongWords(items []any, most int, words *[]string) bool {
	changed := false
	for i, it := range items {
		switch v := it.(type) {
		case string:
			if out := splitLong(v, most, words); out != v {
				items[i] = out
				changed = true
			}
		case *frontend.Text:
			if breakLongWords(v.Items, most, words) {
				changed = true
			}
		}
	}
	return changed
}

// breakSeparators are the characters after which a long word may break.
const breakSeparators = "_/-.:?&=#,;"

// splitLong breaks the words of s that are longer than most letters into
// pieces of at most most letters, with a zero width space between them. The
// pieces end after a separator where one is in reach. A word that already has
// breaks is cut again where its pieces are too long.
func splitLong(s string, most int, words *[]string) string {
	if len(s) <= most { // no more letters than bytes
		return s
	}
	toks := strings.Split(s, " ")
	for i, tok := range toks {
		if len([]rune(tok)) <= most {
			continue
		}
		var out []string
		for _, seg := range strings.Split(tok, "\u200b") {
			out = append(out, cutSegment(seg, most)...)
		}
		if cut := strings.Join(out, "\u200b"); cut != tok {
			toks[i] = cut
			if w := strings.ReplaceAll(tok, "\u200b", ""); !slices.Contains(*words, w) {
				*words = append(*words, w)
			}
		}
	}
	return strings.Join(toks, " ")
}

// cutSegment cuts a run of letters into pieces of at most most.
func cutSegment(seg string, most int) []string {
	r := []rune(seg)
	var out []string
	for start := 0; start < len(r); {
		if len(r)-start <= most {
			out = append(out, string(r[start:]))
			break
		}
		end := start + most
		cut := end
		for j := end; j > start+most/2; j-- {
			if strings.ContainsRune(breakSeparators, r[j-1]) {
				cut = j
				break
			}
		}
		out = append(out, string(r[start:cut]))
		start = cut
	}
	return out
}
