package theme

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func makeTestZipBytes(t *testing.T, manifestYAML string, extra map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeFile := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	writeFile(ManifestName, []byte(manifestYAML))
	for name, data := range extra {
		writeFile(name, data)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestOpenPackBytes(t *testing.T) {
	z := makeTestZipBytes(t, "name: remote-a\nversion: 1.2.3\nextends: default\n", nil)
	p, err := OpenPackBytes(z, "https://themes.example.org/blobs/abc.zip")
	if err != nil {
		t.Fatalf("OpenPackBytes: %v", err)
	}
	if p.Manifest.Key() != "remote-a@1.2.3" {
		t.Fatalf("Key() = %q, want remote-a@1.2.3", p.Manifest.Key())
	}
	if p.Path != "https://themes.example.org/blobs/abc.zip" {
		t.Fatalf("Path = %q", p.Path)
	}

	// Reject invalid zip bytes.
	if _, err := OpenPackBytes([]byte("not a zip"), "bad.zip"); err == nil {
		t.Fatal("expected error for non-zip bytes")
	}

	// Reject oversized bytes.
	origMax := maxPackBytes
	maxPackBytes = 16
	defer func() { maxPackBytes = origMax }()
	if _, err := OpenPackBytes(z, "big.zip"); err == nil {
		t.Fatal("expected error for oversized pack bytes")
	}
}

func TestVerifySHA256(t *testing.T) {
	data := []byte("theme pack payload")
	good := sha256Hex(data)
	if err := VerifySHA256(data, good); err != nil {
		t.Fatalf("VerifySHA256(good): %v", err)
	}
	if err := VerifySHA256(data, strings.ToUpper(good)); err != nil {
		t.Fatalf("VerifySHA256(upper): %v", err)
	}
	if err := VerifySHA256(data, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected mismatch error")
	}
	if err := VerifySHA256(data, "not-hex"); err == nil {
		t.Fatal("expected invalid hex error")
	}
}

func TestParseIndexValidAndFind(t *testing.T) {
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("B", 64)
	h3 := strings.Repeat("c", 64)
	raw := fmt.Sprintf(`{
		"schemaVersion": 1,
		"unknownFutureField": true,
		"themes": [
			{
				"name": "corp",
				"version": "1.0.0",
				"description": "Base corporate theme",
				"url": "corp-1.0.0.zip",
				"sha256": %q
			},
			{
				"name": "corp",
				"version": "1.2.0",
				"extends": "corp@1.0.0",
				"url": "https://cdn.example.org/corp-1.2.0.zip",
				"sha256": %q
			},
			{
				"name": "corp",
				"version": "2.0.0-rc.1",
				"url": "corp-2.0.0-rc.1.zip",
				"sha256": %q
			},
			{
				"name": "beta-only",
				"version": "0.1.0-alpha.1",
				"url": "beta-only-0.1.0-alpha.1.zip",
				"sha256": %q
			}
		]
	}`, h1, h2, h3, h1)

	idx, err := ParseIndex(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseIndex: %v", err)
	}
	if len(idx.Themes) != 4 {
		t.Fatalf("len(Themes) = %d, want 4", len(idx.Themes))
	}
	// SHA256 normalized to lowercase.
	if idx.Themes[1].SHA256 != strings.Repeat("b", 64) {
		t.Fatalf("SHA256 not lowercased: %q", idx.Themes[1].SHA256)
	}

	// Exact version lookup.
	refExact, _ := ParseRef("corp@1.0.0")
	e, err := idx.Find(refExact)
	if err != nil || e.Key() != "corp@1.0.0" {
		t.Fatalf("Find(corp@1.0.0) = (%q, %v)", e.Key(), err)
	}

	// Bare name resolves to highest release (1.2.0, skipping 2.0.0-rc.1).
	refBare, _ := ParseRef("corp")
	e, err = idx.Find(refBare)
	if err != nil || e.Key() != "corp@1.2.0" {
		t.Fatalf("Find(corp) = (%q, %v), want corp@1.2.0", e.Key(), err)
	}

	// Exact pre-release lookup succeeds.
	refPre, _ := ParseRef("corp@2.0.0-rc.1")
	e, err = idx.Find(refPre)
	if err != nil || e.Key() != "corp@2.0.0-rc.1" {
		t.Fatalf("Find(corp@2.0.0-rc.1) = (%q, %v)", e.Key(), err)
	}

	// Bare name with only pre-releases fails cleanly.
	refBeta, _ := ParseRef("beta-only")
	if _, err := idx.Find(refBeta); err == nil {
		t.Fatal("expected error for bare ref with only pre-releases")
	}

	// Missing version lists available versions.
	refMissingVer, _ := ParseRef("corp@9.9.9")
	if _, err := idx.Find(refMissingVer); err == nil || !strings.Contains(err.Error(), "1.2.0") {
		t.Fatalf("Find(corp@9.9.9) err = %v, want available versions listed", err)
	}

	// Missing name fails.
	refMissing, _ := ParseRef("nope")
	if _, err := idx.Find(refMissing); err == nil {
		t.Fatal("expected error for missing theme")
	}
}

func TestParseIndexRejectsInvalid(t *testing.T) {
	validHash := strings.Repeat("a", 64)
	cases := map[string]string{
		"bad json":           `{not json`,
		"missing schema":     `{"themes":[]}`,
		"unsupported schema": `{"schemaVersion":2,"themes":[]}`,
		"missing themes":     `{"schemaVersion":1}`,
		"builtin default":    fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"default","version":"1.0.0","url":"d.zip","sha256":%q}]}`, validHash),
		"bad name":           fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"Bad_Name","version":"1.0.0","url":"x.zip","sha256":%q}]}`, validHash),
		"bad version":        fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"v1","url":"x.zip","sha256":%q}]}`, validHash),
		"missing url":        fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"","sha256":%q}]}`, validHash),
		"file scheme url":    fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"file:///etc/passwd","sha256":%q}]}`, validHash),
		"ftp scheme url":     fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"ftp://example.org/x.zip","sha256":%q}]}`, validHash),
		"userinfo url":       fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"https://user:pass@example.org/x.zip","sha256":%q}]}`, validHash),
		"short sha256":       `{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"x.zip","sha256":"abcd"}]}`,
		"non-hex sha256":     fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"x.zip","sha256":%q}]}`, strings.Repeat("z", 64)),
		"bad extends":        fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","extends":"BAD!","url":"x.zip","sha256":%q}]}`, validHash),
		"duplicate entry":    fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"a.zip","sha256":%q},{"name":"ok","version":"1.0.0","url":"b.zip","sha256":%q}]}`, validHash, validHash),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseIndex(strings.NewReader(body)); err == nil {
				t.Errorf("ParseIndex(%s) succeeded, want error", name)
			}
		})
	}

	// Oversized index rejected.
	origMax := MaxIndexBytes
	MaxIndexBytes = 64
	defer func() { MaxIndexBytes = origMax }()
	big := fmt.Sprintf(`{"schemaVersion":1,"themes":[{"name":"ok","version":"1.0.0","url":"x.zip","sha256":%q}]}`, validHash)
	if _, err := ParseIndex(strings.NewReader(big)); err == nil {
		t.Fatal("expected error for oversized index")
	}
}

func TestIndexMutateRoundTripAndClosure(t *testing.T) {
	idx := NewIndex()
	h := strings.Repeat("1", 64)

	if err := idx.Add(IndexEntry{Name: "child", Version: "1.0.0", Extends: "parent@1.0.0", URL: "child-1.0.0.zip", SHA256: h}, false); err != nil {
		t.Fatalf("Add child: %v", err)
	}
	// Closure fails before parent is added.
	if errs := idx.CheckClosure(); len(errs) == 0 {
		t.Fatal("expected closure error when parent is missing")
	}

	if err := idx.Add(IndexEntry{Name: "parent", Version: "1.0.0", URL: "parent-1.0.0.zip", SHA256: h}, false); err != nil {
		t.Fatalf("Add parent: %v", err)
	}
	if errs := idx.CheckClosure(); len(errs) != 0 {
		t.Fatalf("CheckClosure failed after adding parent: %v", errs)
	}

	// Duplicate without force fails; with force replaces.
	if err := idx.Add(IndexEntry{Name: "parent", Version: "1.0.0", URL: "other.zip", SHA256: h}, false); err == nil {
		t.Fatal("expected duplicate error without force")
	}
	if err := idx.Add(IndexEntry{Name: "parent", Version: "1.0.0", URL: "parent-v1.zip", SHA256: h}, true); err != nil {
		t.Fatalf("Add force replace: %v", err)
	}

	// Removing parent while child extends it fails without force.
	parentRef, _ := ParseRef("parent@1.0.0")
	if err := idx.Remove(parentRef, false); err == nil {
		t.Fatal("expected remove error while child depends on parent")
	}
	// Removing child succeeds, then removing parent succeeds.
	childRef, _ := ParseRef("child@1.0.0")
	if err := idx.Remove(childRef, false); err != nil {
		t.Fatalf("Remove child: %v", err)
	}
	if err := idx.Remove(parentRef, false); err != nil {
		t.Fatalf("Remove parent: %v", err)
	}

	// Cycle detection in CheckClosure.
	_ = idx.Add(IndexEntry{Name: "a", Version: "1.0.0", Extends: "b@1.0.0", URL: "a.zip", SHA256: h}, false)
	_ = idx.Add(IndexEntry{Name: "b", Version: "1.0.0", Extends: "a@1.0.0", URL: "b.zip", SHA256: h}, false)
	if errs := idx.CheckClosure(); len(errs) == 0 {
		t.Fatal("expected cycle error in CheckClosure")
	}

	// Round-trip Write -> ParseIndex.
	var buf bytes.Buffer
	if err := idx.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	reparsed, err := ParseIndex(&buf)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if len(reparsed.Themes) != 2 || reparsed.Themes[0].Name != "a" || reparsed.Themes[1].Name != "b" {
		t.Fatalf("unexpected reparsed themes: %+v", reparsed.Themes)
	}
}

func TestMergeChain(t *testing.T) {
	baseZip := makeTestZipBytes(t, "name: base\nversion: 1.0.0\nextends: default\ncolours:\n  brand: \"#112233\"\n", nil)
	kidZip := makeTestZipBytes(t, "name: kid\nversion: 1.0.0\nextends: base@1.0.0\ncolours:\n  accent: brand\n", nil)
	basePack, err := OpenPackBytes(baseZip, "https://example.org/base.zip")
	if err != nil {
		t.Fatal(err)
	}
	kidPack, err := OpenPackBytes(kidZip, "https://example.org/kid.zip")
	if err != nil {
		t.Fatal(err)
	}
	res, err := MergeChain([]*Pack{basePack, kidPack})
	if err != nil {
		t.Fatalf("MergeChain: %v", err)
	}
	if res.Colours["accent"] != "#112233" {
		t.Fatalf("accent = %q, want #112233", res.Colours["accent"])
	}
	if _, err := MergeChain(nil); err == nil {
		t.Fatal("expected error for empty chain")
	}
}

func FuzzParseIndex(f *testing.F) {
	f.Add(`{"schemaVersion":1,"themes":[]}`)
	f.Add(`{"schemaVersion":1,"themes":[{"name":"a","version":"1.0.0","url":"a.zip","sha256":"` + strings.Repeat("0", 64) + `"}]}`)
	f.Add(`not json`)
	f.Fuzz(func(t *testing.T, s string) {
		idx, err := ParseIndex(strings.NewReader(s))
		if err != nil {
			return
		}
		_ = idx.CheckClosure()
	})
}

func FuzzOpenPackBytes(f *testing.F) {
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Add([]byte("not a zip"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = OpenPackBytes(data, "fuzz.zip")
	})
}
