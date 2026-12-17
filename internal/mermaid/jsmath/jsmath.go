// Package jsmath gives the results Chrome gives for JavaScript's Math
// functions where Go's differ in the last bit. Chrome's V8 rounds them
// correctly (the exact value, rounded to the nearest double), Go's do not
// always. Layouts that iterate on these values, such as venn.js's
// minimisation, need them to the bit to reach the same drawing.
//
// Each function computes its value in double-double arithmetic (about 100
// bits) and rounds it when the error bound shows the rounding; otherwise,
// rarely, it computes the value again with math/big. Correctly rounded
// values are also the same on every architecture.
package jsmath

import (
	"math"
	"math/big"
	"sync"
)

// Every product that a sum takes is converted with float64(...): the Go spec
// lets a compiler fuse x*y + z into one FMA (arm64 does), and an error-free
// transformation is then no longer exact.

// dd is a double-double, hi + lo with |lo| at most half an ulp of hi.
type dd struct{ hi, lo float64 }

func twoSum(a, b float64) dd {
	s := a + b
	bb := s - a
	return dd{s, (a - (s - bb)) + (b - bb)}
}

// fastTwoSum needs |a| >= |b|.
func fastTwoSum(a, b float64) dd {
	s := a + b
	return dd{s, b - (s - a)}
}

func twoProd(a, b float64) dd {
	p := float64(a * b) // a conversion: arm64 must not fuse it into an FMA
	return dd{p, math.FMA(a, b, -p)}
}

func add(a, b dd) dd {
	s := twoSum(a.hi, b.hi)
	t := twoSum(a.lo, b.lo)
	s = fastTwoSum(s.hi, s.lo+t.hi)
	return fastTwoSum(s.hi, s.lo+t.lo)
}

func neg(a dd) dd { return dd{-a.hi, -a.lo} }

func sub(a, b dd) dd { return add(a, neg(b)) }

func mul(a, b dd) dd {
	p := twoProd(a.hi, b.hi)
	return fastTwoSum(p.hi, p.lo+(float64(a.hi*b.lo)+float64(a.lo*b.hi)))
}

func mulF(a dd, b float64) dd {
	p := twoProd(a.hi, b)
	return fastTwoSum(p.hi, p.lo+float64(a.lo*b))
}

func div(a, b dd) dd {
	q1 := a.hi / b.hi
	r := sub(a, mulF(b, q1))
	q2 := r.hi / b.hi
	r = sub(r, mulF(b, q2))
	q3 := r.hi / b.hi
	return add(fastTwoSum(q1, q2), dd{q3, 0})
}

func sqrt(a dd) dd {
	s := math.Sqrt(a.hi)
	r := sub(a, twoProd(s, s))
	return fastTwoSum(s, r.hi/(2*s))
}

// round is v rounded to the nearest double, if v's error (below 2^-95 of
// v) cannot move it across a rounding boundary.
func round(v dd) (float64, bool) {
	e := float64(math.Abs(v.hi) * 0x1p-95)
	a, b := v.hi+(v.lo+e), v.hi+(v.lo-e)
	return a, a == b
}

func bits(b uint64) float64 { return math.Float64frombits(b) }

var (
	halfPi = dd{bits(0x3FF921FB54442D18), bits(0x3C91A62633145C07)}
	pi     = dd{bits(0x400921FB54442D18), bits(0x3CA1A62633145C07)}
	// pi/2 in four parts, the first three of 33 bits, so that n times
	// each, for n below 2^20, is exact.
	pio2 = [4]float64{bits(0x3FF921FB54400000), bits(0x3DD0B4611A600000), bits(0x3BA3198A2E000000), bits(0x397B839A252049C1)}
)

// The series' coefficients and atan(k/64), computed once with math/big.
var (
	tables   sync.Once
	sinCoef  [15]dd // (-1)^k/(2k+1)!, k = 0..14
	cosCoef  [16]dd // (-1)^k/(2k)!, k = 0..15
	atanCoef [10]dd // (-1)^k/(2k+1), k = 0..9
	atanTab  [65]dd // atan(k/64)
)

func toDD(f *big.Float) dd {
	hi, _ := f.Float64()
	lo, _ := new(big.Float).SetPrec(f.Prec()).Sub(f, big.NewFloat(hi)).Float64()
	return dd{hi, lo}
}

