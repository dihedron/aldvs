package venn

// A port of @upsetjs/venn.js 2.0.0 (MIT, Copyright (c) 2013 Ben Frederickson,
// 2021 Samuel Gratzl; internal/mermaid/LICENSES/venn.js.txt), with the
// fmin 0.0.4 it bundles (BSD-3-Clause, Copyright 2016 Ben Frederickson;
// internal/mermaid/LICENSES/fmin.txt) for the minimisers: circle placement by a greedy
// start (or constrained MDS) and Nelder-Mead minimisation of the overlap
// error, normalisation, scaling, text centres and intersection paths. It
// follows the JavaScript step by step, its object key order and stable
// sorts included, so that it gives the same drawing.

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/dihedron/aldvs/internal/mermaid/jsmath"
)

const small = 1e-10

// area is a set or an intersection of sets: its size, its label.
type area struct {
	sets   []string
	size   float64
	weight float64 // 1 unless set
	label  string
}

type circle struct {
	x, y, radius, size float64
	setid              string
	parent             *circle
}

type point struct{ x, y float64 }

// object is a JavaScript object of circles by set id: Object.keys gives
// the integer-like keys first, ascending, then the others in insertion
// order.
type object struct {
	keys []string
	m    map[string]*circle
}

func newObject() *object { return &object{m: map[string]*circle{}} }

func (o *object) set(k string, c *circle) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = c
}

func (o *object) get(k string) *circle { return o.m[k] }

func (o *object) order() []string { return jsKeyOrder(o.keys) }

