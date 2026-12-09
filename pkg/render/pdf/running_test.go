package pdf

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

const runningTheme = `pdf:
  header:
    recto: {left: "{section-title}", right: "{doctitle}"}
    verso: {left: "{doctitle}", right: "{section-title}"}
  footer:
    recto: {left: "{author}", center: "", right: "Page {page-number} of {page-count}"}
    verso: {left: "Page {page-number} of {page-count}", center: "", right: "{author}"}
`

func TestRunningHeadsAndFootsFollowThePage(t *testing.T) {
	d := chapters(4, map[string]string{"author": "Ann Author"})
	text := pdftotext(t, renderDoc(t, d, nil, []byte(runningTheme)))
	pages := strings.Split(strings.TrimRight(text, "\f"), "\f")
	if len(pages) < 4 {
		t.Fatalf("pages = %d", len(pages))
	}
	for i, pg := range pages {
		n := i + 1
		if !strings.Contains(pg, "Page "+strconv.Itoa(n)+" of "+strconv.Itoa(len(pages))) {
			t.Errorf("page %d: no foot:\n%s", n, pg)
		}
		if !strings.Contains(pg, "Ann Author") || !strings.Contains(pg, "Book") {
			t.Errorf("page %d: no author or title", n)
		}
		// the head names the chapter the page is in, never a part of it
		m := regexp.MustCompile(`Chapter \d`).FindString(strings.SplitN(pg, "\n", 3)[0])
		if m == "" {
			t.Errorf("page %d: no chapter in the head: %q", n, strings.SplitN(pg, "\n", 2)[0])
		}
		if strings.Contains(strings.SplitN(pg, "\n", 2)[0], "Part") {
			t.Errorf("page %d: the head names a part", n)
		}
	}
}

func TestTheTitlePageHoldsTheTitleAlone(t *testing.T) {
	d := chapters(1, map[string]string{"title-page": "", "author": "Ann Author", "revnumber": "v2", "revdate": "2026-12-07", "revremark": "Draft", "toc": ""})
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	first := strings.SplitN(text, "\f", 2)[0]
	for _, want := range []string{"Book", "Ann Author", "Version 2, 2026-12-07", "Draft"} {
		if !strings.Contains(first, want) {
			t.Errorf("title page lacks %q:\n%s", want, first)
		}
	}
	if strings.Contains(first, "Chapter") || strings.Contains(first, "Table of Contents") {
		t.Errorf("the title page holds more than the title:\n%s", first)
	}
	if strings.Contains(strings.TrimSpace(first), "\n1") && strings.HasSuffix(strings.TrimSpace(first), "1") {
		t.Error("the title page carries a page number")
	}
	// no title page without a title; revision with no number or date
	if _, err := renderTry(t, &ast.Document{Attributes: map[string]string{"title-page": ""}, Blocks: ast.Blocks{para("x")}}, nil); err != nil {
		t.Error(err)
	}
	if _, err := renderTry(t, &ast.Document{Title: txt("T"), Attributes: map[string]string{"title-page": ""}}, nil); err != nil {
		t.Error(err)
	}
}

func TestTheFolioDoesNotCountTheTitlePage(t *testing.T) {
	d := chapters(2, map[string]string{"doctype": "book", "author": "Ann Author"})
	out := pdftotext(t, renderDoc(t, d, nil, []byte(runningTheme)))
	if !strings.Contains(out, "Page 1 of") || strings.Contains(out, "Page 0 of") {
		t.Errorf("the first page of the text is not page 1:\n%s", out[:min(len(out), 600)])
	}
	m := regexp.MustCompile(`Page (\d+) of (\d+)`).FindAllStringSubmatch(out, -1)
	last := m[len(m)-1]
	if last[1] != last[2] {
		t.Errorf("the last page is %s of %s", last[1], last[2])
	}
}

func TestRunningRuleAndZoneStyles(t *testing.T) {
	assets(t)
	d := &ast.Document{Title: txt("T"), Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{para("body text")}}
	for name, theme := range map[string]string{
		"line": `
pdf:
  header: {recto: {left: "head", center: "", right: ""}, rule: {thickness: 1pt, width: 50%}, left: {font: default-mono-font, size: 7pt, color: "#ff0000"}}
  footer: {rule: {thickness: 1pt}, center: {font: default-sans-font}}`,
		"image": `
pdf:
  header: {recto: {left: "head", center: "", right: ""}, rule: {image: a.png, image-height: 5mm}}
  footer: {rule: {image: a.png}}`,
		"svg": `
pdf:
  header: {recto: {left: "head", center: "", right: ""}, rule: {image: d.svg}}
  footer: {rule: {image: d.svg}}`,
	} {
		// no pdftotext here: a skip would end the loop at its first theme
		if pdf := renderDoc(t, d, nil, []byte(theme)); len(pdf) == 0 {
			t.Errorf("%s: no output", name)
		}
	}
	_, diags := renderDiagTheme(t, d, []byte(`pdf: {footer: {rule: {image: nope.png}}}`))
	found := false
	for _, dg := range diags {
		found = found || dg.Code == "pdf.image"
	}
	if !found {
		t.Error("a missing separator image is not reported")
	}
	text := pdftotext(t, renderDoc(t, d, nil, []byte(`pdf: {header: {recto: {left: "head"}, rule: {thickness: 1pt}}}`)))
	if !strings.Contains(text, "head") || !strings.Contains(text, "body text") {
		t.Errorf("text missing in %q", text)
	}
}

func TestThemeRejectsBadRunningFont(t *testing.T) {
	for _, y := range []string{"pdf: {header: {font: comic}}", "pdf: {footer: {left: {font: comic}}}", "pdf: {footer: {font: \"\"}}", "pdf: {header: {rule: {width: 150%}}}"} {
		if _, err := load([]byte(y)); err == nil {
			t.Errorf("%s accepted", y)
		}
	}
}

func TestTheTitleLogoIsOnTheTitlePage(t *testing.T) {
	assets(t)
	attrs := map[string]string{"title-page": "", "imagesdir": "img"}
	plain := renderDoc(t, chapters(1, attrs), nil, nil)
	attrs["title-logo-image"] = "image:a.png[width=60pt]"
	with := renderDoc(t, chapters(1, attrs), nil, nil)
	if bytes.Count(with, []byte("/Subtype /Image")) <= bytes.Count(plain, []byte("/Subtype /Image")) && len(with) <= len(plain) {
		t.Error("the logo is not in the PDF")
	}
	attrs["title-logo-image"] = "image:nothing.png[]"
	if _, err := renderTry(t, chapters(1, attrs), nil); err != nil {
		t.Errorf("a logo that is not there stops the conversion: %v", err)
	}
}