func initTables() {
	const prec = 200
	fact := new(big.Float).SetPrec(prec).SetInt64(1)
	for n := 1; n <= 30; n++ {
		fact.Mul(fact, big.NewFloat(float64(n)))
		c := new(big.Float).SetPrec(prec).Quo(big.NewFloat(1), fact)
		if (n/2)%2 == 1 {
			c.Neg(c)
		}
		if n%2 == 1 && n/2 < len(sinCoef) {
			sinCoef[n/2] = toDD(c)
		} else if n%2 == 0 {
			cosCoef[n/2] = toDD(c)
		}
	}
	sinCoef[0], cosCoef[0] = dd{1, 0}, dd{1, 0}
	for k := range atanCoef {
		c := new(big.Float).SetPrec(prec).Quo(big.NewFloat(1), big.NewFloat(float64(2*k+1)))
		if k%2 == 1 {
			c.Neg(c)
		}
		atanCoef[k] = toDD(c)
	}
	for k := range atanTab {
		atanTab[k] = toDD(bigAtan(new(big.Float).SetPrec(prec).SetFloat64(float64(k)/64), prec))
	}
}

// horner is c[0] + z*(c[1] + z*(c[2] + ...)).
func horner(c []dd, z dd) dd {
	r := c[len(c)-1]
	for i := len(c) - 2; i >= 0; i-- {
		r = add(c[i], mul(r, z))
	}
	return r
}

// atanDD is atan(q) for q > 0.
func atanDD(q dd) dd {
	inv := q.hi > 1
	if inv {
		q = div(dd{1, 0}, q)
	}
	k := math.Round(q.hi * 64)
	c := k / 64
	t := div(add(q, dd{-c, 0}), add(dd{1, 0}, mulF(q, c)))
	a := add(atanTab[int(k)], mul(t, horner(atanCoef[:], mul(t, t))))
	if inv {
		return sub(halfPi, a)
	}
	return a
}

// Acos is Math.acos.
func Acos(x float64) float64 {
	ax := math.Abs(x)
	switch {
	case math.IsNaN(x) || ax > 1:
		return math.NaN()
	case x == 1:
		return 0
	case x == -1:
		return pi.hi
	case ax < 0x1p-60: // pi/2 - x rounds to pi/2
		return halfPi.hi
	}
	tables.Do(initTables)
	s := sqrt(mul(twoSum(1, -x), twoSum(1, x)))
	a := atanDD(div(s, dd{ax, 0}))
	if x < 0 {
		a = sub(pi, a)
	}
	if r, ok := round(a); ok {
		return r
	}
	return slow(func(prec uint) *big.Float { return bigAcos(x, prec) }, 0)
}

// Atan2 is Math.atan2.
func Atan2(y, x float64) float64 {
	switch {
	case math.IsNaN(x) || math.IsNaN(y):
		return math.NaN()
	case y == 0:
		if math.Signbit(x) {
			return math.Copysign(pi.hi, y)
		}
		return y
	case x == 0:
		return math.Copysign(halfPi.hi, y)
	case math.IsInf(x, 0):
		switch {
		case math.IsInf(y, 0) && x > 0:
			return math.Copysign(pi.hi/4, y)
		case math.IsInf(y, 0):
			return math.Copysign(3*pi.hi/4, y)
		case x > 0:
			return math.Copysign(0, y)
		}
		return math.Copysign(pi.hi, y)
	case math.IsInf(y, 0):
		return math.Copysign(halfPi.hi, y)
	}
	ax, ay := math.Abs(x), math.Abs(y)
	_, ex := math.Frexp(ax)
	_, ey := math.Frexp(ay)
	switch {
	case ey-ex > 60: // atan2 is pi/2 less or more than half an ulp
		return math.Copysign(halfPi.hi, y)
	case ey-ex < -60 && x < 0:
		return math.Copysign(pi.hi, y)
	}
	if ex > -960 && ey > -960 && ex < 960 && ey < 960 && ey-ex > -900 {
		tables.Do(initTables)
		qh := ay / ax
		q := fastTwoSum(qh, math.FMA(-qh, ax, ay)/ax)
		a := atanDD(q)
		if x < 0 {
			a = sub(pi, a)
		}
		if r, ok := round(a); ok {
			return math.Copysign(r, y)
		}
	}
	return math.Copysign(slow(func(prec uint) *big.Float { return bigAtan2(ay, x, prec) }, 0), y)
}

// Sin is Math.sin.
func Sin(x float64) float64 { return sinCos(x, true) }

// Cos is Math.cos.
func Cos(x float64) float64 { return sinCos(x, false) }

func sinCos(x float64, sin bool) float64 {
	ax := math.Abs(x)
	switch {
	case math.IsNaN(x) || math.IsInf(x, 0):
		return math.NaN()
	case ax < 0x1p-27: // x - x^3/6 rounds to x, 1 - x^2/2 to 1
		if sin {
			return x
		}
		return 1
	}
	if ax < 0x1p19*math.Pi/2 {
		tables.Do(initTables)
		n := math.Round(ax * (2 / math.Pi))
		r := twoSum(ax-float64(n*pio2[0]), float64(-n*pio2[1]))
		r = add(r, dd{float64(-n * pio2[2]), 0})
		r = sub(r, twoProd(n, pio2[3]))
		if math.Abs(r.hi) > 0x1p-30 { // else the reduction cancelled too much
			z := mul(r, r)
			s, c := mul(r, horner(sinCoef[:], z)), horner(cosCoef[:], z)
			q := int(n) & 3
			if !sin {
				q++
			}
			v := [4]dd{s, c, neg(s), neg(c)}[q&3]
			if sin && x < 0 {
				v = neg(v)
			}
			if res, ok := round(v); ok {
				return res
			}
		}
	}
	_, e := math.Frexp(ax)
	return slow(func(prec uint) *big.Float { return bigSinCos(x, sin, prec) }, max(0, e))
}

