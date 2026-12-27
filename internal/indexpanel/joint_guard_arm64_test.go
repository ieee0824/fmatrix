//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestJointPageEnd(t *testing.T) {
	rng := rand.New(rand.NewPCG(5540, 43))
	for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 13, 31, 64, 96, 127, 128, 129, 257} {
		var cols []byte
		for range m {
			row := rng.Perm(128)[:16]
			slices.Sort(row)
			for _, j := range row {
				cols = append(cols, byte(j))
			}
		}
		for _, ring := range []bool{false, true} {
			p, ok := TryJoint(cols, m, 128, 16, JointOptions{Natural: true, Ring: ring, MaxPatches: m})
			if !ok {
				t.Fatal("forced")
			}
			a := bounded(t, make([]int8, 512))
			for j := range a {
				a[j] = int8(j*137 - 109)
			}
			dst := bounded(t, make([]int32, m*4))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			p.data = bounded(t, p.data)
			if p.Mul4(dst, a, w) != nil {
				t.Fatal("end")
			}
			for i := range m {
				for j := range 4 {
					var want int32
					for _, v := range cols[i*16 : i*16+16] {
						want += int32(a[4*int(v)+j])
					}
					if want != dst[4*i+j] {
						t.Fatal(m, ring, i, j)
					}
				}
			}
		}
	}
}
