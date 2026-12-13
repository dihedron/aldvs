package inline

import (
	"strings"
	"testing"
	"time"
)

func TestAUD12TryQuoteLinearOnRepeatedMarkers(t *testing.T) {
	src := strings.Repeat("*", 200_000)
	start := time.Now()
	_, _ = New(nil, Options{}).Parse(src, nil)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("tryQuote took %v on 200KB of '*', expected linear time", elapsed)
	}
}
