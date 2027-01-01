package digitwork

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// Count executed uint64 table additions/subtractions and accumulator
// updates, including zeros at the end of a tile. Screen checks, output
// writes and any repairs are different units and are recorded separately.
func wordCounts(l *Left, r *Right) (int, int, int) {
	table, updates := 0, 0
	for k := 0; k < l.k; k += l.span {
		span := min(l.k-k, l.span)
		pow := 1
		for range span {
			pow *= 3
		}
		table += (pow-1)/2 - span
	}
	for _, c := range l.code {
		if c != 0 {
			updates++
		}
	}
	padded := len(r.data) / l.k * tile
	return table * padded, updates * padded, len(r.checks) * l.m * padded
}

// This follows the same PCG stream and four changes as simulcheck -word.
// Print a portable record without counting the same left input four times.
func TestWordStudyWork(t *testing.T) {
	fmt.Println("word-work,seed,m,k,n,method,d,t,groups,padded,left_bytes,right_bytes,table_adds,update_adds,checks,widenings,wide_adds,outputs,repairs_in_four")
	for _, seed := range []uint64{37553, 38553, 39553} {
		for _, shape := range [][3]int{{384, 224, 8}, {1024, 1024, 9}} {
			m, k, d := shape[0], shape[1], shape[2]
			n := m
			g := rand.New(rand.NewPCG(seed, uint64(k)))
			draw := func(size int) []int8 {
				v := make([]int8, size)
				for i := range v {
					v[i] = int8(g.IntN(3)) - 1
				}
				return v
			}
			a := draw(m * k)
			var b [4][]int8
			for i := range b {
				b[i] = draw(k * n)
			}
			five := NewLeft(a, m, k)
			dst := make([]float32, m*n)
			for _, tc := range []struct {
				name string
				l    *Left
				bits int
			}{
				{"unit", SingleLeft(a, m, k), d}, {"full", five, 0}, {"guarded", five, d}, {"staged", five, -1},
			} {
				var r *Right
				s := tc.l.Scratch()
				repairs := 0
				for _, x := range b {
					if tc.bits == -1 {
						r = NewStagedRight(x, k, n)
					} else {
						r = NewRight(x, k, n, tc.bits)
					}
					repairs += s.Mul(dst, tc.l, r)
				}
				build, update, check := wordCounts(tc.l, r)
				if (tc.bits == 0) != (check == 0) || (tc.l.span == 1) != (build == 0) || repairs != 0 {
					t.Fatal(shape, seed, tc.name, build, check, repairs)
				}
				widen, wideAdds := 0, 0
				if r.staged {
					widen, check = check, 0
					wideAdds = 2 * (len(r.checks) - 1) * m * (len(r.data) * tile / k)
				}
				fmt.Printf("word-work,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					seed, m, k, n, tc.name, r.d, r.t, (n+r.t-1)/r.t, len(r.data)*tile/k,
					len(tc.l.code), len(r.data)*8*tile, build, update, check, widen, wideAdds, m*n, repairs)
			}
		}
	}
}