// slow is f at a precision that settles the rounding; extra adds bits
// that an argument reduction cancels.
func slow(f func(prec uint) *big.Float, extra int) float64 {
	r, _ := f(uint(320 + extra)).Float64()
	return r
}

func bigF(prec uint, v float64) *big.Float { return new(big.Float).SetPrec(prec).SetFloat64(v) }

// bigAtan is atan(x): halved until small, then its series.
func bigAtan(x *big.Float, prec uint) *big.Float {
	x = new(big.Float).SetPrec(prec + 20).Set(x)
	one := bigF(prec+20, 1)
	halvings := 0
	small := bigF(prec, 1.0/64)
	for new(big.Float).Abs(x).Cmp(small) > 0 {
		s := new(big.Float).SetPrec(prec+20).Mul(x, x)
		s.Add(s, one).Sqrt(s).Add(s, one)
		x.Quo(x, s)
		halvings++
	}
	sum := new(big.Float).SetPrec(prec + 20).Set(x)
	term := new(big.Float).SetPrec(prec + 20).Set(x)
	x2 := new(big.Float).SetPrec(prec+20).Mul(x, x)
	eps := new(big.Float).SetMantExp(big.NewFloat(1), -int(prec)-20)
	for n := int64(1); ; n++ {
		term.Mul(term, x2).Neg(term)
		t := new(big.Float).SetPrec(prec+20).Quo(term, bigF(prec, float64(2*n+1)))
		sum.Add(sum, t)
		if new(big.Float).Abs(t).Cmp(eps) < 0 {
			break
		}
	}
	return sum.SetMantExp(sum, halvings)
}

func bigPi(prec uint) *big.Float {
	a := bigAtan(new(big.Float).SetPrec(prec).Quo(bigF(prec, 1), bigF(prec, 5)), prec)
	b := bigAtan(new(big.Float).SetPrec(prec).Quo(bigF(prec, 1), bigF(prec, 239)), prec)
	a.Mul(a, bigF(prec, 16))
	b.Mul(b, bigF(prec, 4))
	return a.Sub(a, b)
}

// bigAtan2 is atan2(ay, x) for ay > 0.
func bigAtan2(ay, x float64, prec uint) *big.Float {
	a := bigAtan(new(big.Float).SetPrec(prec).Quo(bigF(prec, ay), bigF(prec, math.Abs(x))), prec)
	if x < 0 {
		a.Sub(bigPi(prec), a)
	}
	return a
}

func bigAcos(x float64, prec uint) *big.Float {
	bx := bigF(prec, x)
	s := new(big.Float).SetPrec(prec).Mul(bx, bx)
	s.Sub(bigF(prec, 1), s).Sqrt(s)
	return bigAtan2Big(s, x, prec)
}

// bigAtan2Big is atan2(s, x) for s > 0 and x != 0.
func bigAtan2Big(s *big.Float, x float64, prec uint) *big.Float {
	a := bigAtan(new(big.Float).SetPrec(prec).Quo(s, bigF(prec, math.Abs(x))), prec)
	if x < 0 {
		a.Sub(bigPi(prec), a)
	}
	return a
}

func bigSinCos(x float64, sin bool, prec uint) *big.Float {
	twoPi := bigPi(prec + 20)
	twoPi.SetMantExp(twoPi, 1)
	bx := bigF(prec+20, x)
	q := new(big.Float).SetPrec(prec+20).Quo(bx, twoPi)
	qi, _ := q.Int(nil)
	r := new(big.Float).SetPrec(prec + 20).SetInt(qi)
	r.Mul(r, twoPi)
	r.Sub(bx, r)
	r2 := new(big.Float).SetPrec(prec+20).Mul(r, r)
	sum := bigF(prec+20, 1)
	term := bigF(prec+20, 1)
	n := int64(0)
	if sin {
		sum.Set(r)
		term.Set(r)
		n = 1
	}
	eps := new(big.Float).SetMantExp(big.NewFloat(1), -int(prec)-20)
	for {
		term.Mul(term, r2).Neg(term)
		term.Quo(term, bigF(prec, float64((n+1)*(n+2))))
		n += 2
		sum.Add(sum, term)
		if new(big.Float).Abs(term).Cmp(eps) < 0 && n > 4 {
			break
		}
	}
	return sum
}
