package mathtex

import "testing"

func TestStyledZeroAllocs(t *testing.T) {
	if got := styled('R', "double-struck"); got != 0x211D {
		t.Fatalf("styled(R, double-struck) = %U, want U+211D", got)
	}
	if got := styled('α', "bold"); got != 0x1D6C2 {
		t.Fatalf("styled(α, bold) = %U, want U+1D6C2", got)
	}
	if got := styled('∂', "bold"); got != 0x1D6DB {
		t.Fatalf("styled(∂, bold) = %U, want U+1D6DB", got)
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = styled('x', "bold")
		_ = styled('h', "italic")
		_ = styled('α', "bold")
		_ = styled('∂', "bold")
	})
	if allocs != 0 {
		t.Fatalf("styled allocated %.1f times per run, want 0", allocs)
	}
}
