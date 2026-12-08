package fonts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func readSums(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFilesMatchTheirChecksums(t *testing.T) {
	sums := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(readSums(t)), "\n") {
		f := strings.Fields(line)
		sums[f[1]] = f[0]
	}
	if len(sums) != 13 {
		t.Fatalf("%d checksums, want 13", len(sums))
	}
	for name, want := range sums {
		data, err := files.ReadFile(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != want {
			t.Errorf("%s was changed: the OFL reserves the font names, keep the files as their publishers published them", name)
		}
	}
}

func TestFamilies(t *testing.T) {
	for _, name := range Names() {
		faces, ok := Family(name)
		if !ok || len(faces) < 2 || faces[0].Bold || faces[0].Italic {
			t.Errorf("%s: %d faces, regular first: %v", name, len(faces), ok)
		}
		for _, f := range faces {
			if !bytes.HasPrefix(f.Data, []byte{0, 1, 0, 0}) { // TrueType
				t.Errorf("%s: not a TrueType file", name)
			}
		}
	}
	if _, ok := Family("Comic Sans"); ok {
		t.Error("unknown family found")
	}
	if mono, _ := Family("Noto Sans Mono"); len(mono) != 2 {
		t.Error("Noto Sans Mono has no italic")
	}
	if !bytes.Contains(License(), []byte("SIL OPEN FONT LICENSE")) {
		t.Error("licence text missing")
	}
}

func TestIcons(t *testing.T) {
	r, styles, ok := Icon("heart")
	if !ok || r != 0xf004 || styles != "sr" {
		t.Errorf("heart = %U %q %v", r, styles, ok)
	}
	if _, styles, _ := Icon("github"); styles != "b" {
		t.Errorf("github is in %q", styles)
	}
	if r, _, ok := Icon("home"); !ok || r == 0 { // an alias of house
		t.Error("the alias home is not found")
	}
	if _, _, ok := Icon("no-such-icon"); ok {
		t.Error("an unknown icon was found")
	}
}
