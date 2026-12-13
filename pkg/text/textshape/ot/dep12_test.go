package ot

import "testing"

func TestDEP12HorizontalDirectionNewRTLScripts(t *testing.T) {
	for _, tag := range []Tag{MakeTag('G', 'a', 'r', 'a'), MakeTag('S', 'i', 'd', 't')} {
		if got := GetHorizontalDirection(tag); got != DirectionRTL {
			t.Fatalf("GetHorizontalDirection(%s) = %v, want DirectionRTL", tag, got)
		}
	}
}

func TestDEP12ComposeExclusionsDeterminismAndHangul(t *testing.T) {
	// Standard canonical composition works.
	if got, ok := Compose('A', 0x0301); !ok || got != 0x00C1 {
		t.Fatalf("Compose(A, 0301) = %U, %v; want U+00C1", got, ok)
	}
	// Hangul algorithmic decomposition/composition still works without dead map entries.
	if f, s, ok := Decompose(0xAC01); !ok || f != 0xAC00 || s != 0x11A8 {
		t.Fatalf("Decompose(AC01) = %U, %U, %v", f, s, ok)
	}
	if got, ok := Compose(0xAC00, 0x11A8); !ok || got != 0xAC01 {
		t.Fatalf("Compose(AC00, 11A8) = %U, %v", got, ok)
	}
	// Full Composition Exclusions must NOT be composed.
	for _, tc := range [][2]Codepoint{
		{0x0915, 0x093C}, // U+0958 DEVANAGARI LETTER QA (excluded)
		{0x0F42, 0x0FB7}, // U+0F43 TIBETAN LETTER GHA (excluded)
		{0x2ADD, 0x0338}, // U+2ADC FORKING (excluded)
		{0x05D0, 0x05B7}, // U+FB2E HEBREW LETTER ALEF WITH PATAH (excluded)
		{0x0308, 0x0301}, // U+0344 non-starter decomposition (excluded)
	} {
		if got, ok := Compose(tc[0], tc[1]); ok {
			t.Fatalf("Compose(%U, %U) unexpectedly produced excluded %U", tc[0], tc[1], got)
		}
	}
	// second == 0 must never match singleton CJK compatibility decompositions.
	if got, ok := Compose(0x9F9C, 0); ok {
		t.Fatalf("Compose(9F9C, 0) = %U, want false", got)
	}
	// Ensure dead Hangul syllables were stripped from decompositionMap.
	if _, exists := decompositionMap[0xAC00]; exists {
		t.Fatal("dead Hangul entry U+AC00 should not be in decompositionMap")
	}
}
