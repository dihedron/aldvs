package ot

import (
	"os"
	"sync"
	"testing"
)

func TestDEP04ConcurrentShapingNoRace(t *testing.T) {
	fontBytes, err := os.ReadFile("../testdata/fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Skipf("test font unavailable: %v", err)
	}
	font, err := ParseFont(fontBytes, 0)
	if err != nil {
		t.Fatalf("ParseFont: %v", err)
	}
	shaper, err := NewShaper(font)
	if err != nil {
		t.Fatalf("NewShaper: %v", err)
	}

	// Run Latin, Hebrew, Arabic, Devanagari (Indic), and Balinese (USE)
	// concurrently on the exact same *Shaper and *Font under -race.
	samples := []struct {
		text   string
		script Tag
		dir    Direction
	}{
		{"fi fl office résumé", MakeTag('L', 'a', 't', 'n'), DirectionLTR},
		{"שָׁלוֹם עוֹלָם", MakeTag('H', 'e', 'b', 'r'), DirectionRTL},
		{"السَّلَامُ عَلَيْكُمْ", MakeTag('A', 'r', 'a', 'b'), DirectionRTL},
		{"नमस्ते दुनिया", MakeTag('D', 'e', 'v', 'a'), DirectionLTR},
		{"नमः श्रीः", MakeTag('B', 'e', 'n', 'g'), DirectionLTR},
		{"ᬅᬓ᭄ᬱᬭ", MakeTag('B', 'a', 'l', 'i'), DirectionLTR},
	}

	var wg sync.WaitGroup
	for _, sample := range samples {
		for range 4 {
			wg.Add(1)
			go func(text string, script Tag, dir Direction) {
				defer wg.Done()
				for range 20 {
					buf := NewBuffer()
					buf.AddString(text)
					buf.Script = script
					buf.Direction = dir
					shaper.Shape(buf, nil)
				}
			}(sample.text, sample.script, sample.dir)
		}
	}
	wg.Wait()
}
