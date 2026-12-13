package hyphenation

import (
	"strings"
	"testing"
	"time"
)

func TestAUD12HyphenateLinearOnLongToken(t *testing.T) {
	l, err := New(strings.NewReader("a1b b1c .a2b\n"))
	if err != nil {
		t.Fatal(err)
	}
	clone := l.Clone()
	word := strings.Repeat("a", 10_000)
	start := time.Now()
	_ = clone.Hyphenate(word)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Hyphenate took %v on 10k-rune token, expected linear time", elapsed)
	}
	// Verify normal hyphenation still works on the clone.
	if pts := clone.Hyphenate("abc"); len(pts) == 0 {
		t.Fatalf("expected hyphenation points for abc, got %v", pts)
	}
}
