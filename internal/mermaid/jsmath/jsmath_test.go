package jsmath

import (
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// Values Chrome 159 gives where Go's math package is an ulp away.
func TestChrome(t *testing.T) {
	for _, c := range []struct {
		fn   string
		args []float64
		want float64
	}{
		{"Sin", []float64{358.6587278402462}, 0.49441816471927413},
		{"Sin", []float64{-1793.465967760675}, -0.374110499858963},
		{"Sin", []float64{2253.5744015148925}, -0.8686490293790807},
		{"Sin", []float64{-28.080923016228116}, -0.19220727482602218},
		{"Cos", []float64{477.8999989596074}, 0.929435759097787},
		{"Cos", []float64{-3.9640395961839667}, -0.6804300947913634},
		{"Cos", []float64{-1666.0083037217082}, 0.570076535754442},
		{"Cos", []float64{-0.008531606873132154}, 0.9999636060628364},
		{"Atan2", []float64{-4053.4396286651327, -0.00102278208369488}, -1.5707965791193859},
		{"Atan2", []float64{0.10964456140465408, -407.37306544816903}, 3.141323503348757},
		{"Atan2", []float64{-106.35463280873853, 0.006753802289464586}, -1.5707328241330754},
		{"Atan2", []float64{-0.0058771505987223315, 9.973283596167141e-05}, -1.5538283654187823},
		{"Acos", []float64{0.36043548583984375}, 1.2020616087620624},
		{"Acos", []float64{0.6549513936042786}, 0.8566780302772953},
		{"Acos", []float64{0.4421825408935547}, 1.112765749639516},
		{"Acos", []float64{-0.7783734798431396}, 2.4628671474177675},
	} {
		if got := call(c.fn, c.args); got != c.want {
			t.Errorf("%s%v = %v, want %v", c.fn, c.args, got, c.want)
		}
	}
}

func call(fn string, a []float64) float64 {
	switch fn {
	case "Sin":
		return Sin(a[0])
	case "Cos":
		return Cos(a[0])
	case "Acos":
		return Acos(a[0])
	}
	return Atan2(a[0], a[1])
}

func same(a, b float64) bool {
	return a == b && math.Signbit(a) == math.Signbit(b) || math.IsNaN(a) && math.IsNaN(b)
}

func TestSpecial(t *testing.T) {
	nan, inf, neg0 := math.NaN(), math.Inf(1), math.Copysign(0, -1)
	pi, pio2 := math.Pi, math.Pi/2
	for _, c := range []struct {
		got, want float64
	}{
		{Acos(nan), nan}, {Acos(1.5), nan}, {Acos(1), 0}, {Acos(-1), pi}, {Acos(0), pio2}, {Acos(1e-300), pio2},
		{Atan2(nan, 1), nan}, {Atan2(1, nan), nan}, {Atan2(0, 1), 0}, {Atan2(neg0, 1), neg0}, {Atan2(0, -1), pi},
		{Atan2(neg0, neg0), -pi}, {Atan2(1, 0), pio2}, {Atan2(-1, neg0), -pio2},
		{Atan2(inf, inf), pi / 4}, {Atan2(-inf, -inf), -3 * pi / 4}, {Atan2(1, inf), 0}, {Atan2(-1, inf), neg0},
		{Atan2(1, -inf), pi}, {Atan2(-inf, 2), -pio2}, {Atan2(1e300, 1e-300), pio2}, {Atan2(-1e-300, -1e300), -pi},
		{Sin(nan), nan}, {Sin(inf), nan}, {Cos(-inf), nan}, {Sin(neg0), neg0}, {Sin(1e-10), 1e-10}, {Cos(1e-10), 1},
		{Sin(pi), 1.2246467991473532e-16}, {Cos(pio2), 6.123233995736766e-17},
		{Sin(1e300), -0.8178819121159085}, {Cos(1e22), 0.523214785395139},
	} {
		if !same(c.got, c.want) {
			t.Errorf("got %v, want %v", c.got, c.want)
		}
	}
}

// The fast path agrees with the math/big reference, rounded.
func TestAgainstBig(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	n := 3000
	if testing.Short() {
		n = 300
	}
	for range n {
		a := r.Float64()*2 - 1
		y := (r.Float64() - 0.5) * math.Pow(2, r.Float64()*80-40)
		x := (r.Float64() - 0.5) * math.Pow(2, r.Float64()*80-40)
		s := (r.Float64() - 0.5) * math.Pow(2, r.Float64()*40-20)
		check(t, "Acos", Acos(a), slow(func(p uint) *big.Float { return bigAcos(a, p) }, 0), a)
		check(t, "Atan2", Atan2(y, x), math.Copysign(slow(func(p uint) *big.Float { return bigAtan2(math.Abs(y), x, p) }, 0), y), y, x)
		_, e := math.Frexp(s)
		check(t, "Sin", Sin(s), slow(func(p uint) *big.Float { return bigSinCos(s, true, p) }, max(0, e)), s)
		check(t, "Cos", Cos(s), slow(func(p uint) *big.Float { return bigSinCos(s, false, p) }, max(0, e)), s)
	}
}

func check(t *testing.T, fn string, got, want float64, args ...float64) {
	t.Helper()
	if got != want {
		t.Fatalf("%s%v = %v, the reference %v", fn, args, got, want)
	}
}

// The double-double path is used, and settles almost all roundings.
func TestRound(t *testing.T) {
	if _, ok := round(dd{1, 0x1p-53}); ok {
		t.Error("a tie decided")
	}
	if v, ok := round(dd{1, 0x1p-60}); !ok || v != 1 {
		t.Errorf("1+2^-60: %v %v", v, ok)
	}
}

func FuzzAtan2(f *testing.F) {
	f.Add(1.0, 2.0)
	f.Add(-3e-300, 7e10)
	f.Fuzz(func(t *testing.T, y, x float64) {
		got := Atan2(y, x)
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) || x == 0 || y == 0 {
			return
		}
		want := math.Copysign(slow(func(p uint) *big.Float { return bigAtan2(math.Abs(y), x, p) }, 0), y)
		if got != want {
			t.Fatalf("Atan2(%v, %v) = %v, the reference %v", y, x, got, want)
		}
	})
}

func FuzzSin(f *testing.F) {
	f.Add(1.0)
	f.Add(1e300)
	f.Fuzz(func(t *testing.T, x float64) {
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) < 0x1p-27 {
			return
		}
		_, e := math.Frexp(x)
		if got, want := Sin(x), slow(func(p uint) *big.Float { return bigSinCos(x, true, p) }, max(0, e)); got != want {
			t.Fatalf("Sin(%v) = %v, the reference %v", x, got, want)
		}
		if got, want := Cos(x), slow(func(p uint) *big.Float { return bigSinCos(x, false, p) }, max(0, e)); got != want {
			t.Fatalf("Cos(%v) = %v, the reference %v", x, got, want)
		}
	})
}

var sink float64

func BenchmarkAcos(b *testing.B) {
	for i := range b.N {
		sink += Acos(float64(i%1000)/1000 - 0.5)
	}
}

func BenchmarkAtan2(b *testing.B) {
	for i := range b.N {
		sink += Atan2(float64(i%1000)-500, 333)
	}
}

func BenchmarkSin(b *testing.B) {
	for i := range b.N {
		sink += Sin(float64(i%1000) / 7)
	}
}
