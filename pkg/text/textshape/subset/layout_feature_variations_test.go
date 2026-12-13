package subset

import (
	"encoding/binary"
	"testing"
)

// fvTable is a FeatureVariations table at offset 2 whose two records share one
// condition set and one FeatureTableSubstitution (DEP-06 aliasing).
func fvTable() []byte {
	b := make([]byte, 2+56)
	put16 := func(off, v int) { binary.BigEndian.PutUint16(b[2+off:], uint16(v)) }
	put32 := func(off, v int) { binary.BigEndian.PutUint32(b[2+off:], uint32(v)) }
	put16(0, 1) // version 1.0
	put32(4, 2) // two records
	for i := 0; i < 2; i++ {
		put32(8+8*i, 24)   // condition set
		put32(8+8*i+4, 38) // substitution table
	}
	put16(24, 1)      // one condition
	put32(26, 6)      // at cs+6
	put16(30, 1)      // format 1
	put16(32, 0)      // axis 0
	put16(34, 0x2000) // min 0.5
	put16(36, 0x4000) // max 1.0
	put16(38, 1)      // FTS version 1.0
	put16(42, 1)      // one substitution
	put16(44, 3)      // feature index 3
	put32(46, 12)     // feature at fts+12
	put16(52, 1)      // one lookup
	put16(54, 7)      // lookup 7
	return b
}

func TestParseFeatureVariationsShared(t *testing.T) {
	fv := parseFeatureVariations(fvTable(), 2)
	if fv.recordCount() != 2 {
		t.Fatalf("records = %d, want 2", fv.recordCount())
	}
	r0, r1 := fv.records[0], fv.records[1]
	c := r0.conditions[0]
	if !r0.hasConditionSet || !c.filterRangeValid || c.filterMin != 0x2000 || c.filterMax != 0x4000 {
		t.Fatalf("condition = %+v", c)
	}
	s := r0.substitutions[0]
	if !r0.hasFTS || s.featureIndex != 3 || len(s.feature.lookups) != 1 || s.feature.lookups[0] != 7 {
		t.Fatalf("substitution = %+v", s)
	}
	if r1.substitutions[0].feature != s.feature || &r1.conditions[0] != &r0.conditions[0] {
		t.Fatal("aliased tables were parsed twice")
	}
}

func TestParseFeatureVariationsMalformed(t *testing.T) {
	for name, mutate := range map[string]func([]byte) []byte{
		"truncated feature": func(b []byte) []byte { return b[:len(b)-1] },
		"huge record count": func(b []byte) []byte { binary.BigEndian.PutUint32(b[2+4:], 1<<30); return b },
		"condition set past end": func(b []byte) []byte {
			binary.BigEndian.PutUint16(b[2+24:], 0xFFFF)
			return b
		},
		"substitutions past end": func(b []byte) []byte {
			binary.BigEndian.PutUint16(b[2+42:], 0xFFFF)
			return b
		},
	} {
		if fv := parseFeatureVariations(mutate(fvTable()), 2); fv != nil {
			t.Errorf("%s: got %d records, want nil", name, fv.recordCount())
		}
	}
}
