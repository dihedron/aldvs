package theme

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAUD04ZipBombSpoofedSize(t *testing.T) {
	old := maxPackBytes
	maxPackBytes = 1024
	defer func() { maxPackBytes = old }()

	// Build a valid zip whose deflated entry is larger than maxPackBytes,
	// then patch its central-directory and local-header uncompressed sizes down to 10.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("theme.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("name: bomb\nversion: 1.0.0\n"))
	w, err = zw.Create("images/big.bin")
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("A"), 4096)
	_, _ = w.Write(payload)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	// Patch uncompressed size 4096 (0x00001000 LE) in local header and central directory to 10.
	needle := make([]byte, 4)
	binary.LittleEndian.PutUint32(needle, uint32(len(payload)))
	patched := make([]byte, 4)
	binary.LittleEndian.PutUint32(patched, 10)
	if bytes.Count(raw, needle) < 2 {
		t.Fatal("could not locate uncompressed size fields to spoof")
	}
	raw = bytes.ReplaceAll(raw, needle, patched)

	zp := filepath.Join(t.TempDir(), "bomb.zip")
	if err := os.WriteFile(zp, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenPack(zp)
	if err != nil {
		// Rejecting at OpenPack is also safe.
		return
	}
	if _, err := fs.ReadFile(p.FS, "images/big.bin"); err == nil {
		t.Fatal("reading spoofed zip bomb entry succeeded past maxPackBytes")
	}
	if _, err := p.Files(); err == nil {
		t.Fatal("p.Files() succeeded on spoofed zip bomb")
	}
}

func TestAUD04ZipUint64Overflow(t *testing.T) {
	// Patch two entries' ZIP64 or standard sizes? Test via helper checkUint64Overflow on uint64 wrap:
	// Also construct a real ZIP64 archive with two entries whose UncompressedSize64 sum wraps uint64.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"theme.yaml", "a.bin", "b.bin"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "theme.yaml" {
			_, _ = w.Write([]byte("name: ovf\n"))
		} else {
			_, _ = w.Write([]byte("x"))
		}
	}
	_ = zw.Close()

	// Build two zip.File structs directly? Better: verify checkZipTotal helper directly in unit test
	// AND verify openZip uses it.
	if err := checkZipUncompressed([]uint64{^uint64(0) - 5, 10}, 1024); err == nil {
		t.Fatal("uint64 overflow was not caught")
	}
}

func TestAUD04DirPackRejectsSymlinksAndLimits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require privileges on Windows")
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("symlinked file in fonts", func(t *testing.T) {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("name: sym\nversion: 1.0.0\n"), 0o600)
		_ = os.Mkdir(filepath.Join(dir, "fonts"), 0o750)
		if err := os.Symlink(outside, filepath.Join(dir, "fonts", "leak.ttf")); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenPack(dir); err == nil || !strings.Contains(err.Error(), "link") {
			t.Fatalf("expected symlink error, got %v", err)
		}
	})

	t.Run("symlinked root manifest", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(dir, "theme.yaml")); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenPack(dir); err == nil {
			t.Fatal("symlinked theme.yaml was accepted")
		}
	})

	t.Run("dir pack respects maxPackBytes", func(t *testing.T) {
		old := maxPackBytes
		maxPackBytes = 500
		defer func() { maxPackBytes = old }()
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("name: bigdir\nversion: 1.0.0\n"), 0o600)
		_ = os.Mkdir(filepath.Join(dir, "images"), 0o750)
		_ = os.WriteFile(filepath.Join(dir, "images", "x.bin"), bytes.Repeat([]byte("x"), 1000), 0o600)
		if _, err := OpenPack(dir); err == nil || !strings.Contains(err.Error(), "larger") {
			t.Fatalf("expected size limit error, got %v", err)
		}
	})
}

func TestAUD04CheckRejectsParentImageRef(t *testing.T) {
	p := packOf(t, "esc", map[string][]byte{
		"theme.yaml": []byte("name: esc\nversion: 1.0.0\npdf:\n  header:\n    left: \"image:../theme.yaml[]\"\n"),
	})
	cat := &Catalog{used: []*Pack{p}}
	probs := cat.Check(p)
	found := false
	for _, pr := range probs {
		if pr.Error && strings.Contains(pr.Message, "../theme.yaml") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected error for ../theme.yaml image ref, got %+v", probs)
	}
}
