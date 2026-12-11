package svgreader

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const useHead = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:xlink='http://www.w3.org/1999/xlink' width='100pt' height='40pt' viewBox='0 0 100 40'>`

func parseUse(t *testing.T, body string) *Document {
	t.Helper()
	doc, err := Parse(strings.NewReader(useHead + body + `</svg>`))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// paths collects the paths of the tree, with the transform of the groups
// above them, joined by ";".
func paths(es []Element, tf string, out *[]string) {
	for _, e := range es {
		switch e := e.(type) {
		case Group:
			paths(e.Children, tf+"["+e.Transform+"]", out)
		case Path:
			*out = append(*out, e.D+"|"+tf+"["+e.Transform+"]|"+e.Style.Fill)
		}
	}
}

func TestUseDrawsWhatItNames(t *testing.T) {
	for name, body := range map[string]string{
		"xlink:href": `<defs><path id='p' d='M0 0H1'/></defs><use x='10' y='5' xlink:href='#p'/>`,
		"href":       `<defs><path id='p' d='M0 0H1'/></defs><use x='10' y='5' href='#p'/>`,
		"forward":    `<use x='10' y='5' href='#p'/><defs><path id='p' d='M0 0H1'/></defs>`,
		"no defs":    `<path id='p' d='M0 0H1' fill='none'/><use x='10' y='5' href='#p'/>`,
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			paths(parseUse(t, body).Elements, "", &got)
			if len(got) == 0 || !strings.Contains(got[len(got)-1], "M0 0H1") {
				t.Fatalf("the use draws nothing: %v", got)
			}
			if last := got[len(got)-1]; !strings.Contains(last, "translate(10 5)") {
				t.Errorf("the position of the use is lost: %s", last)
			}
		})
	}
}

func TestUseChainAndInheritance(t *testing.T) {
	// dvisvgm: a use of a use of a path, drawn with the fill of its group
	doc := parseUse(t, `<defs><path id='g' d='M0 0H1'/><use id='u' xlink:href='#g' transform='scale(2)'/></defs>`+
		`<g fill='red'><use x='3' y='4' xlink:href='#u'/></g>`)
	var got []string
	paths(doc.Elements, "", &got)
	if len(got) != 1 {
		t.Fatalf("want one path, got %v", got)
	}
	if !strings.Contains(got[0], "scale(2)") || !strings.Contains(got[0], "translate(3 4)") {
		t.Errorf("transforms lost: %s", got[0])
	}
	var fills []string
	var walk func(es []Element)
	walk = func(es []Element) {
		for _, e := range es {
			if g, ok := e.(Group); ok {
				fills = append(fills, g.Style.Fill)
				walk(g.Children)
			}
		}
	}
	walk(doc.Elements)
	if !strings.Contains(strings.Join(fills, ","), "red") {
		t.Errorf("the fill of the group does not reach the use: %v", fills)
	}
}

func TestUseOfNothingDrawsNothing(t *testing.T) {
	doc := parseUse(t, `<use href='#nope'/><use/>`)
	var got []string
	paths(doc.Elements, "", &got)
	if len(got) != 0 {
		t.Errorf("a use of nothing drew %v", got)
	}
}

func TestUseCycleIsRefused(t *testing.T) {
	_, err := Parse(strings.NewReader(useHead + `<g id='a'><use href='#a'/></g><use href='#a'/></svg>`))
	if !errors.Is(err, ErrLimit) {
		t.Errorf("a use that contains itself gave %v, want ErrLimit", err)
	}
}

func TestUseExpansionIsBounded(t *testing.T) {
	// each level uses the one below ten times: 10^n elements from n lines
	var b strings.Builder
	b.WriteString(`<defs><path id='l0' d='M0 0H1'/>`)
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&b, `<g id='l%d'>%s</g>`, i, strings.Repeat(fmt.Sprintf(`<use href='#l%d'/>`, i-1), 10))
	}
	b.WriteString(`</defs><use href='#l8'/>`)
	_, err := Parse(strings.NewReader(useHead + b.String() + `</svg>`))
	if !errors.Is(err, ErrLimit) {
		t.Errorf("a billion uses gave %v, want ErrLimit", err)
	}
}

func TestUseRenders(t *testing.T) {
	doc := parseUse(t, `<defs><path id='p' d='M0 0H10V10H0Z'/></defs><use x='10' y='5' href='#p' fill='red'/>`)
	out := doc.RenderPDF(RenderOptions{Width: 100, Height: 40})
	if !strings.Contains(out, " f") && !strings.Contains(out, "\nf") {
		t.Errorf("no fill in the stream: %q", out)
	}
	if !strings.Contains(out, "re") && !strings.Contains(out, " l") {
		t.Errorf("no path in the stream: %q", out)
	}
}
