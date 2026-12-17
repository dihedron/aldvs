// Package text measures and wraps text as a browser does: a CSS font-family
// list resolved against the fonts the caller registered, per-character
// fallback, HarfBuzz shaping (aldvs's pkg/text/textshape/ot, the shaper that
// draws the text), widths rounded up to 1/64 px.
package text

import (
	"encoding/binary"
	"fmt"
	"strings"
	"sync"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

// Fonts is a set of font families, by name, and the families tried after a
// style's own list (as a browser falls back to system fonts). Safe for
// concurrent use once set up.
type Fonts struct {
	families map[string]*family
	fallback []string

	mu     sync.Mutex
	faces  map[faceKey]*face
	widths map[widthKey]float64
	inks   map[widthKey][2]float64
}

type family struct {
	files []*file
}

// file is one font: its weight range (a variable font's wght axis, else one
// weight) and style.
type file struct {
	face       *ot.Face
	minW, maxW float64
	italic     bool
	variable   bool
}

// face is a file at a weight, ready to shape.
type face struct {
	shaper *ot.Shaper
	upem   float64
	// ascent, descent and x-height, in em.
	ascent, descent, xHeight float64
}

type faceKey struct {
	f      *file
	weight float64
}

type widthKey struct {
	s  string
	st Style
}

// NewFonts returns an empty set.
func NewFonts() *Fonts {
	return &Fonts{families: map[string]*family{}, faces: map[faceKey]*face{}, widths: map[widthKey]float64{}, inks: map[widthKey][2]float64{}}
}

// Add registers a font file's faces (a collection gives several) under a
// family name, as CSS @font-face does. Names match case-insensitively.
func (fs *Fonts) Add(name string, data []byte) error {
	n := 1
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		n = int(binary.BigEndian.Uint32(data[8:12]))
	}
	fam := fs.families[key(name)]
	if fam == nil {
		fam = &family{}
		fs.families[key(name)] = fam
	}
	for i := range n {
		f, err := ot.ParseFont(data, i)
		if err != nil {
			return fmt.Errorf("font %s: %w", name, err)
		}
		fc, err := ot.NewFace(f)
		if err != nil {
			return fmt.Errorf("font %s: %w", name, err)
		}
		// The shaper is made here so that a font it cannot read is refused
		// now, not when the first label is measured.
		if _, err := ot.NewShaperFromFace(fc); err != nil {
			return fmt.Errorf("font %s: %w", name, err)
		}
		w := float64(fc.WeightClass())
		fl := &file{face: fc, minW: w, maxW: w, italic: fc.IsItalic()}
		if ax, ok := fc.FindVariationAxis(wght); ok {
			fl.minW, fl.maxW, fl.variable = float64(ax.MinValue), float64(ax.MaxValue), true
		}
		fam.files = append(fam.files, fl)
	}
	return nil
}

var wght = ot.MakeTag('w', 'g', 'h', 't')

// Fallback sets the families tried, in order, for characters no family of a
// style's list has.
func (fs *Fonts) Fallback(names ...string) { fs.fallback = names }

func key(name string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(name), `"'`))
}

// families resolves a CSS font-family list, then the fallbacks, to the
// registered families.
func (fs *Fonts) resolve(list string) []*family {
	var out []*family
	for _, n := range append(strings.Split(list, ","), fs.fallback...) {
		if f := fs.families[key(n)]; f != nil {
			out = append(out, f)
		}
	}
	return out
}

// pick chooses a family's file for a weight and style, by CSS font matching:
// style first, then the weight nearest in CSS's order of preference.
func (fam *family) pick(weight float64, italic bool) *file {
	var cands []*file
	for _, f := range fam.files {
		if f.italic == italic {
			cands = append(cands, f)
		}
	}
	if len(cands) == 0 {
		cands = fam.files
	}
	var best *file
	bestD := 0.0
	for _, f := range cands {
		if d := weightDistance(weight, f.minW, f.maxW); best == nil || d < bestD {
			best, bestD = f, d
		}
	}
	return best
}

// weightDistance orders a file's weights for a desired one as CSS Fonts 4
// does: below 400 lighter ones first, above 500 heavier ones first, and in
// between up to 500 first.
func weightDistance(w, lo, hi float64) float64 {
	if w >= lo && w <= hi {
		return 0
	}
	near := lo
	if w > hi {
		near = hi
	}
	d := near - w
	switch {
	case w < 400:
		if d < 0 {
			return -d
		}
		return 1000 + d
	case w > 500:
		if d > 0 {
			return d
		}
		return 1000 - d
	default:
		if d > 0 && near <= 500 {
			return d
		}
		if d < 0 {
			return 500 - d
		}
		return 1000 + d
	}
}

// faceFor is a file at a weight, made once.
func (fs *Fonts) faceFor(f *file, weight float64) *face {
	if !f.variable {
		weight = f.minW
	}
	weight = max(f.minW, min(f.maxW, weight))
	k := faceKey{f, weight}
	if fc := fs.faces[k]; fc != nil {
		return fc
	}
	sh, _ := ot.NewShaperFromFace(f.face) // Add made one from this face: no error
	if f.variable {
		sh.SetVariation(wght, float32(weight))
	}
	upem := float64(f.face.Upem())
	ext := f.face.GetHExtents()
	fc := &face{shaper: sh, upem: upem, ascent: float64(ext.Ascender) / upem, descent: -float64(ext.Descender) / upem}
	if x := float64(f.face.XHeight()); x > 0 {
		fc.xHeight = x / upem
	}
	fs.faces[k] = fc
	return fc
}
