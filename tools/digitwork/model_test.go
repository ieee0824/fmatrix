package digitwork

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// A scalar model independent of the fixed-size kernel. Run the full-table
// recurrence with variable word size, trit width and both grouping factors.
// Truncate to the model word after every step, not just before decoding.
func modelStaged(a, b []int8, k, n, W, w, blocks, bundle int) []int {
	L := w * blocks
	d := bits.Len(uint(2 * L))
	t := 2 * (W / (2 * d))
	if W < 1 || W > 64 || t < 2 || bundle <= 0 || 2*L*bundle >= 1<<(2*d) {
		panic("model shape")
	}
	mask := uint64(1)<<W - 1
	var offset, even uint64
	for j := 0; j < t; j += 2 {
		offset |= (uint64(L) + uint64(L)<<d) << (j * d)
		even |= (uint64(1)<<d - 1) << (j * d)
	}
	m := len(a) / k
	out := make([]int, m*n)
	size := 1
	for range w {
		size *= 3
	}
	table := make([]uint64, size/2+1)
	values := make([]uint64, m)
	wide := make([][2]uint64, m)
	coded := make([]int, blocks*bundle*m)
	for start := 0; start < k; start += L * bundle {
		end := min(start+L*bundle, k)
		for q := start; q < end; q += w {
			for i := range m {
				code := 0
				for p := min(end, q+w) - 1; p >= q; p-- {
					code = 3*code + int(a[i*k+p])
				}
				coded[(q-start)/w*m+i] = code
			}
		}
		for begin := 0; begin < n; begin += t {
			clear(wide)
			parts := 0
			for s := start; s < end; s += L {
				parts++
				clear(values)
				for q := s; q < min(s+L, end); q += w {
					power := 1
					for p := q; p < min(q+w, end); p++ {
						var z uint64
						for j := 0; j < min(t, n-begin); j++ {
							z = (z + uint64(b[p*n+begin+j])<<(j*d)) & mask
						}
						table[power] = z
						for h := 1; h <= power/2; h++ {
							table[power+h] = (z + table[h]) & mask
							table[power-h] = (z - table[h]) & mask
						}
						power *= 3
					}
					for i := range m {
						c := coded[(q-start)/w*m+i]
						if c < 0 {
							values[i] = (values[i] - table[-c]) & mask
						} else {
							values[i] = (values[i] + table[c]) & mask
						}
					}
				}
				for i, v := range values {
					y := (v + offset) & mask
					wide[i][0] = (wide[i][0] + (y & even)) & mask
					wide[i][1] = (wide[i][1] + ((y >> d) & even)) & mask
				}
			}
			for i, v := range wide {
				for j := 0; j < min(t, n-begin); j++ {
					u := v[j%2] >> ((j &^ 1) * d)
					out[i*n+begin+j] += int(u&(uint64(1)<<(2*d)-1)) - parts*L
				}
			}
		}
	}
	return out
}

func TestVariableWordModel(t *testing.T) {
	// At W=8, L=1, t=4 exhaust every pair of four-digit interval sums.
	a := []int8{1, 1}
	b := make([]int8, 8)
	for v := 0; v < 6561; v++ {
		x := v
		for i := range b {
			b[i] = int8(x%3) - 1
			x /= 3
		}
		got := modelStaged(a, b, 2, 4, 8, 1, 1, 2)
		for j := range got {
			if got[j] != int(b[j]+b[j+4]) {
				t.Fatal(v, j, got)
			}
		}
	}
	g := rand.New(rand.NewPCG(576, 115))
	for _, c := range [][6]int{
		// W, w, a, F, K, N. Include multiple bundles, short final
		// intervals and N not divisible by the effective even t.
		{16, 2, 1, 2, 17, 13}, {32, 4, 2, 2, 65, 13}, {60, 5, 3, 2, 113, 17}, {64, 5, 23, 9, 1024, 9},
		{64, 5, 23, 9, 1043, 9}, {64, 6, 3, 2, 167, 19}, {64, 7, 3, 3, 151, 21},
	} {
		W, w, blocks, bundle, k, n := c[0], c[1], c[2], c[3], c[4], c[5]
		const m = 3
		a, b := make([]int8, m*k), make([]int8, k*n)
		for trial := 0; trial < 3; trial++ {
			for i := range a {
				a[i] = int8(g.IntN(3) - 1)
				if trial != 0 {
					a[i] = 1 - 2*int8(i/k%2)
				}
			}
			for i := range b {
				b[i] = int8(g.IntN(3) - 1)
				if trial != 0 {
					b[i] = 1 - 2*int8((i%n*trial)%2)
				}
			}
			got := modelStaged(a, b, k, n, W, w, blocks, bundle)
			for i := range m {
				for j := range n {
					want := 0
					for p := range k {
						want += int(a[i*k+p] * b[p*n+j])
					}
					if got[i*n+j] != want {
						t.Fatal(c, i, j, got[i*n+j], want)
					}
				}
			}
		}
	}
	// Nine 7-bit lanes fit, but the high one has only 8 bits after
	// separating even and odd lanes. Three biased maxima would wrap.
	z := uint64(126) << 56
	if (z+z+z)>>56 == 378 {
		t.Fatal("expected a truncated ninth lane")
	}
}
