package corner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestCommonShear(t *testing.T) {
	r := rand.New(rand.NewPCG(3771, 9278))
	seen := [31]int{}
	for trial := range 2200 {
		base := r.IntN(5)
		spacing := 1 << r.IntN(6)
		k := base + spacing*(r.IntN(8)+1)
		left, right := make([]int32, 3*k), make([]int32, 2*k)
		for i := range 5 {
			s := r.IntN(6)
			v := int32(0)
			for j := range k {
				if j >= base && (j-base)%spacing == 0 {
					v = int32(2*r.IntN(15)-9) << s
				}
				if i < 3 {
					left[i*k+j] = v
				} else {
					right[2*j+i-3] = v
				}
			}
		}
		a, _ := Pack(left, 3, k)
		b, _ := Pack(right, k, 2)
		p, err := PrepareSwitches(a, b)
		if err != nil {
			t.Fatal(err)
		}
		scalePrefix(p.events, p.m+p.n+2)
		c, d := commonShear(p.events)
		seen[d]++
		// Independent divisibility check for all candidate shifts and
		// one larger power of two (which must fail).
		possible := false
		for l := 0; l <= k; l++ {
			ok, more := true, true
			for _, e := range p.events {
				h := e.moment - int64(l)*e.value
				ok = ok && h%(1<<d) == 0
				more = more && h%(2<<d) == 0
			}
			if ok != (uint32(l)%(1<<d) == c) || more {
				t.Fatal(trial, c, d, l, more)
			}
			possible = possible || ok
		}
		if !possible {
			t.Fatal(trial, c, d)
		}
	}
	for i := range 6 {
		if seen[i] == 0 {
			t.Fatal(seen)
		}
	}
}

func TestSignedHalf(t *testing.T) {
	r := rand.New(rand.NewPCG(1177, 92386))
	for trial := range 10000 {
		k, d := 1+r.IntN(25), uint8(r.IntN(5))
		c := uint32(r.IntN(1 << d))
		ev := make([]change, 1+r.IntN(7))
		origin := int64(r.IntN(k + 1))
		for i := range ev {
			v := int64(r.IntN(65538) - 32769)
			if r.IntN(10) == 0 {
				v = 0
			}
			h := origin*v + (int64(r.IntN(65540)-32770) << d)
			h += (int64(c)*v - h) & ((1 << d) - 1)
			ev[i].prefix = prefix{v, h}
		}
		if trial%100 == 0 {
			ev[0].moment = math.MinInt64
		}
		if trial%100 == 1 {
			ev[0].moment = math.MaxInt64
		}
		for _, split := range []bool{false, true} {
			found := false
			var first int64
			for l := int64(c); l <= int64(k); l += 1 << d {
				ok := true
				for _, e := range ev {
					if split && e.value == 0 {
						continue
					}
					y := (e.moment - l*e.value) >> d
					if e.value != int64(int16(e.value)) || y != int64(int16(y)) {
						ok = false
						break
					}
				}
				if ok {
					found = true
					first = l
					break
				}
			}
			if l, ok := signedHalf(ev, k, c, d, split); ok != found || ok && l != first {
				t.Fatal(trial, ev, k, c, d, l, ok, first, found, split)
			}
		}
	}
}

func TestVirtualCloseLimitsShift(t *testing.T) {
	for _, k := range []int{5, 6, 1 << 30, math.MaxInt32} {
		a, _ := New(1, k, []Entry{{0, 0, 32}})
		b, _ := New(k, 1, []Entry{{0, 0, -2}})
		p, _ := PrepareSwitches(a, b)
		shifts := scalePrefix(p.events, 4)
		c, d := commonShear(p.events)
		if shifts[2] != 5 || shifts[3] != 1 || c != 0 || 1<<d != k&-k {
			t.Fatal(k, shifts, c, d)
		}
	}
}
