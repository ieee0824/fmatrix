package residual

import (
	"bytes"
	"math"
	"math/rand/v2"
	"testing"
)

func TestChangeStreams(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 7))
	for _, size := range [][3]int{{1, 1, 1}, {23, 177, 129}, {7, 131, 1}, {1, 3, 125}} {
		m, k, n := size[0], size[1], size[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		var left, right []Change
		for i := range m {
			for z := range k {
				if i != 0 {
					a[i*k+z] = a[(i-1)*k+z]
				}
				if rng.IntN(10) == 0 {
					v := float32(1 - 2*rng.IntN(2))
					left = append(left, Change{i, z, v})
					a[i*k+z] += v
				}
			}
		}
		for j := range n {
			for z := range k {
				if j != 0 {
					b[z*n+j] = b[z*n+j-1]
				}
				if rng.IntN(12) == 0 {
					v := float32(1 - 2*rng.IntN(2))
					right = append(right, Change{j, z, v})
					b[z*n+j] += v
				}
			}
		}
		p, err := FromChanges(m, k, n, left, right)
		if err != nil {
			t.Fatal(err)
		}
		q := must(t, a, b, m, k, n, Options{})
		pb, _ := p.MarshalBinary()
		qb, _ := q.MarshalBinary()
		if !bytes.Equal(pb, qb) {
			t.Fatal("streams and dense paths have different encodings")
		}
		if p.Stats() != q.Stats() {
			t.Fatal("different stream plan", p.Stats())
		}
		checkPlan(t, p, a, b, true)
	}
}

func TestInvalidChanges(t *testing.T) {
	for _, stream := range [][]Change{
		{{-1, 0, 1}}, {{0, -1, 1}}, {{2, 0, 4}}, {{0, 2, 3}}, {{0, 0, 0}},
		{{1, 1, 1}, {1, 1, -1}}, {{1, 0, 1}, {0, 1, 1}}, {{0, 1, 1}, {0, 0, 1}},
		{{0, 0, 1}, {1, 0, 0x1p-30}}, {{0, 0, math.MaxFloat32}, {1, 0, math.MaxFloat32}},
		{{0, 1, float32(math.Inf(-1))}}, {{0, 0, float32(math.NaN())}},
		{{}, {}, {}, {}, {}},
	} {
		if _, err := FromChanges(2, 2, 2, stream, nil); err != ErrChanges {
			t.Fatal(stream, err)
		}
		if _, err := FromChanges(2, 2, 2, nil, stream); err != ErrChanges {
			t.Fatal(stream, err)
		}
	}
	if _, err := FromChanges(2, 0, 2, nil, nil); err != ErrShape {
		t.Fatal(err)
	}
}
