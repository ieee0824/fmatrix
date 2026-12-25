//go:build chainbench || armprobe

package blockdot

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Independent small-set oracle: enumerate all feasible groups, with
// either possible stored sign. The scope here is at most 15 positions.
func routeSmallCost(a, p []int8) (best, records int) {
	best = 1 << 30
	for _, sign := range []int{-1, 1} {
		var pos []int
		records = 0
		for j := 0; j < len(a); j += 4 {
			for d := range 2 {
				x := sign * (int(a[j+d]) - int(p[j+d]))
				y := sign * (int(a[j+2+d]) - int(p[j+2+d]))
				if x|y == 0 {
					continue
				}
				records++
				if x >= -128 && x <= 127 && y >= -128 && y <= 127 {
					pos = append(pos, j/2+d)
				}
			}
		}
		if len(pos) > 15 {
			panic("small oracle")
		}
		cost := records - len(pos)/8
		for mask := uint(0); mask < 1<<len(pos); mask++ {
			if bits.OnesCount(mask) != 8 {
				continue
			}
			first := pos[bits.TrailingZeros(mask)]
			ok := true
			for i, v := 0, mask; v != 0; i, v = i+1, v&(v-1) {
				if pos[bits.TrailingZeros(v)]-first > [8]int{0, 63, 127, 127, 255, 255, 255, 255}[i] {
					ok = false
					break
				}
			}
			if ok {
				cost--
				break
			}
		}
		best = min(best, cost)
	}
	return best, records
}

func checkRouteSegment(t *testing.T, a, p, b []int8) routeSegment {
	t.Helper()
	q := routeMeasure(a, p)
	flip := routeMeasure(p, a)
	if q.words() != flip.words() || q.pairs() != flip.pairs() {
		t.Fatal("asymmetric edge", q, flip)
	}
	word := make([]uint32, q.words()+1)
	word[q.words()] = 0xfe0715
	q.emit(word[:q.words()], a, p)
	var z [4]int32
	left := routeDot(&z, b, word, q.tag()|15<<28)
	if len(left) != 1 || left[0] != 0xfe0715 {
		t.Fatal("bad word count")
	}
	var want [4]int32
	for j := range a {
		for v := range want {
			want[v] += (int32(a[j]) - int32(p[j])) * int32(b[4*j+v])
		}
	}
	if z != want {
		t.Fatal("delta product", len(a), q, z, want)
	}
	return q
}

func TestRowRouteSegment(t *testing.T) {
	rng := rand.New(rand.NewPCG(391, 725))
	for trial := range 384 {
		const k = 2048
		a, p, b := make([]int8, k), make([]int8, k), make([]int8, 4*k)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for j := 0; j < 8+trial%8; j++ {
			u := rng.IntN(128 << (trial % 4))
			off := u/2*4 + u%2
			x, y := int8(rng.Uint32()), int8(rng.Uint32())
			if j%4 == 0 {
				x, y = 0, -128
			}
			if j%5 == 0 {
				x, y = -128, 0
			}
			if j%6 == 0 {
				x, y = 127, -128
			}
			a[off], p[off] = x, y
			if j%3 == 0 {
				a[off+2] = int8(rng.Uint32())
			}
		}
		q := checkRouteSegment(t, a, p, b)
		price, pairs := routeSmallCost(a, p)
		if q.words() != price || q.pairs() != pairs {
			t.Fatal(trial, q, price, pairs)
		}
	}
	for _, k := range []int{1, 2, 3, 4, 5, 17, 512, 2003, 8191, 8192} {
		a, p, b := make([]int8, k), make([]int8, k), make([]int8, 4*k)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for test := range 13 {
			for i := range a {
				switch test {
				case 0:
					a[i], p[i] = 127, -128
				case 1:
					a[i], p[i] = 0, -128
				case 2:
					a[i], p[i] = -128, 0
				case 3:
					a[i], p[i] = 0, 0
				default:
					a[i], p[i] = 0, 0
					if rng.IntN(1<<(test-4)) == 0 {
						a[i], p[i] = int8(rng.Uint32()), int8(rng.Uint32())
					}
				}
			}
			q := checkRouteSegment(t, a, p, b)
			if k == 8192 && (test == 0 && q.wide != 4096 || test == 1 && (q.near != 512 || !q.flip) || test == 2 && (q.near != 512 || q.flip)) {
				t.Fatal("extreme descriptor", q)
			}
		}
	}
}
