package eventmodeling

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func newCtx(t *testing.T) *diagram.Context {
	th, err := theme.Get("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	return &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
}

// layoutOf is the lanes' labels, the boxes' frames and names, and the
// relations as source>target.
func layoutOf(t *testing.T, src string) (lanes, boxes, rels string, err error) {
	m, err := Parse(src)
	if err != nil {
		return "", "", "", err
	}
	r := &renderer{ctx: newCtx(t)}
	bs, rs, ls, _, err := r.layout(m)
	if err != nil {
		return "", "", "", err
	}
	var l, b, re []string
	for _, x := range ls {
		l = append(l, x.label)
	}
	for _, x := range bs {
		b = append(b, x.frame.Name+":"+strings.Join(x.nameLines, "/"))
	}
	for _, x := range rs {
		re = append(re, x.source.frame.Name+">"+x.target.frame.Name)
	}
	return strings.Join(l, ","), strings.Join(b, ","), strings.Join(re, ","), nil
}

// The outcomes mermaid.js 12.2.0 gives (probed in Chrome).
func TestLayout(t *testing.T) {
	for _, c := range []struct{ src, lanes, boxes, rels, err string }{
		{"eventmodeling", "", "", "", ""},
		{"eventmodeling %% c\ntf 01 ui A", "UI/Automation", "01:A", "", ""},
		{"eventmodeling\n/* c */ tf 01 ui A // c2\n%% c3", "UI/Automation", "01:A", "", ""},
		{"eventmodeling\ntf 01 ui A\n\ftf 02 cmd B", "UI/Automation,Command/Read Model", "01:A,02:B", "01>02", ""},
		{"eventmodeling\ntf 01 ui A . B", "UI/A: A", "01:B", "", ""},
		{"eventmodeling\ntf 01 ui a.b.c", "UI/Automation", "01:a.b.c", "", ""},
		{"eventmodeling\ntf 01 ui uiX", "UI/Automation", "01:uiX", "", ""},
		{"eventmodeling\ntf 01 ui Title", "UI/Automation", "01:Title", "", ""},
		{"eventmodeling\ntf 01 ui A title late", "UI/Automation", "01:A", "", ""},
		{"eventmodeling\ntf 01 ui A ->> 99", "UI/Automation", "01:A", "", ""},
		{"eventmodeling\ntf 01 ui A ->> 01", "UI/Automation", "01:A", "01>01", ""},
		{"eventmodeling\ntf 01 ui A\ntf 02 cmd B ->> 03\ntf 03 evt C", "UI/Automation,Command/Read Model,Events", "01:A,02:B,03:C", "02>03", ""},
		{"eventmodeling\ntf 01 ui A\nrf 02 cmd B\ntf 03 evt C", "UI/Automation,Command/Read Model,Events", "01:A,02:B,03:C", "02>03", ""},
		{"eventmodeling\ntf 01 ui A\ntf 02 ui B\ntf 03 ui C", "UI/Automation", "01:A,02:B,03:C", "", ""},
		{"eventmodeling\ntf 01 evt N.A\ntf 02 evt N.B\ntf 03 ui N.C\ntf 04 pcr N.D", "UI/A: N,UI/A: N,Stream: N,Stream: N", "01:A,02:B,03:C,04:D", "01>02,02>03,03>04", ""},
		{"eventmodeling\ntf 01 rmo N.A\ntf 02 command N.B", "C/RM: N,C/RM: N", "01:A,02:B", "01>02", ""},
		{"eventmodeling\nrf 02 evt A\nrf 03 evt B\ntf 01 rmo C ->> 02 ->> 03", "Command/Read Model,Events", "02:A,03:B,01:C", "02>01,03>01", ""},
		{"eventmodeling\nentity A.B\nnote 01 {\n  hi\n}\ngwt 01 given evt X when cmd Y then evt Z rmo W\ntf 01 ui A", "UI/Automation", "01:A", "", ""},
		{"eventmodeling\ngwt 01 given evt X then evt Z", "", "", "", ""},
		{"eventmodeling\ndata D `json` {\n x\n}\ntf 01 ui A `md` 'q'", "UI/Automation", "01:A", "", ""},

		{"eventmodelingX\ntf 01 ui A", "", "", "", `expecting "eventmodeling"`},
		{"eventmodeling\ntitle Hello\ntf 01 ui A", "", "", "", `got EM_ID "title"`},
		{"eventmodeling\naccTitle: T", "", "", "", "unexpected character"},
		{"eventmodeling\ntf 01 ui A\ntf 01 cmd B", "", "", "", `duplicate frame ID "01"`},
		{"eventmodeling\ntf 1234 ui A", "", "", "", "expecting an entity type"},
		{"eventmodeling\ntf 01 ui ui", "", "", "", "expecting EM_ID"},
		{"eventmodeling\ntf 01 ui title", "", "", "", "expecting EM_ID"},
		{"eventmodeling\ntf 01 Ui A", "", "", "", "expecting an entity type"},
		{"eventmodeling\ntf 01 ui A <b>x</b>", "", "", "", "unexpected character"},
		{"eventmodeling\ndata D { x }", "", "", "", "expecting EM_DATA_BLOCK"},
		{"eventmodeling\ntf 01 ui A {\n x\n}", "", "", "", "expecting a frame"},
		{"eventmodeling\ndata D {\n x\n}x", "", "", "", "unexpected character"},
		{"eventmodeling\ngwt 01 given evt X then", "", "", "", "expecting an entity type"},
		{"eventmodeling\ngwt 01 when evt X then evt Y", "", "", "", `expecting "given"`},
		{"eventmodeling\ntf 01 ui A ->> x", "", "", "", "expecting EM_FID"},
		{"eventmodeling\ntf 01 ui A [[1]]", "", "", "", "expecting EM_ID"},
		{"eventmodeling\ntf 01 ui A [[B", "", "", "", `expecting "]]"`},
		{"eventmodeling\ntf 01 ui A `x` {a}", "", "", "", "expecting a data type"},
		{"eventmodeling\ntf 01 ui A `json {a}", "", "", "", "expecting \"`\""},
		{"eventmodeling\ntf 01 ui A `json`", "", "", "", "expecting EM_DATA_INLINE"},
		{"eventmodeling\ntf 01 ui A.", "", "", "", "expecting EM_ID"},
		{"eventmodeling\nentity 1", "", "", "", "expecting EM_ID"},
		{"eventmodeling\ndata 1", "", "", "", "expecting EM_ID"},
		{"eventmodeling\nnote x", "", "", "", "expecting EM_FID"},
		{"eventmodeling\nnote 01 `x` {\n}", "", "", "", "expecting a data type"},
		{"eventmodeling\ngwt x", "", "", "", "expecting EM_FID"},
		{"eventmodeling\ngwt 01 given evt 1", "", "", "", "expecting EM_ID"},
		{"eventmodeling\ndata D {  \n a b c\n}\ntf 01 rmo R [[D]]", "", "", "", "only white space"},
		{"eventmodeling\ntf 01 rmo R { a \n}", "", "", "", "unexpected character"},
	} {
		lanes, boxes, rels, err := layoutOf(t, c.src)
		switch {
		case c.err != "":
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: error %v, want %q", c.src, err, c.err)
			}
		case err != nil:
			t.Errorf("%q: %v", c.src, err)
		case lanes != c.lanes || boxes != c.boxes || rels != c.rels:
			t.Errorf("%q:\n got %q %q %q\nwant %q %q %q", c.src, lanes, boxes, rels, c.lanes, c.boxes, c.rels)
		}
	}
}

