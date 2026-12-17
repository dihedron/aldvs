package pikchr

import (
	"errors"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/svgreader"
)

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestDraw(t *testing.T) {
	svg, err := Draw(`box "Hello" ; arrow ; circle "World"`)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := svgreader.Parse(strings.NewReader(string(svg)))
	if err != nil {
		t.Fatalf("the SVG does not parse: %v", err)
	}
	if doc.ViewBox.Width <= 0 {
		t.Errorf("no viewBox: %+v", doc.ViewBox)
	}
	if !strings.HasPrefix(string(svg), `<svg width="`) {
		t.Errorf("no size on the root: %.60s", svg)
	}
	if doc.Width <= 0 || doc.Height <= 0 {
		t.Errorf("size %v x %v", doc.Width, doc.Height)
	}
	if !strings.Contains(string(svg), ">Hello<") {
		t.Errorf("no text in %s", svg)
	}
}

// TestRefused: each failure has its code and a message a writer can act on.
func TestRefused(t *testing.T) {
	tests := []struct {
		name, src, code, msg string
	}{
		{"syntax", "box\nbox wid foo\n", "pikchr.invalid", "line 2: no such variable"},
		{"empty", "", "pikchr.invalid", "empty"},
		{"only a comment", "# nothing", "pikchr.invalid", "empty"},
		{"too long", strings.Repeat("box\n", MaxSource/4+1), "pikchr.limit", "64 KiB"},
		// T-PK-01: the two panics fuzzing found in gopikchr.
		{"slice out of range", "&000", "pikchr.panic", "Pikchr failed"},
		{"parser stack", "box " + strings.Repeat("(", 200) + "1", "pikchr.panic", "Pikchr failed"},
		// T-PK-03: Pikchr leaves what looks like an entity as it is.
		{"unknown entity", `box "a &bogus; b"`, "pikchr.markup", "not well-formed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svg, err := Draw(tt.src)
			if svg != nil || code(err) != tt.code || !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("got %q, %v (%s), want %s with %q", svg, err, code(err), tt.code, tt.msg)
			}
		})
	}
}

// TestBreakpoint: T-PK-04, the library's os.Exit cannot be reached.
func TestBreakpoint(t *testing.T) {
	if _, err := Draw("#breakpoint\nbox"); err != nil {
		t.Fatal(err)
	}
	if _, err := Draw("#breakpointX\nbox"); err != nil {
		t.Fatal(err)
	}
}

func TestEntities(t *testing.T) {
	svg, err := Draw(`box "a &amp; b &#169;"`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(svg), "&amp;") || !strings.Contains(string(svg), "&#169;") {
		t.Errorf("entity lost: %s", svg)
	}
}

func TestCache(t *testing.T) {
	var c Cache
	a, err := c.Draw("box")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := c.Draw("box"); &a[0] != &b[0] {
		t.Error("the same source was drawn twice")
	}
	if _, err := c.Draw("&000"); code(err) != "pikchr.panic" {
		t.Errorf("got %v", err)
	}
	for i := 2; i < MaxDiagrams; i++ {
		if _, err := c.Draw("box wid " + strings.Repeat("1", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Draw("circle"); code(err) != "pikchr.limit" {
		t.Errorf("the %dth diagram: %v", MaxDiagrams+1, err)
	}
	if _, err := c.Draw("box"); err != nil {
		t.Errorf("a diagram already drawn: %v", err)
	}
}

func TestIsBlock(t *testing.T) {
	for _, c := range []struct {
		name, style, lang string
		want              bool
	}{
		{"listing", "pikchr", "", true},
		{"literal", "pikchr", "", true},
		{"listing", "source", "pikchr", true},
		{"listing", "source", "go", false},
		{"example", "pikchr", "", false},
	} {
		if IsBlock(c.name, c.style, c.lang) != c.want {
			t.Errorf("IsBlock(%q, %q, %q) is not %v", c.name, c.style, c.lang, c.want)
		}
	}
}

func FuzzDraw(f *testing.F) {
	for _, s := range []string{
		"box; arrow; circle",
		`B: box "x"; arrow from B.e chop; oval "y" fit`,
		"define m { box $1 }\nm(wid 1)",
		"&000", "box ((((1", `text "a &x"`,
		"arc 0X800000000+++++",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		svg, err := Draw(s)
		if (svg == nil) == (err == nil) {
			t.Fatalf("svg %q and err %v", svg, err)
		}
		if err != nil && code(err) == "" {
			t.Fatalf("no code: %v", err)
		}
	})
}

func BenchmarkDraw(b *testing.B) {
	src := strings.Repeat(`box "step" fit; arrow; `, 200)
	for b.Loop() {
		if _, err := Draw(src); err != nil {
			b.Fatal(err)
		}
	}
}
