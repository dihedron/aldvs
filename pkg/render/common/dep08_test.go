package common

import (
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2/lexers"
	"testing"
)

func TestDEP08SafeTokeniseRakuNoPanicOrRace(t *testing.T) {
	// Unclosed `=begin` pod previously panicked in Chroma's raku lexer, and
	// concurrent calls raced on shared global rule slices.
	const rakuSrc = "=begin pod\nhello\n"
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, lang := range []string{"raku", "perl6"} {
				budget := 0
				toks, known, ok := SafeTokenise(lang, rakuSrc, &budget)
				if !known || ok || len(toks) != 0 {
					t.Errorf("SafeTokenise(%q) = (%d, %v, %v), want (0, true, false)", lang, len(toks), known, ok)
				}
			}
		}()
	}
	wg.Wait()
}

func TestDEP08SafeTokeniseValidAndBudgets(t *testing.T) {
	budget := 0
	toks, known, ok := SafeTokenise("go", "package main\nfunc main() {}\n", &budget)
	if !known || !ok || len(toks) == 0 {
		t.Fatalf("SafeTokenise(go) = (%d, %v, %v)", len(toks), known, ok)
	}

	_, known, ok = SafeTokenise("nonexistent-lang-xyz", "hello", &budget)
	if known || ok {
		t.Fatalf("expected unknown language to return known=false, ok=false")
	}

	// Exhaust document budget.
	budget = MaxDocHighlightBytes
	_, known, ok = SafeTokenise("go", "package main", &budget)
	if !known || ok {
		t.Fatalf("expected exhausted document budget to fall back to plain")
	}
}

func TestDEP08SafeTokeniseBlockSizeAndDeadline(t *testing.T) {
	big := make([]byte, MaxHighlightBytes+1)
	if _, known, ok := SafeTokenise("go", string(big), nil); !known || ok {
		t.Fatalf("oversized block: known=%v ok=%v, want true false", known, ok)
	}
	src := ""
	for range 100 {
		src += "x := 1\n"
	}
	if toks, _, ok := tokeniseWithRecover(lexers.Get("go"), src, -time.Second); ok || toks != nil {
		t.Fatalf("past deadline: %d tokens, ok=%v; want none", len(toks), ok)
	}
}
