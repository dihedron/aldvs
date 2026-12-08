package pdf

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestALandscapeSectionIsAWidePage(t *testing.T) {
	land := &ast.Section{Level: 1, Title: txt("Wide"), Blocks: ast.Blocks{para("wide body")}}
	land.Attributes = map[string]string{"page-layout": "landscape"}
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.Section{Level: 1, Title: txt("Tall"), Blocks: ast.Blocks{para("tall body")}},
		land,
		&ast.Section{Level: 1, Title: txt("Tall again"), Blocks: ast.Blocks{para("back")}},
	}}
	out := renderDoc(t, d, nil, nil)
	if _, err := exec.LookPath("pdfinfo"); err != nil {
		t.Skip("pdfinfo is not installed")
	}
	f := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(f, out, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := exec.Command("pdfinfo", "-f", "1", "-l", "9", f).Output()
	if err != nil {
		t.Fatal(err)
	}
	var wide, tall int
	for _, l := range strings.Split(string(info), "\n") {
		switch {
		case strings.Contains(l, "size:") && strings.Contains(l, "841.89 x 595.28"):
			wide++
		case strings.Contains(l, "size:") && strings.Contains(l, "595.28 x 841.89"):
			tall++
		}
	}
	if wide != 1 || tall < 2 {
		t.Errorf("want 1 landscape and 2 portrait pages, got %d and %d\n%s", wide, tall, info)
	}
}

func TestRunningHeadHoldsAPicture(t *testing.T) {
	theme := []byte("pdf:\n  header:\n    recto: {left: \"L\", center: \"image:missing.png[height=10pt]\", right: \"R\"}\n    verso: {left: \"L\", center: \"image:missing.png[height=10pt]\", right: \"R\"}\n")
	d := &ast.Document{Blocks: ast.Blocks{&ast.Section{Level: 1, Title: txt("T"), Blocks: ast.Blocks{para("x")}}}}
	out, diags := renderDiagTheme(t, d, theme)
	if txt := pdftotext(t, out); !strings.Contains(txt, "L") || !strings.Contains(txt, "R") {
		t.Errorf("head text missing:\n%s", txt)
	}
	n := 0
	for _, g := range diags {
		if g.Code == "pdf.image" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want one pdf.image report for a missing head picture, got %d: %v", n, diags)
	}
}

func TestArrowsComeFromTheMonoFace(t *testing.T) {
	out := renderDoc(t, &ast.Document{Blocks: ast.Blocks{para("go → there")}}, nil, nil)
	if !strings.Contains(string(out), "NotoSansMono") {
		t.Error("the arrow has no glyph in the text face, and the mono face did not back it up")
	}
}
