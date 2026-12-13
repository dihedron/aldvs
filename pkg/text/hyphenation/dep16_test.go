package hyphenation

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDEP16TrailingDotDigitPreserved(t *testing.T) {
	l, err := New(strings.NewReader(".na5d4p4.\n.na5d4ŕ4.\n4c4ht4.\n"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	want := map[string][]byte{
		".nadp.": {0, 0, 5, 4, 4},
		".nadŕ.": {0, 0, 5, 4, 4},
		"cht.":   {4, 4, 0, 4},
	}
	for k, w := range want {
		got, ok := l.patterns[k]
		if !ok {
			t.Fatalf("missing pattern %q", k)
		}
		if !slices.Equal(got, w) {
			t.Errorf("pattern %q = %v, want %v", k, got, w)
		}
	}
	dbg := l.DebugHyphenate("nadp")
	if !strings.Contains(dbg, ".na5d4p4.\n") {
		t.Errorf("DebugHyphenate did not render .na5d4p4. cleanly:\n%s", dbg)
	}
}

func TestDEP16RealSlovakPatterns(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "..", "patterns", "sk.txt"))
	if err != nil {
		t.Fatalf("open sk.txt: %v", err)
	}
	defer f.Close()
	l, err := New(f)
	if err != nil {
		t.Fatalf("New(sk.txt): %v", err)
	}
	for k, wantLast := range map[string]byte{
		".nadp.": 4,
		".nadŕ.": 4,
		"cht.":   4,
	} {
		pat, ok := l.patterns[k]
		if !ok {
			t.Fatalf("sk.txt missing pattern %q", k)
		}
		if got := pat[len(pat)-1]; got != wantLast {
			t.Errorf("sk.txt pattern %q last priority = %d, want %d (full=%v)", k, got, wantLast, pat)
		}
	}
}

func TestDEP16AllPatternFilesLoad(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "..", "patterns", "*.txt"))
	if err != nil {
		t.Fatalf("glob patterns: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("no pattern files found")
	}
	for _, path := range matches {
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s: %v", path, err)
		}
		l, err := New(f)
		_ = f.Close()
		if err != nil {
			t.Errorf("New(%s) failed: %v", filepath.Base(path), err)
			continue
		}
		for k, pat := range l.patterns {
			for _, p := range pat {
				if p > 9 {
					t.Errorf("%s pattern %q has out-of-range priority %d", filepath.Base(path), k, p)
				}
			}
		}
	}
}

func TestDEP16NonASCIIDigitsDoNotCorruptPriorities(t *testing.T) {
	// U+0660 (Arabic-Indic digit 0) and U+0967 (Devanagari digit 1) are unicode.IsDigit
	// but NOT ASCII TeX priority digits.
	l, err := New(strings.NewReader("a\u0660b\na\u0967b\n"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for k, pat := range l.patterns {
		for _, p := range pat {
			if p > 9 {
				t.Errorf("pattern %q has corrupted priority %d", k, p)
			}
		}
	}
	// Ensure Hyphenate and DebugHyphenate do not panic or corrupt output.
	_ = l.Hyphenate("a\u0660b")
	_ = l.DebugHyphenate("a\u0660b")
}

func TestDEP16MalformedPatternsRejectedAndDebugSafe(t *testing.T) {
	malformed := []string{
		"a..b",
		"a.b",
		".",
		"..",
		"1.a",
		"a.1",
		"12a",
		"123",
	}
	for _, p := range malformed {
		if _, err := New(strings.NewReader(p + "\n")); err == nil {
			t.Errorf("New(%q) succeeded, want error", p)
		}
	}

	// Even if a Lang struct is constructed directly with a mismatched pattern length,
	// DebugHyphenate and Hyphenate must not panic.
	l := &Lang{
		hyphenatedWords: make(map[string][]patternposition),
		patterns:        map[string][]byte{"a..b": {0, 1}},
		maxPatternLen:   4,
	}
	_ = l.Hyphenate("a..b")
	_ = l.DebugHyphenate("a..b")
}

func TestDEP16BoundedInputAndCache(t *testing.T) {
	// Exceed maxPatternBytes.
	oversized := bytes.NewReader(bytes.Repeat([]byte("a1b\n"), maxPatternBytes/4+10))
	if _, err := New(oversized); err == nil {
		t.Errorf("expected error for input exceeding maxPatternBytes")
	}

	// Exceed maxPatternCount with unique short patterns.
	var sb strings.Builder
	sb.Grow((maxPatternCount + 10) * 8)
	for i := 0; i <= maxPatternCount; i++ {
		// Encode i in base-26 lowercase letters so every pattern is unique & valid.
		n := i
		var buf [6]byte
		for j := 5; j >= 0; j-- {
			buf[j] = 'a' + byte(n%26)
			n /= 26
		}
		sb.Write(buf[:])
		sb.WriteByte('\n')
	}
	if _, err := New(strings.NewReader(sb.String())); err == nil {
		t.Errorf("expected error for pattern count exceeding maxPatternCount")
	}

	// Cache stays bounded across > maxCachedWords unique words, and long words are not cached.
	l, err := New(strings.NewReader("a1b\n"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for i := 0; i < maxCachedWords+500; i++ {
		_ = l.Hyphenate(fmt.Sprintf("ab%d", i))
	}
	if got := len(l.hyphenatedWords); got > maxCachedWords {
		t.Errorf("cache size = %d, exceeds maxCachedWords (%d)", got, maxCachedWords)
	}

	longWord := strings.Repeat("ab", maxCachedWordRunes)
	_ = l.Hyphenate(longWord)
	if _, ok := l.hyphenatedWords["."+longWord+"."]; ok {
		t.Errorf("oversized word was cached despite exceeding maxCachedWordRunes")
	}
}
