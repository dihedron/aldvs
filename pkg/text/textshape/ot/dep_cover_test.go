package ot

import (
	"encoding/binary"
	"os"
	"testing"
)

// The package-level Shape caches one Shaper per *Font, at most 64.
func TestShapeCacheIsBounded(t *testing.T) {
	fontBytes, err := os.ReadFile("../testdata/fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Skipf("test font unavailable: %v", err)
	}
	for range 70 {
		font, err := ParseFont(fontBytes, 0)
		if err != nil {
			t.Fatalf("ParseFont: %v", err)
		}
		buf := NewBuffer()
		buf.AddString("ab")
		buf.Direction = DirectionLTR
		if err := Shape(font, buf, nil); err != nil {
			t.Fatalf("Shape: %v", err)
		}
	}
	shaperCacheMu.Lock()
	n := len(shaperCache)
	shaperCacheMu.Unlock()
	if n > 64 {
		t.Fatalf("shaper cache holds %d shapers, want at most 64", n)
	}
}

// Subtable lengths below the header size stop the loop; lengths past the end
// are clamped to the table.
func TestParseKernBadSubtableLengths(t *testing.T) {
	ms := func(length int) []byte {
		b := make([]byte, 4+6+8)
		binary.BigEndian.PutUint16(b[2:], 1) // one subtable
		binary.BigEndian.PutUint16(b[6:], uint16(length))
		return b
	}
	apple := func(length int) []byte {
		b := make([]byte, 8+8+8)
		binary.BigEndian.PutUint16(b, 1)     // version 1
		binary.BigEndian.PutUint32(b[4:], 1) // one subtable
		binary.BigEndian.PutUint32(b[8:], uint32(length))
		return b
	}
	for name, data := range map[string][]byte{
		"ms short":    ms(3),
		"ms long":     ms(0xFFFF),
		"apple short": apple(4),
		"apple long":  apple(1 << 30),
	} {
		t.Run(name, func(t *testing.T) {
			_, _ = ParseKern(data, 10) // must not panic or loop
		})
	}
}