func TestParseTitleAndData(t *testing.T) {
	m, err := Parse("eventmodeling\ntf 01 ui A  title   T  x %% c\ndata D {\r\n x\r\n}\ndata D {\n y\n}\nrf 02 evt B [[D]] \"q\"")
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "T x" || m.Data["D"] != "{\r\n x\r\n}\n" || !m.Frames[1].Reset || m.Frames[1].Inline != `"q"` || m.Frames[1].DataRef != "D" {
		t.Errorf("%+v", m)
	}
}

func TestDataBlock(t *testing.T) {
	for _, c := range []struct {
		s    string
		want int
	}{
		{"{\n}", 3}, {"{\n}\n", 4}, {"{ \t\r\n}\r\nx", 8}, {"{\na\n}", 5}, {"{\na\n}x\n}", 8},
		{"{\na\n} b", 5}, {"{\na\n}\u00a0", 5}, {"{a\n}", 0}, {"{", 0}, {"x", 0}, {"{\n}x", 0}, {"{\na", 0},
	} {
		if got := dataBlock(c.s); got != c.want {
			t.Errorf("%q: %d, want %d", c.s, got, c.want)
		}
	}
}

func TestBeforeLastBrace(t *testing.T) {
	for in, want := range map[string]string{" a: 1 }": " a: 1", "x}": "", "}": "", "q\"": "", "é}": "", "aé}": "a"} {
		if got := beforeLastBrace(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// texts are the drawing's lines of text.
func texts(s *scene.Scene) []*scene.Text {
	var out []*scene.Text
	for _, it := range s.Items {
		if t, ok := it.(*scene.Text); ok {
			out = append(out, t)
		}
	}
	return out
}

func TestRender(t *testing.T) {
	ctx := newCtx(t)
	s, err := Render("eventmodeling", ctx)
	if err != nil || s.ViewBox != (scene.Rect{X: -30, Y: -30, W: 60, H: 60}) {
		t.Errorf("empty: %v %+v", err, s)
	}
	files, _ := filepath.Glob("../../testdata/corpus/eventmodeling/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	for _, f := range files {
		src, _ := os.ReadFile(f)
		if _, err := Render(string(src), ctx); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}

	// Data: the name centered, the data's lines in monospace on the left,
	// spaces kept by &nbsp;, entities decoded.
	s, err = Render("eventmodeling\ntf 01 cmd AddItem [[D]]\ndata D {\n  description: 'john'\n  price: 20.4\n}\ntf 02 evt E { <b>x</b> & y }", ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range texts(s) {
		got = append(got, x.Family+"|"+x.Runs[0].Text)
	}
	want := []string{
		`"trebuchet ms", verdana, arial, sans-serif|Command/Read Model`, `"trebuchet ms", verdana, arial, sans-serif|Events`,
		`"trebuchet ms", verdana, arial, sans-serif|AddItem`, "monospace|description:\u00a0'john' \u00a0price:\u00a020.4",
		`"trebuchet ms", verdana, arial, sans-serif|E`, "monospace|x\u00a0&\u00a0y",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("texts:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// A long name is hyphenated at 430 px; long data is clipped to the box.
	long := strings.Repeat("W", 40)
	s, err = Render("eventmodeling\ntf 01 ui "+long+" { "+strings.Repeat("x", 80)+" }", ctx)
	if err != nil {
		t.Fatal(err)
	}
	// wrapLabel hyphenates the name at 430 px, the box (a third of the
	// markup's width) clips both lines.
	var lines []string
	for _, x := range texts(s)[1:] {
		lines = append(lines, x.Family+"|"+x.Runs[0].Text)
	}
	if want := []string{
		`"trebuchet ms", verdana, arial, sans-serif|` + strings.Repeat("W", 21), `"trebuchet ms", verdana, arial, sans-serif|` + strings.Repeat("W", 12),
		"monospace|" + strings.Repeat("x", 39), "monospace|" + strings.Repeat("x", 33),
	}; strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("long:\n%s", strings.Join(lines, "\n"))
	}

	// Many data lines: those below the box are dropped.
	block := strings.Repeat("a b\n", 80)
	s, err = Render("eventmodeling\ntf 01 ui A [[D]]\ndata D {\n"+block+"}", ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range texts(s) {
		if x.Y > s.ViewBox.Y+s.ViewBox.H {
			t.Errorf("text below the drawing at %v", x.Y)
		}
	}
}

func TestLimits(t *testing.T) {
	var b strings.Builder
	b.WriteString("eventmodeling\n")
	for i := range maxFrames + 1 {
		b.WriteString("tf " + strconv.Itoa(i%1000) + " ui A\n")
	}
	if _, err := Parse(b.String()); err == nil {
		t.Error("no error past the frame limit")
	}
}

func FuzzRender(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/eventmodeling/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	ctx := &diagram.Context{Config: config.Defaults(), Theme: vars{}, Fonts: datatest.Fonts(f)}
	if th, err := theme.Get("default", nil); err == nil {
		ctx.Theme = vars{th}
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		_, _ = Render(src, ctx)
	})
}
