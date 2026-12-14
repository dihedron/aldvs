package cli

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/theme"
)

func testZip(t *testing.T, manifest string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(theme.ManifestName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

func TestResolveThemeLocalAndRemoteAndThemePacks(t *testing.T) {
	zb, zh := testZip(t, "name: sample\nversion: 1.0.0\nextends: default\n")

	// Local directory resolution + ThemePacks conversion.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample-1.0.0.zip"), zb, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.zip"), []byte("not-a-zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer
	env := &Env{Stderr: &errb}
	ref, _ := theme.ParseRef("sample@1.0.0")
	res, err := ResolveTheme(context.Background(), env, ThemeDirOptions{ThemeDir: dir}, ref, nil)
	if err != nil {
		t.Fatalf("ResolveTheme(local): %v", err)
	}
	if !strings.Contains(errb.String(), "warning:") {
		t.Errorf("expected scan warning for bad.zip, stderr=%q", errb.String())
	}
	packs, err := ThemePacks(res)
	if err != nil || len(packs) != 1 {
		t.Fatalf("ThemePacks = (%d, %v), want (1, nil)", len(packs), err)
	}

	// Remote resolution.
	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "sample", Version: "1.0.0", URL: "sample-1.0.0.zip", SHA256: zh}, false)
	var idxBuf bytes.Buffer
	_ = idx.Write(&idxBuf)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes.json":
			_, _ = w.Write(idxBuf.Bytes())
		case "/sample-1.0.0.zip":
			_, _ = w.Write(zb)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	env.HTTPClient = srv.Client()
	env.ThemeCacheDir = t.TempDir()
	resRemote, err := ResolveTheme(context.Background(), env, ThemeDirOptions{ThemeDir: srv.URL}, ref, nil)
	if err != nil {
		t.Fatalf("ResolveTheme(remote): %v", err)
	}
	packsRemote, err := ThemePacks(resRemote)
	if err != nil || len(packsRemote) != 1 {
		t.Fatalf("ThemePacks(remote) = (%d, %v), want (1, nil)", len(packsRemote), err)
	}
}
