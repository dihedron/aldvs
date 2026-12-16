package state

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/jison"
)

// twoWordsThenBrace gives what jison's \w+\s+\w+.*?\{ gives, at every
// position.
func TestTwoWordsThenBrace(t *testing.T) {
	re := jison.Regexp(`^(?:\w+\s+\w+.*?\{)`)
	parts := []string{"a", "bc", " ", "\n", "\r", "\t", "{", "}", "-", " ", " ", "é", "x{"}
	rnd := rand.New(rand.NewPCG(3, 4))
	for range 5000 {
		var b strings.Builder
		for range rnd.IntN(10) {
			b.WriteString(parts[rnd.IntN(len(parts))])
		}
		src := b.String()
		lx := jison.New(jison.Options[string]{}, jison.Scan("", func(s *scanner) int {
			got, want := twoWordsThenBrace(s), -1
			if m := re.FindStringIndex(src[s.Pos():]); m != nil {
				want = m[1]
			}
			if got != want {
				t.Fatalf("%q at %d: %d, want %d", src, s.Pos(), got, want)
			}
			return -1
		}, "X"), jison.On("", `[\s\S]`, ""))
		if _, err := lx.Lex(src); err != nil {
			t.Fatal(err)
		}
	}
}
