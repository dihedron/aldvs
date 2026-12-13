package pdf

import (
	"bytes"
	"compress/zlib"
	"io"
	"os"
	"regexp"
	"strconv"
	"testing"
)

func TestAUD09NameEscapesAllDelimitersAndNonRegularBytes(t *testing.T) {
	for _, tc := range []struct {
		name Name
		want string
	}{
		{"a<b>[c]{d}%e", "/a#3cb#3e#5bc#5d#7bd#7d#25e"},
		{"a/b", "/a#2fb"},
		{"a\x00b\xff", "/a#00b#ff"},
	} {
		if got := tc.name.String(); got != tc.want {
			t.Errorf("Name(%q) = %q, want %q", string(tc.name), got, tc.want)
		}
	}
}

func TestAUD09ToUnicodeChunksBFCharAt100(t *testing.T) {
	const crimson = "../../testdata/fonts/CrimsonPro-Regular.ttf"
	if _, err := os.Stat(crimson); err != nil {
		t.Skipf("font fixture missing: %v", err)
	}
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	face, err := pw.LoadFace(crimson, 0)
	if err != nil {
		t.Fatal(err)
	}
	var runes []rune
	for r := rune(0x0021); len(runes) < 230 && r < 0x0250; r++ {
		if g := face.Codepoints([]rune{r}); len(g) == 1 && g[0] != 0 {
			runes = append(runes, r)
		}
	}
	if len(runes) < 150 {
		t.Fatalf("expected >=150 runes, got %d", len(runes))
	}
	for i, gid := range face.Codepoints(runes) {
		face.RegisterGlyph(gid, string(runes[i]))
	}
	if err := face.CompactSubset(); err != nil {
		t.Fatal(err)
	}
	stream := pw.NewObject()
	_ = stream.Save()
	page := pw.AddPage(stream, pw.NextObject())
	page.Faces = []*Face{face}
	if err := pw.Finish(); err != nil {
		t.Fatal(err)
	}
	var cmap []byte
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(buf.Bytes(), -1) {
		data := m[1]
		if r, err := zlib.NewReader(bytes.NewReader(data)); err == nil {
			if inflated, err := io.ReadAll(r); err == nil {
				data = inflated
			}
		}
		if bytes.Contains(data, []byte("beginbfchar")) {
			cmap = data
		}
	}
	if cmap == nil {
		t.Fatal("no ToUnicode CMap in output")
	}
	counts := regexp.MustCompile(`(\d+) beginbfchar`).FindAllSubmatch(cmap, -1)
	if len(counts) < 2 {
		t.Fatalf("expected multiple beginbfchar blocks for %d runes, got %d:\n%s", len(runes), len(counts), cmap[:min(len(cmap), 300)])
	}
	for _, m := range counts {
		n, _ := strconv.Atoi(string(m[1]))
		if n > 100 {
			t.Fatalf("beginbfchar block has %d entries (> 100)", n)
		}
	}
}
