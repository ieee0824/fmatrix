//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCountdownCode(t *testing.T) {
	q := Octets4{mode: Raw8}
	for c := 0; c <= sliceSlots/8; c++ {
		for n := 0; n <= 116 && c*8+n <= sliceSlots; n++ {
			tag := int(countdown(c, n))
			if tag < 0 || (tag == 0) != (n+c == 0) || q.unpackCount(tag) != c<<16|n {
				t.Fatal(c, n, tag)
			}
			if tag == 0 {
				continue
			}
			h, v := 0, tag-128
			for v > 0 {
				v -= 128
				h++
			}
			if h != c || v != -n {
				t.Fatal("nonnegative loop", c, n, tag, h, v)
			}
		}
	}
}

// The 116-slot upper bound can be attained without any dense runs.
// Fifteen blocks of seven, followed by one of eleven.
func maxLoose() []int {
	var x []int
	for i := range 15 {
		for j := range 7 {
			x = append(x, 256*i+8*j)
		}
	}
	x = append(x, 3840, 3904, 3912, 3920)
	for j := range 7 {
		x = append(x, 4032+8*j)
	}
	return x
}

func TestCountdownMaxLoose(t *testing.T) {
	x := maxLoose()
	if len(x) != 116 {
		t.Fatal(len(x))
	}
	for n := range len(x) + 1 {
		a := make([]int8, 8192)
		for _, u := range x[:n] {
			a[2*u] = 127
		}
		for _, mode := range []int{Raw8, Walk8} {
			q, err := PackOctets4(a, 1, len(a), mode)
			if err != nil || q.Records() != n || q.Groups() != 0 || q.p.desc[0] != countdown(0, n) ||
				q.FourRemainders() != ((n>>2)&1) {
				t.Fatal(n, mode, q, err)
			}
		}
	}
}

// Compare every emitted group with the absolute-anchor kernel, including
// the reset between sections. Recover the uncompressed suffix from a
// separate Word8 plan by explicit removal of the matched slots.
func TestCountdownPayload(t *testing.T) {
	rng := rand.New(rand.NewPCG(8572, 98))
	for _, k := range []int{4, 17, 511, 512, 1536, 8191, 8192, 8193, 16417, 24576} {
		const m = 31
		a := make([]int8, k*m)
		for i := range a {
			r := i / k
			if r > 0 && (rng.IntN(1<<(1+r%10)) == 0 || r%4 == 1 && i%500 < 50) {
				a[i] = int8(rng.Uint32())
			}
		}
		original, err := PackOctets4(a, m, k, Words8)
		if err != nil {
			t.Fatal(err)
		}
		b, err := PackOctets4(a, m, k, Paired8)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []int{Raw8, Walk8} {
			q, err := PackOctets4(a, m, k, mode)
			if err != nil {
				t.Fatal(err)
			}
			if q.Groups() != b.Groups() || q.Bytes() != original.Bytes()-8*q.Groups() ||
				q.FourRemainders() != original.FourRemainders() || !slices.Equal(q.p.dense, b.p.dense) ||
				q.Records() != original.Records() || len(q.p.sparse) != cap(q.p.sparse) {
				t.Fatal("record counts", k, mode)
			}
			x, xe := original.p.sparse, original.p.outside
			y, ye := b.p.sparse, b.p.outside
			z, ze := q.p.sparse, q.p.outside
			for i, d := range original.p.desc {
				n, aout := nextCount(d, xe)
				p, bout := nextCount(b.p.desc[i], ye)
				tag, cout := nextCount(q.p.desc[i], ze)
				xe, ye, ze = aout, bout, cout
				c, l := p>>16, p&65535
				if q.unpackCount(tag) != p || l > 116 {
					t.Fatal(k, mode, p, tag)
				}
				var last uint32
				for range c {
					first := z[0]
					if mode == Walk8 {
						first += last
					}
					if first != y[0] || !slices.Equal(z[1:6], y[1:6]) {
						t.Fatal("delta group", mode, k, i)
					}
					last = first & 0xfff00000
					y, z = y[6:], z[6:]
				}
				y = y[l-l/8:]
				raw := x[:n]
				for len(raw) > 0 {
					if len(raw) >= 8 && canBase(raw[0]>>20, raw[1]>>20, raw[3]>>20, raw[7]>>20) {
						raw = raw[8:]
					} else {
						if z[0] != raw[0] {
							t.Fatal("remainder", k, mode, i)
						}
						raw, z = raw[1:], z[1:]
					}
				}
				x = x[n:]
			}
			if len(x)+len(y)+len(z)+len(xe)+len(ye)+len(ze) != 0 {
				t.Fatal("leftover stream")
			}
		}
	}
}
