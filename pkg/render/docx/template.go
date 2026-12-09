package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// template is what the file takes from the Word template (.dotx) of a theme:
// its styles, which win over the ones aldvs writes, its colour and font
// theme, and the page of its last section. The template's headers, footers,
// numbering and settings are not taken: the running head comes from the theme
// keys, and lists and settings are the file's own.
type template struct {
	styles   string // word/styles.xml
	theme    string // word/theme/theme1.xml, or ""
	page     bool   // the template sets a page
	w, h     int    // page size, twips
	mar      [4]int // top, right, bottom, left
	hdr, ftr int    // distance of the running head and foot from the edge
}

const maxTemplatePart = 16 << 20

var (
	styleRx = regexp.MustCompile(`(?s)<w:style\b[^>]*?\bw:styleId="([^"]*)"[^>]*?(?:/>|>.*?</w:style>)`)
	tagRx   = regexp.MustCompile(`<w:(pgSz|pgMar)\b[^>]*>`)
	attrRx  = regexp.MustCompile(`\bw:(\w+)="(-?\d+)"`)
)

// readTemplate reads the parts the file uses from a Word template.
func readTemplate(b []byte) (*template, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("the template is not a Word package: %w", err)
	}
	read := func(name string) (string, bool, error) {
		for _, f := range zr.File {
			if f.Name != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return "", false, err
			}
			defer func() { _ = rc.Close() }()
			data, err := io.ReadAll(io.LimitReader(rc, maxTemplatePart+1))
			if err != nil {
				return "", false, err
			}
			if len(data) > maxTemplatePart {
				return "", false, fmt.Errorf("%s is larger than %d bytes", name, maxTemplatePart)
			}
			return string(data), true, nil
		}
		return "", false, nil
	}
	t := &template{}
	var ok bool
	if t.styles, ok, err = read("word/styles.xml"); err != nil || !ok || !strings.Contains(t.styles, "</w:styles>") {
		return nil, fmt.Errorf("the template has no word/styles.xml (%v)", err)
	}
	if t.theme, _, err = read("word/theme/theme1.xml"); err != nil {
		return nil, err
	}
	doc, _, err := read("word/document.xml")
	if err != nil {
		return nil, err
	}
	// the last section of the template sets the page
	if i := strings.LastIndex(doc, "<w:sectPr"); i >= 0 {
		for _, m := range tagRx.FindAllString(doc[i:], -1) {
			v := map[string]int{}
			for _, a := range attrRx.FindAllStringSubmatch(m, -1) {
				v[a[1]], _ = strconv.Atoi(a[2])
			}
			if strings.HasPrefix(m, "<w:pgSz") && v["w"] > 0 && v["h"] > 0 {
				t.w, t.h, t.page = v["w"], v["h"], true
			}
			if strings.HasPrefix(m, "<w:pgMar") {
				t.mar = [4]int{v["top"], v["right"], v["bottom"], v["left"]}
				t.hdr, t.ftr = v["header"], v["footer"]
			}
		}
	}
	t.page = t.page && t.w-t.mar[1]-t.mar[3] > 720
	return t, nil
}

// merge returns the styles part of the file: the template's, and after them
// the styles of aldvs (ours) that the template does not define. A style the
// template has keeps the template's look; one it lacks, a list paragraph or a
// table style of aldvs, comes from the theme keys.
func (t *template) merge(ours string) string {
	have := map[string]bool{}
	for _, m := range styleRx.FindAllStringSubmatch(t.styles, -1) {
		have[m[1]] = true
	}
	var add strings.Builder
	for _, m := range styleRx.FindAllStringSubmatch(ours, -1) {
		if !have[m[1]] {
			add.WriteString(m[0])
		}
	}
	i := strings.LastIndex(t.styles, "</w:styles>")
	return t.styles[:i] + add.String() + t.styles[i:]
}
