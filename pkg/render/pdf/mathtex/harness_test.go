package mathtex

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	pdf "github.com/dihedron/aldvs/pkg/pdf"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/font"
	"github.com/dihedron/aldvs/pkg/typeset/frontend/math/mathfont"
	"github.com/dihedron/aldvs/pkg/typeset/frontend/math/mathml"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// The harness of .specs/aldvs-texmath.md: every formula of the corpus is
// converted by our converter and compared with the reference, the MathML that
// treeblood (the converter aldvs used before its own) gave for it, tidied, and
// with the layout our engine makes of it. The reference is frozen: a formula
// added to the corpus later has none, and is only checked to be settable.

// harnessMacros are the commands the documents of the repository define.
var harnessMacros = map[string]string{"R": `\mathbb{R}`, "abs": `\left|#1\right|`}

const (
	corpusFile    = "testdata/corpus.tex"
	referenceFile = "testdata/reference.mml"
	acceptedFile  = "testdata/accepted.txt"
)

func readCorpus(t testing.TB) []string {
	t.Helper()
	b, err := os.ReadFile(corpusFile)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "%") {
			out = append(out, l)
		}
	}
	return out
}

// readLines reads a file of tab-separated formula and value, one per line.
func readLines(t testing.TB, name string) map[string]string {
	t.Helper()
	m := map[string]string{}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if l == "" || strings.HasPrefix(l, "%") {
			continue
		}
		tex, v, ok := strings.Cut(l, "\t")
		if !ok {
			t.Fatalf("%s: no tab in %q", name, l)
		}
		m[tex] = v
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestHarness(t *testing.T) {
	corpus := readCorpus(t)
	ref := readLines(t, referenceFile)
	accepted := readLines(t, acceptedFile)
	var differ []string
	same, ok := 0, 0
	for _, tex := range corpus {
		want, found := ref[tex]
		if !found {
			mml, err := convert(tex, false, harnessMacros)
			if err == nil && !strings.Contains(mml, "<merror>") {
				_, err = layout(mml)
			}
			if err != nil {
				t.Errorf("%q: %v", tex, err)
			}
			continue
		}
		if !strings.HasPrefix(want, "ERROR ") { // tidy may have changed since the recording
			var err error
			if want, err = tidy(want); err != nil {
				t.Fatalf("%q: the reference: %v", tex, err)
			}
		}
		got, why := compare(tex, want)
		_, isAccepted := accepted[tex]
		switch {
		case why == "" && isAccepted:
			t.Errorf("%q is listed in %s but no longer differs", tex, acceptedFile)
		case why == "":
			same++
		case isAccepted:
			ok++
		default:
			differ = append(differ, fmt.Sprintf("%s\n    %s\n    want %s\n    got  %s", tex, why, want, got))
		}
	}
	for tex := range accepted {
		if _, found := ref[tex]; !found {
			t.Errorf("%q is listed in %s but not in the corpus", tex, acceptedFile)
		}
	}
	t.Logf("%d formulas: %d the same, %d accepted differences, %d differ", len(corpus), same, ok, len(differ))
	if len(differ) > 0 {
		show := differ
		if os.Getenv("HARNESS_ALL") == "" && len(show) > 40 {
			show = show[:40]
		}
		t.Errorf("%d formulas differ from the reference (HARNESS_ALL=1 shows all):\n%s", len(differ), strings.Join(show, "\n"))
	}
}

// compare converts tex and says how it differs from want, the tidied
// reference: "" when it does not.
func compare(tex, want string) (got, why string) {
	mml, err := convert(tex, false, harnessMacros)
	if err != nil {
		if strings.HasPrefix(want, "ERROR ") {
			return "ERROR " + err.Error(), ""
		}
		return "ERROR " + err.Error(), "an error"
	}
	if got, err = tidy(mml); err != nil {
		return mml, "not well-formed: " + err.Error()
	}
	gl, err1 := layout(got)
	switch {
	case err1 != nil && !strings.Contains(got, "<merror>"):
		return got, "the engine cannot set it: " + err1.Error()
	case got == want:
		return got, ""
	case err1 != nil:
		return got, "the engine cannot set it: " + err1.Error()
	}
	wl, err2 := layout(want)
	switch {
	case err2 != nil:
		return got, "the MathML differs (the engine cannot set the reference)"
	case gl != wl:
		return got, "the MathML and the layout differ"
	}
	return got, "the MathML differs, the layout is the same"
}

var (
	fontOnce sync.Once
	mathFont *font.Font
	fontErr  error
	nodeID   = regexp.MustCompile(` id="[0-9]+"`)
)

// layout sets MathML with Latin Modern Math and gives the node list as text:
// the glyphs, their sizes and places.
func layout(mml string) (string, error) {
	fontOnce.Do(func() {
		var face *pdf.Face
		if face, fontErr = pdf.NewPDFWriter(&bytes.Buffer{}).NewFaceFromData(mathfont.Data(), 0); fontErr == nil {
			mathFont = font.NewFont(face, bag.MustSP("10pt"))
		}
	})
	if fontErr != nil {
		return "", fontErr
	}
	hl, err := mathml.Render([]byte(mml), mathFont)
	if err != nil {
		return "", err
	}
	return nodeID.ReplaceAllString(node.DebugToString(hl), ""), nil
}

var inferredRow = map[string]bool{"math": true, "mtd": true, "msqrt": true, "menclose": true, "mstyle": true,
	"mphantom": true, "mpadded": true, "merror": true}

// element is a MathML element read for tidying.
type element struct {
	name     string
	attrs    []xml.Attr
	text     string
	children []*element
}

// tidy writes MathML in one form, so that two writings of the same formula
// compare equal (.specs/aldvs-texmath.md, section 6).
func tidy(mml string) (string, error) {
	dec := xml.NewDecoder(strings.NewReader(mml))
	dec.Entity = xml.HTMLEntity
	root := &element{}
	stack := []*element{root}
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return "", err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			e := &element{name: t.Name.Local}
			for _, a := range t.Attr {
				if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" || (a.Name.Local == "style" && strings.Contains(a.Value, "font-feature-settings")) {
					continue
				}
				v := a.Value
				if a.Name.Local == "style" { // declarations in one order
					var decl []string
					for _, d := range strings.Split(v, ";") {
						if d = strings.TrimSpace(d); d != "" {
							decl = append(decl, d)
						}
					}
					slices.Sort(decl)
					v = strings.Join(decl, ";")
				}
				e.attrs = append(e.attrs, xml.Attr{Name: xml.Name{Local: a.Name.Local}, Value: v})
			}
			slices.SortFunc(e.attrs, func(a, b xml.Attr) int { return strings.Compare(a.Name.Local, b.Name.Local) })
			top.children = append(top.children, e)
			stack = append(stack, e)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.text += string(t)
		}
	}
	var b strings.Builder
	for _, c := range root.children {
		write(&b, c)
	}
	return b.String(), nil
}

// write writes e tidied: no semantics or annotation, an mrow of one child as
// the child, no spaces between elements.
func write(b *strings.Builder, e *element) {
	switch {
	case e.name == "annotation" || e.name == "annotation-xml":
		return
	case e.name == "semantics":
		for _, c := range e.children {
			write(b, c)
		}
		return
	case e.name == "mrow" && len(e.attrs) == 0 && len(e.children) == 1:
		write(b, e.children[0])
		return
	}
	b.WriteString("<" + e.name)
	for _, a := range e.attrs {
		b.WriteString(" " + a.Name.Local + `="`)
		_ = xml.EscapeText(b, []byte(a.Value))
		b.WriteString(`"`)
	}
	b.WriteString(">")
	kids := e.children
	// these elements hold an inferred mrow: an mrow of their own is the same
	if inferredRow[e.name] && len(kids) == 1 && kids[0].name == "mrow" && len(kids[0].attrs) == 0 {
		kids = kids[0].children
	}
	if len(kids) == 0 {
		_ = xml.EscapeText(b, []byte(strings.ReplaceAll(e.text, " ", " ")))
	}
	for _, c := range kids {
		write(b, c)
	}
	b.WriteString("</" + e.name + ">")
}
