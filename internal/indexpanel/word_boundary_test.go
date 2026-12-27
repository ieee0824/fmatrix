//go:build !armprobe

package indexpanel

import (
	"fmt"
	"testing"
)

// Independent construction for the three tight examples in
// docs/WORD_BOUNDARY.md. Only ordinary two-byte lookups are allowed
// here, so the free empty in row 508 of the last example is replaced
// by B_0. That makes rows 508 and 512 share (0,0).
func wordBoundaryRows(delta int, change bool) ([]int8, []byte, []byte) {
	var left, right [256]uint64
	const flag = uint64(1) << 63
	left[0], left[1] = 7<<54, 3<<57
	right[0], right[1] = 3<<59, 3<<61
	core := 2
	if delta < 0 {
		core = 1
		left[0] |= left[1]
		right[0] |= right[1]
	}
	var a []int8
	var l, r []byte
	add := func(i, j byte, remove, extra uint64) {
		x := (left[i]|right[j])&^remove | extra
		l, r = append(l, i), append(r, j)
		for h := range 64 {
			a = append(a, int8(x>>h&1))
		}
	}
	for v := range 2 * (256 - core) {
		j := v % 10
		mask := uint64(1) << j
		for x := 1; x < 5; x++ {
			y := (j + x*(v/10%11) + x*x*(v/110)) % 11
			mask |= 1 << (11*x - 1 + y)
		}
		if v == 0 {
			mask |= flag
		}
		if v < 256-core {
			i := byte(v + core)
			left[i] = mask
			add(i, 0, 0, 0)
		} else {
			i := byte(v + 2*core - 256)
			right[i] = mask
			add(0, i, 0, 0)
		}
	}
	if delta > 0 {
		add(0, 0, right[0], 0)
	}
	if delta >= 0 {
		add(0, 1, 0, 0)
		add(1, 1, 0, 0)
		add(1, 0, 0, 0)
	}
	var extra uint64
	if change {
		extra = flag
	}
	add(0, 0, 0, extra)
	return a, l, r
}

func TestPathWordBoundary(t *testing.T) {
	for _, delta := range []int{-1, 0, 1} {
		for flip := range 2 {
			m := 512 + delta
			t.Run(fmt.Sprintf("m%d/flip%d", m, flip), func(t *testing.T) {
				a, l, r := wordBoundaryRows(delta, flip != 0)
				want := flip
				if delta == 1 {
					// Same labels give identical approximations on
					// these two rows. Their Hamming distance lower
					// bounds the sum of the two L1 errors.
					want += 2
					distance := 0
					for j := range 64 {
						if a[508*64+j] != a[512*64+j] {
							distance++
						}
					}
					if distance != want || l[508] != l[512] || r[508] != r[512] {
						t.Fatal("empty proxy", distance)
					}
				}
				if len(l) != m || len(r) != m || len(a) != 64*m {
					t.Fatal("row count")
				}
				if want > 0 {
					p, n, err := PackPaths(a, m, 64, l, r, want-1, DuoEarly)
					if p != nil || n != want || err != nil {
						t.Fatal("lower bound", n, err)
					}
				}
				for mode := DuoBase; mode <= DuoEarly; mode++ {
					p, n, err := PackPaths(a, m, 64, l, r, want, mode)
					if p == nil || err != nil || n != want || p.Corrections() != want {
						t.Fatal("minimum", mode, n, err)
					}
					checkPathProduct(t, p, a, 64, int64(m)*10+int64(mode))
				}
			})
		}
	}
}
