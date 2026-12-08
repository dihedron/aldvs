package mathfont

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestDataIsTheFileOfSHA256SUMS(t *testing.T) {
	sums, err := os.ReadFile("SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(Data())
	want, _, _ := strings.Cut(string(sums), " ")
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("embedded font has sha256 %s, SHA256SUMS says %s", got, want)
	}
	if !strings.Contains(string(sums), FileName) {
		t.Errorf("SHA256SUMS does not name %s", FileName)
	}
}

func TestLicenceTravelsWithTheFont(t *testing.T) {
	if !strings.Contains(License(), "GUST") {
		t.Error("the licence text is not the GUST Font License")
	}
}
