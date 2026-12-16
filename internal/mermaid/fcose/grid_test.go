package fcose

import (
	"errors"
	"testing"
)

// Nested compounds that each cover the whole grid are refused before their
// cell counts overflow int32 (M14).
func TestGridEntriesCap(t *testing.T) {
	const side = 2048 // 2^22 cells, the most the grid takes
	l := &layout{root: &lgraph{right: side, bottom: side}, repulsionRange: 1}
	for range 600 { // 600 * 2^22 > 2^31
		l.nodes = append(l.nodes, &lnode{w: side - 1, h: side - 1})
	}
	if err := l.updateGrid(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err %v, want ErrInvalid", err)
	}
	l.nodes = l.nodes[:3]
	if err := l.updateGrid(); err != nil {
		t.Fatalf("3 nodes: %v", err)
	}
}