// jsKeyOrder is the order of Object.keys for keys inserted in this order.
func jsKeyOrder(keys []string) []string {
	var ints, rest []string
	for _, k := range keys {
		if isIndex(k) {
			ints = append(ints, k)
		} else {
			rest = append(rest, k)
		}
	}
	if len(ints) == 0 {
		return keys
	}
	slices.SortStableFunc(ints, func(a, b string) int {
		x, _ := strconv.ParseUint(a, 10, 64)
		y, _ := strconv.ParseUint(b, 10, 64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	})
	return append(ints, rest...)
}

// isIndex tells an array index key: a canonical number below 2^32 - 1.
func isIndex(k string) bool {
	if k == "" || len(k) > 10 || k != "0" && k[0] == '0' {
		return false
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 1<<32-1
}

// jsCompare compares strings as JavaScript does, by UTF-16 code units.
func jsCompare(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	return slices.Compare(ua, ub)
}

// errBisect is bisect's throw.
var errBisect = errors.New("initial bisect points must have opposite signs")

// errMissing is greedyLayout's throw.
var errMissing = errors.New("missing pairwise overlap information")

func distance(a, b point) float64 {
	return math.Sqrt(float64((a.x-b.x)*(a.x-b.x)) + float64((a.y-b.y)*(a.y-b.y)))
}

func (c *circle) pt() point { return point{c.x, c.y} }

// arc is a stretch of a circle bounding an intersection.
type arc struct {
	circle       *circle
	width        float64
	p1, p2       point
	large, sweep bool
}

type ipoint struct {
	point
	parent [2]int
	angle  float64
}

// intersectionArea is the area of the circles' intersection, and its arcs.
func intersectionArea(circles []*circle) (float64, []arc) {
	var all []*ipoint
	for i := range circles {
		for j := i + 1; j < len(circles); j++ {
			for _, p := range circleCircleIntersection(circles[i].pt(), circles[i].radius, circles[j].pt(), circles[j].radius) {
				all = append(all, &ipoint{point: p, parent: [2]int{i, j}})
			}
		}
	}
	var inner []*ipoint
	for _, p := range all {
		if containedInCircles(p.point, circles) {
			inner = append(inner, p)
		}
	}
	arcArea, polygonArea := 0.0, 0.0
	var arcs []arc
	if len(inner) > 1 {
		var center point
		for _, p := range inner {
			center.x += p.x
			center.y += p.y
		}
		center.x /= float64(len(inner))
		center.y /= float64(len(inner))
		for _, p := range inner {
			p.angle = jsmath.Atan2(p.x-center.x, p.y-center.y)
		}
		slices.SortStableFunc(inner, func(a, b *ipoint) int { return jsCmp(b.angle - a.angle) })
		p2 := inner[len(inner)-1]
		for _, p1 := range inner {
			polygonArea += float64((p2.x + p1.x) * (p1.y - p2.y))
			mid := point{(p1.x + p2.x) / 2, (p1.y + p2.y) / 2}
			var best *arc
			for _, ci := range p1.parent {
				if ci != p2.parent[0] && ci != p2.parent[1] {
					continue
				}
				c := circles[ci]
				a1 := jsmath.Atan2(p1.x-c.x, p1.y-c.y)
				a2 := jsmath.Atan2(p2.x-c.x, p2.y-c.y)
				diff := a2 - a1
				if diff < 0 {
					diff += 2 * math.Pi
				}
				a := a2 - diff/2
				width := distance(mid, point{c.x + float64(c.radius*jsmath.Sin(a)), c.y + float64(c.radius*jsmath.Cos(a))})
				if width > c.radius*2 {
					width = c.radius * 2
				}
				if best == nil || best.width > width {
					best = &arc{circle: c, width: width, p1: p1.point, p2: p2.point, large: width > c.radius, sweep: true}
				}
			}
			if best != nil {
				arcs = append(arcs, *best)
				arcArea += circleArea(best.circle.radius, best.width)
				p2 = p1
			}
		}
	} else {
		smallest := circles[0]
		for _, c := range circles[1:] {
			if c.radius < smallest.radius {
				smallest = c
			}
		}
		disjoint := false
		for _, c := range circles {
			if distance(c.pt(), smallest.pt()) > math.Abs(smallest.radius-c.radius) {
				disjoint = true
				break
			}
		}
		if !disjoint {
			arcArea = smallest.radius * smallest.radius * math.Pi
			arcs = append(arcs, arc{circle: smallest, p1: point{smallest.x, smallest.y + smallest.radius},
				p2: point{smallest.x - small, smallest.y + smallest.radius}, width: smallest.radius * 2, large: true, sweep: true})
		}
	}
	return arcArea + polygonArea/2, arcs
}

// jsCmp is a comparator's number as Array.prototype.sort reads it: NaN is 0.
func jsCmp(d float64) int {
	switch {
	case d < 0:
		return -1
	case d > 0:
		return 1
	}
	return 0
}

func containedInCircles(p point, circles []*circle) bool {
	for _, c := range circles {
		if !(distance(p, c.pt()) < c.radius+small) {
			return false
		}
	}
	return true
}

func circleArea(r, width float64) float64 {
	return float64(r*r*jsmath.Acos(1-width/r)) - float64((r-width)*math.Sqrt(width*(2*r-width)))
}

func circleOverlap(r1, r2, d float64) float64 {
	if d >= r1+r2 {
		return 0
	}
	if d <= math.Abs(r1-r2) {
		return math.Pi * math.Min(r1, r2) * math.Min(r1, r2)
	}
	w1 := r1 - (float64(d*d)-float64(r2*r2)+float64(r1*r1))/(2*d)
	w2 := r2 - (float64(d*d)-float64(r1*r1)+float64(r2*r2))/(2*d)
	return circleArea(r1, w1) + circleArea(r2, w2)
}

func circleCircleIntersection(p1 point, r1 float64, p2 point, r2 float64) []point {
	d := distance(p1, p2)
	if d >= r1+r2 || d <= math.Abs(r1-r2) {
		return nil
	}
	a := (float64(r1*r1) - float64(r2*r2) + float64(d*d)) / (2 * d)
	h := math.Sqrt(float64(r1*r1) - float64(a*a))
	x0 := p1.x + float64(a*(p2.x-p1.x)/d)
	y0 := p1.y + float64(a*(p2.y-p1.y)/d)
	rx := float64(-(p2.y - p1.y) * (h / d))
	ry := float64(-(p2.x - p1.x) * (h / d))
	return []point{{x0 + rx, y0 - ry}, {x0 - rx, y0 + ry}}
}

// bisect finds a zero of f between a and b, where f has opposite signs.
func bisect(f func(float64) float64, a, b float64) (float64, error) {
	fA, fB := f(a), f(b)
	delta := b - a
	if fA*fB > 0 {
		return 0, errBisect
	}
	if fA == 0 {
		return a, nil
	}
	if fB == 0 {
		return b, nil
	}
	for range 100 {
		delta /= 2
		mid := a + delta
		fMid := f(mid)
		if fMid*fA >= 0 {
			a = mid
		}
		if math.Abs(delta) < 1e-10 || fMid == 0 {
			return mid, nil
		}
	}
	return a + delta, nil
}

func dot(a, b []float64) float64 {
	r := 0.0
	for i := range a {
		r += float64(a[i] * b[i])
	}
	return r
}

func norm2(a []float64) float64 { return math.Sqrt(dot(a, a)) }

func scaleVec(ret, v []float64, c float64) {
	for i := range v {
		ret[i] = v[i] * c
	}
}

func weightedSum(ret []float64, w1 float64, v1 []float64, w2 float64, v2 []float64) {
	for j := range ret {
		ret[j] = float64(w1*v1[j]) + float64(w2*v2[j])
	}
}

// nmPoint is a vertex of the simplex.
type nmPoint struct {
	x  []float64
	fx float64
}

// nelderMead minimises f by the downhill simplex method; minErrorDelta
// also bounds the tolerance when given (venn.js reads it for both).
func nelderMead(f func([]float64) float64, x0 []float64, maxIterations int, minErrorDelta, minTolerance float64) ([]float64, float64) {
	const nonZeroDelta, zeroDelta, rho, chi, psi, sigma = 1.05, 0.001, 1.0, 2.0, -0.5, 0.5
	n := len(x0)
	simplex := make([]*nmPoint, n+1)
	simplex[0] = &nmPoint{x: x0, fx: f(x0)}
	for i := range n {
		p := slices.Clone(x0)
		if p[i] != 0 && !math.IsNaN(p[i]) {
			p[i] *= nonZeroDelta
		} else {
			p[i] = zeroDelta
		}
		simplex[i+1] = &nmPoint{x: p, fx: f(p)}
	}
	update := func(v *nmPoint) {
		copy(simplex[n].x, v.x)
		simplex[n].fx = v.fx
	}
	order := func(a, b *nmPoint) int { return jsCmp(a.fx - b.fx) }
	centroid := &nmPoint{x: slices.Clone(x0)}
	reflected := &nmPoint{x: slices.Clone(x0)}
	contracted := &nmPoint{x: slices.Clone(x0)}
	expanded := &nmPoint{x: slices.Clone(x0)}
	for range maxIterations {
		slices.SortStableFunc(simplex, order)
		maxDiff := 0.0
		for i := range n {
			maxDiff = math.Max(maxDiff, math.Abs(simplex[0].x[i]-simplex[1].x[i]))
		}
		if math.Abs(simplex[0].fx-simplex[n].fx) < minErrorDelta && maxDiff < minTolerance {
			break
		}
		for i := range n {
			centroid.x[i] = 0
			for j := range n {
				centroid.x[i] += simplex[j].x[i]
			}
			centroid.x[i] /= float64(n)
		}
		worst := simplex[n]
		weightedSum(reflected.x, 1+rho, centroid.x, -rho, worst.x)
		reflected.fx = f(reflected.x)
		switch {
		case reflected.fx < simplex[0].fx:
			weightedSum(expanded.x, 1+chi, centroid.x, -chi, worst.x)
			expanded.fx = f(expanded.x)
			if expanded.fx < reflected.fx {
				update(expanded)
			} else {
				update(reflected)
			}
		case reflected.fx >= simplex[n-1].fx:
			reduce := false
			if reflected.fx > worst.fx {
				weightedSum(contracted.x, 1+psi, centroid.x, -psi, worst.x)
				contracted.fx = f(contracted.x)
				if contracted.fx < worst.fx {
					update(contracted)
				} else {
					reduce = true
				}
			} else {
				weightedSum(contracted.x, 1-psi*rho, centroid.x, psi*rho, worst.x)
				contracted.fx = f(contracted.x)
				if contracted.fx < reflected.fx {
					update(contracted)
				} else {
					reduce = true
				}
			}
			if reduce {
				for i := 1; i < len(simplex); i++ {
					weightedSum(simplex[i].x, 1-sigma, simplex[0].x, sigma, simplex[i].x)
					simplex[i].fx = f(simplex[i].x)
				}
			}
		default:
			update(reflected)
		}
	}
	slices.SortStableFunc(simplex, order)
	return simplex[0].x, simplex[0].fx
}

// cgState is a point of the conjugate gradient search.
type cgState struct {
	x, fxprime []float64
	fx         float64
}

type gradFunc func(x, fxprime []float64) float64

// wolfeLineSearch searches along pk for a step meeting the Wolfe
// conditions (Nocedal and Wright, p. 59-60); 0 when there is none.
func wolfeLineSearch(f gradFunc, pk []float64, current, next *cgState, a float64) float64 {
	const c1, c2 = 1e-6, 0.1
	phi0 := current.fx
	phiPrime0 := dot(current.fxprime, pk)
	phi, phiOld := phi0, phi0
	a0 := 0.0
	if a == 0 || math.IsNaN(a) {
		a = 1
	}
	zoom := func(lo, high, phiLo float64) float64 {
		for range 16 {
			a = (lo + high) / 2
			weightedSum(next.x, 1, current.x, a, pk)
			phi = f(next.x, next.fxprime)
			next.fx = phi
			phiPrime := dot(next.fxprime, pk)
			if phi > phi0+float64(c1*a*phiPrime0) || phi >= phiLo {
				high = a
			} else {
				if math.Abs(phiPrime) <= -c2*phiPrime0 {
					return a
				}
				if phiPrime*(high-lo) >= 0 {
					high = lo
				}
				lo = a
				phiLo = phi
			}
		}
		return 0
	}
	for iteration := range 10 {
		weightedSum(next.x, 1, current.x, a, pk)
		phi = f(next.x, next.fxprime)
		next.fx = phi
		phiPrime := dot(next.fxprime, pk)
		if phi > phi0+float64(c1*a*phiPrime0) || iteration > 0 && phi >= phiOld {
			return zoom(a0, a, phiOld)
		}
		if math.Abs(phiPrime) <= -c2*phiPrime0 {
			return a
		}
		if phiPrime >= 0 {
			return zoom(a, a0, phi)
		}
		phiOld = phi
		a0 = a
		a *= 2
	}
	return a
}

func conjugateGradient(f gradFunc, initial []float64, maxIterations int) *cgState {
	current := &cgState{x: slices.Clone(initial), fxprime: slices.Clone(initial)}
	next := &cgState{x: slices.Clone(initial), fxprime: slices.Clone(initial)}
	yk := slices.Clone(initial)
	a := 1.0
	current.fx = f(current.x, current.fxprime)
	pk := slices.Clone(current.fxprime)
	scaleVec(pk, current.fxprime, -1)
	for range maxIterations {
		a = wolfeLineSearch(f, pk, current, next, a)
		if a == 0 || math.IsNaN(a) {
			scaleVec(pk, current.fxprime, -1)
		} else {
			weightedSum(yk, 1, next.fxprime, -1, current.fxprime)
			deltaK := dot(current.fxprime, current.fxprime)
			betaK := jsMax(0, dot(yk, next.fxprime)/deltaK)
			weightedSum(pk, betaK, pk, -1, next.fxprime)
			current, next = next, current
		}
		if norm2(current.fxprime) <= 1e-5 {
			break
		}
	}
	return current
}

// jsMax is Math.max of two: NaN if either is.
func jsMax(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	return math.Max(a, b)
}

// rng is the constrained MDS start's Math.random, seeded: the drawing is the
// same every time.
// shortcut: mermaid.js draws 4 or more sets from random starts, so such a
// drawing differs from its; a fixed seed keeps ours reproducible.
type rng struct{ s uint32 }

func (r *rng) next() float64 { // mulberry32
	r.s += 0x6D2B79F5
	t := r.s
	t = (t ^ t>>15) * (t | 1)
	t ^= t + (t^t>>7)*(t|61)
	return float64(t^t>>14) / 4294967296
}

func distanceFromIntersectArea(r1, r2, overlap float64) (float64, error) {
	if math.Min(r1, r2)*math.Min(r1, r2)*math.Pi <= overlap+small {
		return math.Abs(r1 - r2), nil
	}
	return bisect(func(d float64) float64 { return circleOverlap(r1, r2, d) - overlap }, 0, r1+r2)
}

func key(sets []string) string { return strings.Join(sets, ";") }

// addMissingAreas adds the pairs of sets the data leaves out, as disjoint.
func addMissingAreas(areas []area) []area {
	r := slices.Clone(areas)
	var ids []string
	pairs := map[string]bool{}
	for _, a := range r {
		switch len(a.sets) {
		case 1:
			ids = append(ids, a.sets[0])
		case 2:
			pairs[key(a.sets)] = true
			pairs[key([]string{a.sets[1], a.sets[0]})] = true
		}
	}
	slices.SortStableFunc(ids, jsCompare)
	for i, a := range ids {
		for _, b := range ids[i+1:] {
			if !pairs[key([]string{a, b})] {
				r = append(r, area{sets: []string{a, b}, weight: 1})
			}
		}
	}
	return r
}

func lossFunction(circles *object, overlaps []area) float64 {
	return loss(lossTerms(circles, overlaps))
}

// lossTerm is an intersection in the loss, its circles looked up once:
// the layouts move the circles, never swap them.
type lossTerm struct {
	circles      []*circle
	size, weight float64
}

func lossTerms(circles *object, overlaps []area) []lossTerm {
	var out []lossTerm
	for _, a := range overlaps {
		if len(a.sets) == 1 {
			continue
		}
		cs := make([]*circle, len(a.sets))
		for i, s := range a.sets {
			cs[i] = circles.get(s)
		}
		out = append(out, lossTerm{cs, a.size, a.weight})
	}
	return out
}

// loss is venn.js's lossFunction.
func loss(terms []lossTerm) float64 {
	out := 0.0
	for _, t := range terms {
		var overlap float64
		if len(t.circles) == 2 {
			l, r := t.circles[0], t.circles[1]
			overlap = circleOverlap(l.radius, r.radius, distance(l.pt(), r.pt()))
		} else {
			overlap, _ = intersectionArea(t.circles)
		}
		out += float64(t.weight * (overlap - t.size) * (overlap - t.size))
	}
	return out
}

// solve is venn.js's venn: an initial layout, then Nelder-Mead on the
// centres.
func solve(areas []area, seed uint32) (*object, error) {
	const maxIterations = 500
	areas = addMissingAreas(areas)
	circles, err := bestInitialLayout(areas, seed)
	if err != nil {
		return nil, err
	}
	setids := circles.order()
	initial := make([]float64, 0, 2*len(setids))
	for _, id := range setids {
		initial = append(initial, circles.get(id).x, circles.get(id).y)
	}
	current := newObject()
	for _, id := range setids {
		current.set(id, &circle{radius: circles.get(id).radius})
	}
	terms := lossTerms(current, areas)
	moving := make([]*circle, len(setids))
	for i, id := range setids {
		moving[i] = current.get(id)
	}
	x, _ := nelderMead(func(v []float64) float64 {
		for i, c := range moving {
			c.x, c.y = v[2*i], v[2*i+1]
		}
		return loss(terms)
	}, initial, maxIterations, 1e-6, 1e-5)
	for i, id := range setids {
		circles.get(id).x, circles.get(id).y = x[2*i], x[2*i+1]
	}
	return circles, nil
}

func bestInitialLayout(areas []area, seed uint32) (*object, error) {
	initial, err := greedyLayout(areas)
	if err != nil {
		return nil, err
	}
	if len(areas) >= 8 {
		constrained, err := constrainedMDSLayout(areas, seed)
		if err != nil {
			return nil, err
		}
		if lossFunction(constrained, areas)+1e-8 < lossFunction(initial, areas) {
			initial = constrained
		}
	}
	return initial, nil
}

func constrainedMDSLayout(areas []area, seed uint32) (*object, error) {
	const restarts, maxIterations = 10, 500
	var sets []area
	setids := map[string]int{}
	for _, a := range areas {
		if len(a.sets) == 1 {
			setids[a.sets[0]] = len(sets)
			sets = append(sets, a)
		}
	}
	n := len(sets)
	distances := make([][]float64, n)
	constraints := make([][]float64, n)
	for i := range n {
		distances[i] = make([]float64, n)
		constraints[i] = make([]float64, n)
	}
	for _, cur := range areas {
		if len(cur.sets) != 2 {
			continue
		}
		left, right := setids[cur.sets[0]], setids[cur.sets[1]]
		r1 := math.Sqrt(sets[left].size / math.Pi)
		r2 := math.Sqrt(sets[right].size / math.Pi)
		d, err := distanceFromIntersectArea(r1, r2, cur.size)
		if err != nil {
			return nil, err
		}
		distances[left][right], distances[right][left] = d, d
		c := 0.0
		if cur.size+1e-10 >= math.Min(sets[left].size, sets[right].size) {
			c = 1
		} else if cur.size <= 1e-10 {
			c = -1
		}
		constraints[left][right], constraints[right][left] = c, c
	}
	norms := make([]float64, n)
	for i, row := range distances {
		norms[i] = norm2(row)
	}
	norm := norm2(norms) / float64(n)
	for _, row := range distances {
		for j := range row {
			row[j] /= norm
		}
	}
	obj := func(x, fxprime []float64) float64 {
		for i := range fxprime {
			fxprime[i] = 0
		}
		loss := 0.0
		for i := range n {
			xi, yi := x[2*i], x[2*i+1]
			for j := i + 1; j < n; j++ {
				xj, yj := x[2*j], x[2*j+1]
				dij, constraint := distances[i][j], constraints[i][j]
				sq := float64((xj-xi)*(xj-xi)) + float64((yj-yi)*(yj-yi))
				d := math.Sqrt(sq)
				delta := sq - float64(dij*dij)
				if constraint > 0 && d <= dij || constraint < 0 && d >= dij {
					continue
				}
				loss += float64(2 * delta * delta)
				fxprime[2*i] += float64(4 * delta * (xi - xj))
				fxprime[2*i+1] += float64(4 * delta * (yi - yj))
				fxprime[2*j] += float64(4 * delta * (xj - xi))
				fxprime[2*j+1] += float64(4 * delta * (yj - yi))
			}
		}
		return loss
	}
	r := &rng{s: seed}
	var best *cgState
	for range restarts {
		initial := make([]float64, 2*n)
		for i := range initial {
			initial[i] = r.next()
		}
		cur := conjugateGradient(obj, initial, maxIterations)
		if best == nil || cur.fx < best.fx {
			best = cur
		}
	}
	circles := newObject()
	for i, s := range sets {
		circles.set(s.sets[0], &circle{x: best.x[2*i] * norm, y: best.x[2*i+1] * norm, radius: math.Sqrt(s.size / math.Pi)})
	}
	return circles, nil
}

type overlapEntry struct {
	set          string
	size, weight float64
}

func greedyLayout(areas []area) (*object, error) {
	circles := newObject()
	overlaps := map[string][]overlapEntry{}
	var overlapKeys []string
	for _, a := range areas {
		if len(a.sets) == 1 {
			s := a.sets[0]
			circles.set(s, &circle{x: 1e10, y: 1e10, size: a.size, radius: math.Sqrt(a.size / math.Pi)})
			if _, ok := overlaps[s]; !ok {
				overlapKeys = append(overlapKeys, s)
			}
			overlaps[s] = []overlapEntry{}
		}
	}
	var pairs []area
	for _, a := range areas {
		if len(a.sets) == 2 {
			pairs = append(pairs, a)
		}
	}
	for _, cur := range pairs {
		weight := cur.weight
		l, r := cur.sets[0], cur.sets[1]
		if cur.size+small >= math.Min(circles.get(l).size, circles.get(r).size) {
			weight = 0
		}
		overlaps[l] = append(overlaps[l], overlapEntry{r, cur.size, weight})
		overlaps[r] = append(overlaps[r], overlapEntry{l, cur.size, weight})
	}
	type ranked struct {
		set  string
		size float64
	}
	var most []ranked
	for _, s := range jsKeyOrder(overlapKeys) {
		size := 0.0
		for _, o := range overlaps[s] {
			size += float64(o.size * o.weight)
		}
		most = append(most, ranked{s, size})
	}
	slices.SortStableFunc(most, func(a, b ranked) int { return jsCmp(b.size - a.size) })
	terms := lossTerms(circles, pairs)
	positioned := map[string]bool{}
	place := func(p point, s string) {
		c := circles.get(s)
		c.x, c.y = p.x, p.y
		positioned[s] = true
	}
	if len(most) == 0 {
		return nil, errors.New("no sets to lay out")
	}
	place(point{0, 0}, most[0].set)
	for _, m := range most[1:] {
		var overlap []overlapEntry
		for _, o := range overlaps[m.set] {
			if positioned[o.set] {
				overlap = append(overlap, o)
			}
		}
		set := circles.get(m.set)
		slices.SortStableFunc(overlap, func(a, b overlapEntry) int { return jsCmp(b.size - a.size) })
		if len(overlap) == 0 {
			return nil, errMissing
		}
		var points []point
		for j, o := range overlap {
			p1 := circles.get(o.set)
			d1, err := distanceFromIntersectArea(set.radius, p1.radius, o.size)
			if err != nil {
				return nil, err
			}
			points = append(points, point{p1.x + d1, p1.y}, point{p1.x - d1, p1.y}, point{p1.x, p1.y + d1}, point{p1.x, p1.y - d1})
			for _, o2 := range overlap[j+1:] {
				p2 := circles.get(o2.set)
				d2, err := distanceFromIntersectArea(set.radius, p2.radius, o2.size)
				if err != nil {
					return nil, err
				}
				points = append(points, circleCircleIntersection(p1.pt(), d1, p2.pt(), d2)...)
			}
		}
		bestLoss := 1e50
		best := points[0]
		for _, p := range points {
			set.x, set.y = p.x, p.y
			if l := loss(terms); l < bestLoss {
				bestLoss, best = l, p
			}
		}
		place(best, m.set)
	}
	return circles, nil
}

// orientateCircles turns a cluster so that its second largest circle lies
// at orientation from the largest.
func orientateCircles(circles []*circle, orientation float64) {
	slices.SortStableFunc(circles, func(a, b *circle) int { return jsCmp(b.radius - a.radius) })
	if len(circles) > 0 {
		lx, ly := circles[0].x, circles[0].y
		for _, c := range circles {
			c.x -= lx
			c.y -= ly
		}
	}
	if len(circles) == 2 {
		if distance(circles[0].pt(), circles[1].pt()) < math.Abs(circles[1].radius-circles[0].radius) {
			circles[1].x = circles[0].x + circles[0].radius - circles[1].radius - 1e-10
			circles[1].y = circles[0].y
		}
	}
	if len(circles) > 1 {
		rotation := jsmath.Atan2(circles[1].x, circles[1].y) - orientation
		c, s := jsmath.Cos(rotation), jsmath.Sin(rotation)
		for _, ci := range circles {
			x, y := ci.x, ci.y
			ci.x = float64(c*x) - float64(s*y)
			ci.y = float64(s*x) + float64(c*y)
		}
	}
	if len(circles) > 2 {
		angle := jsmath.Atan2(circles[2].x, circles[2].y) - orientation
		for angle < 0 {
			angle += 2 * math.Pi
		}
		for angle > 2*math.Pi {
			angle -= 2 * math.Pi
		}
		if angle > math.Pi {
			slope := circles[1].y / (1e-10 + circles[1].x)
			for _, ci := range circles {
				d := (ci.x + float64(slope*ci.y)) / (1 + float64(slope*slope))
				ci.x = 2*d - ci.x
				ci.y = float64(2*d*slope) - ci.y
			}
		}
	}
}

func disjointCluster(circles []*circle) [][]*circle {
	for _, c := range circles {
		c.parent = c
	}
	var find func(c *circle) *circle
	find = func(c *circle) *circle {
		if c.parent != c {
			c.parent = find(c.parent)
		}
		return c.parent
	}
	for i := range circles {
		for j := i + 1; j < len(circles); j++ {
			if distance(circles[i].pt(), circles[j].pt())+1e-10 < circles[i].radius+circles[j].radius {
				find(circles[j]).parent = find(circles[i])
			}
		}
	}
	var order []string
	clusters := map[string][]*circle{}
	for _, c := range circles {
		id := find(c).parent.setid
		if _, ok := clusters[id]; !ok {
			order = append(order, id)
		}
		clusters[id] = append(clusters[id], c)
	}
	for _, c := range circles {
		c.parent = nil
	}
	out := make([][]*circle, len(order))
	for i, id := range order {
		out[i] = clusters[id]
	}
	return out
}

type bounds struct{ xMin, xMax, yMin, yMax float64 }

func boundingBox(circles []*circle) bounds {
	b := bounds{math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)}
	for _, c := range circles {
		b.xMax = jsMax(b.xMax, c.x+c.radius)
		b.xMin = jsMin(b.xMin, c.x-c.radius)
		b.yMax = jsMax(b.yMax, c.y+c.radius)
		b.yMin = jsMin(b.yMin, c.y-c.radius)
	}
	return b
}

func jsMin(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	return math.Min(a, b)
}

// fromObject is fromObjectNotation: the circles in key order, each told
// its set id.
func fromObject(o *object) []*circle {
	var out []*circle
	for _, k := range o.order() {
		c := o.get(k)
		c.setid = k
		out = append(out, c)
	}
	return out
}

func toObject(circles []*circle) *object {
	o := newObject()
	for _, c := range circles {
		o.set(c.setid, c)
	}
	return o
}

// normalizeSolution orientates each cluster of overlapping circles and
// sets the clusters side by side, the largest first.
func normalizeSolution(solution *object, orientation float64) *object {
	var circles []*circle
	for _, c := range fromObject(solution) {
		cc := *c
		circles = append(circles, &cc)
	}
	clusters := disjointCluster(circles)
	type cl struct {
		cs   []*circle
		size float64
		b    bounds
	}
	var cls []*cl
	for _, c := range clusters {
		orientateCircles(c, orientation)
		b := boundingBox(c)
		cls = append(cls, &cl{c, (b.xMax - b.xMin) * (b.yMax - b.yMin), b})
	}
	slices.SortStableFunc(cls, func(a, b *cl) int { return jsCmp(b.size - a.size) })
	circles = cls[0].cs
	ret := cls[0].b
	spacing := (ret.xMax - ret.xMin) / 50
	add := func(i int, right, bottom bool) {
		if i >= len(cls) {
			return
		}
		b := cls[i].b
		var xOff, yOff float64
		if right {
			xOff = ret.xMax - b.xMin + spacing
		} else {
			xOff = ret.xMax - b.xMax
			if c := (b.xMax-b.xMin)/2 - (ret.xMax-ret.xMin)/2; c < 0 {
				xOff += c
			}
		}
		if bottom {
			yOff = ret.yMax - b.yMin + spacing
		} else {
			yOff = ret.yMax - b.yMax
			if c := (b.yMax-b.yMin)/2 - (ret.yMax-ret.yMin)/2; c < 0 {
				yOff += c
			}
		}
		for _, c := range cls[i].cs {
			c.x += xOff
			c.y += yOff
			circles = append(circles, c)
		}
	}
	for i := 1; i < len(cls); i += 3 {
		add(i, true, false)
		add(i+1, false, true)
		add(i+2, true, true)
		ret = boundingBox(circles)
	}
	return toObject(circles)
}

// scaleSolution fits the circles in width x height less the padding,
// centred.
func scaleSolution(solution *object, width, height, padding float64) *object {
	circles := fromObject(solution)
	width -= 2 * padding
	height -= 2 * padding
	b := boundingBox(circles)
	if b.xMax == b.xMin || b.yMax == b.yMin {
		return solution
	}
	scaling := jsMin(height/(b.yMax-b.yMin), width/(b.xMax-b.xMin))
	xOff := (width - float64((b.xMax-b.xMin)*scaling)) / 2
	yOff := (height - float64((b.yMax-b.yMin)*scaling)) / 2
	out := make([]*circle, len(circles))
	for i, c := range circles {
		out[i] = &circle{radius: scaling * c.radius, x: padding + xOff + float64((c.x-b.xMin)*scaling),
			y: padding + yOff + float64((c.y-b.yMin)*scaling), setid: c.setid}
	}
	return toObject(out)
}

func circleMargin(cur point, interior, exterior []*circle) float64 {
	margin := interior[0].radius - distance(interior[0].pt(), cur)
	for _, c := range interior[1:] {
		if m := c.radius - distance(c.pt(), cur); m <= margin {
			margin = m
		}
	}
	for _, c := range exterior {
		if m := distance(c.pt(), cur) - c.radius; m <= margin {
			margin = m
		}
	}
	return margin
}

// computeTextCentre is the point of the interior circles, outside the
// exterior ones, farthest from their edges.
func computeTextCentre(interior, exterior []*circle) point {
	var points []point
	for _, c := range interior {
		points = append(points, point{c.x, c.y}, point{c.x + c.radius/2, c.y}, point{c.x - c.radius/2, c.y},
			point{c.x, c.y + c.radius/2}, point{c.x, c.y - c.radius/2})
	}
	initial := points[0]
	margin := circleMargin(points[0], interior, exterior)
	for _, p := range points[1:] {
		if m := circleMargin(p, interior, exterior); m >= margin {
			initial, margin = p, m
		}
	}
	sol, _ := nelderMead(func(p []float64) float64 { return -1 * circleMargin(point{p[0], p[1]}, interior, exterior) },
		[]float64{initial.x, initial.y}, 500, 1e-10, 1e-10)
	ret := point{sol[0], sol[1]}
	valid := true
	for _, c := range interior {
		if distance(ret, c.pt()) > c.radius {
			valid = false
			break
		}
	}
	for _, c := range exterior {
		if distance(ret, c.pt()) < c.radius {
			valid = false
			break
		}
	}
	if valid {
		return ret
	}
	if len(interior) == 1 {
		return interior[0].pt()
	}
	_, arcs := intersectionArea(interior)
	switch {
	case len(arcs) == 0:
		return point{0, -1000}
	case len(arcs) == 1:
		return arcs[0].circle.pt()
	case len(exterior) > 0:
		return computeTextCentre(interior, nil)
	}
	var c point
	for _, a := range arcs {
		c.x += a.p1.x
		c.y += a.p1.y
	}
	c.x /= float64(len(arcs))
	c.y /= float64(len(arcs))
	return c
}

// overlappingCircles lists, for each set, the sets whose circles hold it.
func overlappingCircles(circles *object) map[string][]string {
	ret := map[string][]string{}
	ids := circles.order()
	for _, id := range ids {
		ret[id] = nil
	}
	for i, ci := range ids {
		a := circles.get(ci)
		for _, cj := range ids[i+1:] {
			b := circles.get(cj)
			d := distance(a.pt(), b.pt())
			if d+b.radius <= a.radius+1e-10 {
				ret[cj] = append(ret[cj], ci)
			} else if d+a.radius <= b.radius+1e-10 {
				ret[ci] = append(ret[ci], cj)
			}
		}
	}
	return ret
}

// computeTextCentres places each area's text; the key is the sets joined
// by commas, as a JavaScript object keyed by the array.
func computeTextCentres(circles *object, areas []area) map[string]point {
	ret := map[string]point{}
	overlapped := overlappingCircles(circles)
	for _, a := range areas {
		in := map[string]bool{}
		exclude := map[string]bool{}
		for _, s := range a.sets {
			in[s] = true
			for _, o := range overlapped[s] {
				exclude[o] = true
			}
		}
		var interior, exterior []*circle
		for _, id := range circles.order() {
			if in[id] {
				interior = append(interior, circles.get(id))
			} else if !exclude[id] {
				exterior = append(exterior, circles.get(id))
			}
		}
		if len(interior) == 0 {
			continue
		}
		ret[strings.Join(a.sets, ",")] = computeTextCentre(interior, exterior)
	}
	return ret
}

// layout is venn.js's VennDiagram and layout: the circles scaled into
// width x height, and the text centres.
func layout(areas []area, width, height, padding float64, seed uint32) (*object, map[string]point, error) {
	solution, err := solve(areas, seed)
	if err != nil {
		return nil, nil, err
	}
	solution = normalizeSolution(solution, math.Pi/2)
	circles := scaleSolution(solution, width, height, padding)
	return circles, computeTextCentres(circles, areas), nil
}
