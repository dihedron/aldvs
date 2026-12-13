package asciimath

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestAUD06DepthAndDuplicateAttributes(t *testing.T) {
	t.Run("braceless unary respects maxDepth", func(t *testing.T) {
		src := strings.Repeat("ul ", 200) + "x"
		if _, err := ToMathML(src, false); err == nil {
			t.Fatal("expected depth limit error for deeply nested unary operators")
		}
	})

	t.Run("braceless binary respects maxDepth", func(t *testing.T) {
		src := strings.Repeat("frac ", 200) + "a" + strings.Repeat(" b", 200)
		if _, err := ToMathML(src, false); err == nil {
			t.Fatal("expected depth limit error for deeply nested binary operators")
		}
	})

	t.Run("nested style variants produce valid XML", func(t *testing.T) {
		out, err := ToMathML("bb sf x", false)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(out, "mathvariant=") != 1 {
			t.Fatalf("duplicate mathvariant attribute in %q", out)
		}
		var v any
		if err := xml.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("invalid XML %q: %v", out, err)
		}
	})
}
