package common

import (
	"sync"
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
