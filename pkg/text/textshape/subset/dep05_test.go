package subset

import "testing"

func TestDEP05CyclicCFFSubrNoStackOverflow(t *testing.T) {
	// 2-byte self-calling global subr 0: -107 (byte 32) + callgsubr (29).
	// Previously caused an unrecoverable fatal Go stack overflow in computeHintsRecursive.
	globalSubrs := [][]byte{{32, 29}}
	cs := []byte{32, 29, 14} // callgsubr 0, endchar
	bias := calcSubrBias(len(globalSubrs))

	_ = computeTotalHintCount(cs, globalSubrs, nil, bias, 107, nil)

	gc, lc := collectSubrClosure([][]byte{cs}, globalSubrs, nil)
	if !gc[0] || len(lc) != 0 {
		t.Fatalf("unexpected closure: global=%v local=%v", gc, lc)
	}
}

func TestDEP05ExponentialCFFSubrTreeBounded(t *testing.T) {
	// Binary tree of 20 global subrs: subr i calls subr i+1 twice.
	// Without an operation budget this performs >2^20 (or 2^64) calls.
	const n = 20
	bias := calcSubrBias(n) // 107
	globalSubrs := make([][]byte, n)
	for i := range n - 1 {
		b := byte(139 + (i + 1) - bias)
		globalSubrs[i] = []byte{b, 29, b, 29, 11}
	}
	globalSubrs[n-1] = []byte{11}
	cs := []byte{byte(139 - bias), 29, 14}

	// Both walkers must terminate promptly under the operation budget.
	_ = computeTotalHintCount(cs, globalSubrs, nil, bias, 107, nil)

	opsLeft := maxSubrWalkOps
	hintCount := 0
	stack := make([]int, 0, 48)
	gc := map[int]bool{}
	lc := map[int]bool{}
	collectSubrsFromCharString(cs, globalSubrs, nil, bias, 107, gc, lc, &hintCount, &stack, 0, &opsLeft, nil, subrRef{}, nil)
	if opsLeft > 0 {
		t.Logf("bounded by depth (%d) before ops exhausted (opsLeft=%d)", maxSubrCallDepth, opsLeft)
	}
}
