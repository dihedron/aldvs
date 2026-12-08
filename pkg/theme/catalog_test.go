package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func builtin(manifest string) *Pack {
	m, err := ParseManifest([]byte(manifest))
	if err != nil {
		panic(err)
	}
	return &Pack{Manifest: m, FS: fstest.MapFS{
		"fonts/Sans.ttf":  {Data: []byte("sans")},
		"fonts/Serif.ttf": {Data: []byte("serif")},
	}, Path: "built-in " + m.Name}
}

func TestScanDirVersions(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: ent\nversion: 1.0.3\n", nil)
	pack(t, dir, "name: ent\nversion: 1.1.0\n", nil)
	pack(t, dir, "name: ent\nversion: 2.0.0-rc.1\n", nil)
	pack(t, dir, "name: other\n", nil)
	if err := os.WriteFile(filepath.Join(dir, "README.txt"), []byte("not a pack"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, errs := ScanDir(dir)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for ref, want := range map[string]string{
		"ent":            "1.1.0", // the highest release; the pre-release is not taken
		"ent@1.0.3":      "1.0.3",
		"ent@2.0.0-rc.1": "2.0.0-rc.1",
		"other":          "0.0.0",
		"other@0.0.0":    "0.0.0",
	} {
		r, err := ParseRef(ref)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Find(r)
		if err != nil {
			t.Errorf("Find(%s): %v", ref, err)
			continue
		}
		if p.Manifest.Version.String() != want {
			t.Errorf("Find(%s) = %s, want %s", ref, p.Manifest.Version, want)
		}
	}
}

func TestFindErrors(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: ent\nversion: 1.0.3\n", nil)
	pack(t, dir, "name: ent\nversion: 1.1.0\n", nil)
	pack(t, dir, "name: pre\nversion: 1.0.0-rc.1\n", nil)
	c, _ := ScanDir(dir)
	for ref, want := range map[string]string{
		"nope":      `"nope"`,
		"ent@1.0.2": "found 1.0.3, 1.1.0",
		"pre":       "pre-release",
	} {
		r, _ := ParseRef(ref)
		_, err := c.Find(r)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Find(%s): %v, want %q", ref, err, want)
		}
	}
}

func TestScanDirProblems(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: good\n", nil)
	// the file is not named after the manifest
	writeZip(t, dir, "ent-1.0.3.zip", map[string]string{"theme.yaml": "name: ent\nversion: 1.0.4\n"})
	// no version in the manifest: the name must say 0.0.0
	writeZip(t, dir, "plain.zip", map[string]string{"theme.yaml": "name: plain\n"})
	// a broken archive
	if err := os.WriteFile(filepath.Join(dir, "broken-1.0.0.zip"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	// the name of a built-in theme
	pack(t, dir, "name: default\n", nil)
	c, errs := ScanDir(dir, builtin("name: default\n"))
	all := ""
	for _, e := range errs {
		all += e.Error() + "\n"
	}
	for _, want := range []string{
		"ent-1.0.3.zip: the manifest says ent-1.0.4.zip",
		"plain.zip: the manifest says plain-0.0.0.zip",
		"broken-1.0.0.zip",
		"default-0.0.0.zip: the name default is a built-in theme",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no error with %q in:\n%s", want, all)
		}
	}
	if len(errs) != 4 {
		t.Errorf("%d errors, want 4:\n%s", len(errs), all)
	}
	if _, err := c.Find(Ref{Name: "good"}); err != nil {
		t.Errorf("the good pack is lost: %v", err)
	}
	if _, err := c.Find(Ref{Name: "default"}); err != nil {
		t.Errorf("the built-in theme is lost: %v", err)
	}
}

func TestScanDirDuplicate(t *testing.T) {
	// two files cannot both be named for one manifest, so a duplicate shows
	// as the wrong name of one of them; a duplicate across the catalog and a
	// pack given by path is allowed, and the pack by path wins
	dir := t.TempDir()
	pack(t, dir, "name: ent\nversion: 1.0.0\ndescription: from the directory\n", nil)
	c, errs := ScanDir(dir)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	wip := t.TempDir()
	if err := os.WriteFile(filepath.Join(wip, "theme.yaml"), []byte("name: ent\nversion: 1.0.0\ndescription: work in progress\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenPack(wip)
	if err != nil {
		t.Fatal(err)
	}
	c.Use(p)
	got, err := c.Find(Ref{Name: "ent"})
	if err != nil || got.Manifest.Description != "work in progress" {
		t.Errorf("Find after Use: %v, %v", got, err)
	}
}

func TestScanDirMissing(t *testing.T) {
	c, errs := ScanDir(filepath.Join(t.TempDir(), "nope"))
	if len(errs) != 0 {
		t.Errorf("a missing theme directory is not an error: %v", errs)
	}
	if _, err := c.Find(Ref{Name: "x"}); err == nil {
		t.Error("found a theme in nothing")
	}
}

func TestNewCatalog(t *testing.T) {
	c := NewCatalog(builtin("name: default\n"))
	if _, err := c.Find(Ref{Name: "default"}); err != nil {
		t.Error(err)
	}
	if len(c.Packs()) != 1 {
		t.Errorf("packs: %d", len(c.Packs()))
	}
}
