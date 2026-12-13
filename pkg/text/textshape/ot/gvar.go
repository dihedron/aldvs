package ot

import (
	"encoding/binary"
)

// Gvar represents a parsed gvar (Glyph Variations) table.
// It contains variation data for TrueType glyph outlines.
type Gvar struct {
	data                []byte
	glyphVarDataOffsets []uint32 // Offset for each glyph's variation data
	axisCount           int
	sharedTupleCount    int
	glyphCount          int
	sharedTuplesOffset  uint32
	glyphVarDataOffset  uint32
	flags               uint16
}

// ParseGvar parses a gvar table.
func ParseGvar(data []byte) (*Gvar, error) {
	if len(data) < 20 {
		return nil, ErrInvalidTable
	}

	version := binary.BigEndian.Uint16(data[0:])
	if version != 1 {
		return nil, ErrInvalidFormat
	}

	g := &Gvar{
		data:               data,
		axisCount:          int(binary.BigEndian.Uint16(data[4:])),
		sharedTupleCount:   int(binary.BigEndian.Uint16(data[6:])),
		sharedTuplesOffset: binary.BigEndian.Uint32(data[8:]),
		glyphCount:         int(binary.BigEndian.Uint16(data[12:])),
		flags:              binary.BigEndian.Uint16(data[14:]),
		glyphVarDataOffset: binary.BigEndian.Uint32(data[16:]),
	}

	// Parse glyph variation data offsets
	longOffsets := (g.flags & 1) != 0
	offsetsStart := 20

	g.glyphVarDataOffsets = make([]uint32, g.glyphCount+1)

	if longOffsets {
		// 32-bit offsets
		if len(data) < offsetsStart+(g.glyphCount+1)*4 {
			return nil, ErrInvalidOffset
		}
		for i := 0; i <= g.glyphCount; i++ {
			g.glyphVarDataOffsets[i] = binary.BigEndian.Uint32(data[offsetsStart+i*4:])
		}
	} else {
		// 16-bit offsets (multiplied by 2)
		if len(data) < offsetsStart+(g.glyphCount+1)*2 {
			return nil, ErrInvalidOffset
		}
		for i := 0; i <= g.glyphCount; i++ {
			g.glyphVarDataOffsets[i] = uint32(binary.BigEndian.Uint16(data[offsetsStart+i*2:])) * 2
		}
	}

	return g, nil
}

// HasData returns true if the gvar table has valid data.
func (g *Gvar) HasData() bool {
	return g != nil && g.glyphCount > 0
}

// AxisCount returns the number of variation axes.
func (g *Gvar) AxisCount() int {
	return g.axisCount
}

// GlyphCount returns the number of glyphs with variation data.
func (g *Gvar) GlyphCount() int {
	return g.glyphCount
}

// GlyphDeltas represents the variation deltas for a single glyph.
type GlyphDeltas struct {
	// XDeltas and YDeltas contain the accumulated delta values for each point.
	// The length matches the number of points in the glyph (including phantom points).
	XDeltas []float64
	YDeltas []float64
}

// GlyphPoint represents a point for IUP interpolation.
type GlyphPoint struct {
	X, Y int16
}

// GetGlyphDeltas computes the delta values for a glyph at the given
// normalized coordinates (F2DOT14). numPoints includes the 4 phantom points.
func (g *Gvar) GetGlyphDeltas(glyphID GlyphID, normalizedCoords []int, numPoints int) *GlyphDeltas {
	return g.GetGlyphDeltasWithCoords(glyphID, normalizedCoords, numPoints, nil)
}

// GetGlyphDeltasWithCoords computes the delta values for a glyph at the given
// normalized coordinates by delegating to ApplyDeltasToPoints.
func (g *Gvar) GetGlyphDeltasWithCoords(glyphID GlyphID, normalizedCoords []int, numPoints int, origCoords []GlyphPoint) *GlyphDeltas {
	if g == nil || int(glyphID) >= g.glyphCount || numPoints <= 0 {
		return nil
	}
	if g.glyphVarDataBytes(glyphID) == nil {
		return nil
	}
	pts := make([]ContourPoint, numPoints)
	for i := 0; i < len(origCoords) && i < numPoints; i++ {
		pts[i] = ContourPoint{X: float32(origCoords[i].X), Y: float32(origCoords[i].Y)}
	}
	// Mark the final outline point and each of the 4 phantom points as contour
	// endpoints so IUP never interpolates across phantom points.
	if numPoints > 4 {
		pts[numPoints-5].IsEndPoint = true
	}
	for i := max(0, numPoints-4); i < numPoints; i++ {
		pts[i].IsEndPoint = true
	}
	if !g.ApplyDeltasToPoints(glyphID, normalizedCoords, pts) {
		return nil
	}
	deltas := &GlyphDeltas{
		XDeltas: make([]float64, numPoints),
		YDeltas: make([]float64, numPoints),
	}
	for i := 0; i < numPoints; i++ {
		var origX, origY float32
		if i < len(origCoords) {
			origX, origY = float32(origCoords[i].X), float32(origCoords[i].Y)
		}
		deltas.XDeltas[i] = float64(pts[i].X - origX)
		deltas.YDeltas[i] = float64(pts[i].Y - origY)
	}
	return deltas
}
