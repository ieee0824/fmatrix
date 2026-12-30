package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func cubeWeight(r, d, code, t int) int64 {
	q := int64(1)
	if t == r {
		q++
	}
	for j := 1; j <= d; j++ {
		q += [...]int64{0, 1, -1}[code%3] * smallPascal(t, j)
		code /= 3
	}
	return q
}

func TestProfileCube(t *testing.T) {
	rng := rand.New(rand.NewPCG(281, 12))
	outputs := 0
	for k := 4; k <= 9; k++ {
		for r := 2; r <= k/2; r++ {
			masks := layerMasks(k, r)
			m := len(masks)
			for d := 1; d < r; d++ {
				p, err := CompileProfileCube(k, r, d)
				if err != nil || p.Order() != m {
					t.Fatal(k, r, d, p, err)
				}
				a := make([]int64, p.Rows()*p.Cols())
				for z := range p.Profiles() {
					for i, u := range masks {
						for j, v := range masks {
							a[(z*m+i)*m+j] = cubeWeight(r, d, z, bits.OnesCount(uint(u&v)))
						}
					}
				}
				for _, tr := range []bool{false, true} {
					run, in, out, n := p.Mul, m, p.Rows(), p.WorkLen()
					if tr {
						run, in, out, n = p.MulTranspose, out, in, p.TransposeWorkLen()
					}
					for _, width := range []int{1, 4, 7} {
						work := make([]int64, n)
						x, y := make([]int64, in*width), make([]int64, out*width)
						for _, v := range [][]int64{x, y, work} {
							for i := range v {
								v[i] = int64(rng.Uint64())
							}
						}
						if run(y, x, width, work[:n-1]) != ErrWork || run(y[1:], x, width, work) != ErrShape || run(y, x, 0, work) != ErrShape {
							t.Fatal("unchecked shape")
						}
						want := reference(a, x, p.Rows(), p.Cols(), width, tr)
						if run(y, x, width, work) != nil || !slices.Equal(y, want) {
							t.Fatal(k, r, d, tr, width)
						}
						outputs += len(y)
					}
				}
			}
		}
	}
	t.Log("dense outputs", outputs)
}

func TestProfileCubeFull(t *testing.T) {
	const k, r, d = 16, 6, 4
	p, e := CompileProfileCube(k, r, d)
	if e != nil {
		t.Fatal(e)
	}
	if p.Profiles() != 81 || p.Order() != 8008 || p.Stats().Additions != 835573 || p.TransposeStats().Additions != 1476213 {
		t.Fatal(p.Stats(), p.TransposeStats())
	}
	rng := rand.New(rand.NewPCG(281, 16))
	m := p.Order()
	x, y := make([]int64, m), make([]int64, p.Rows())
	g, z := make([]int64, len(y)), make([]int64, m)
	for i := range x {
		x[i] = int64(rng.Uint64())
	}
	for i := range g {
		g[i] = int64(rng.Uint64())
	}
	w := make([]int64, p.TransposeWorkLen())
	if got := testing.AllocsPerRun(2, func() {
		if p.Mul(y, x, 1, w[:p.WorkLen()]) != nil || p.MulTranspose(z, g, 1, w) != nil {
			panic("invalid buffers")
		}
	}); got != 0 {
		t.Fatal(got)
	}
	tmp, sum := make([]int64, m), make([]int64, m)
	for code := range p.Profiles() {
		coeff := make([]int64, r+1)
		for u := range coeff {
			coeff[r-u] = cubeWeight(r, d, code, u)
		}
		a, err := CompileIntersection(k, coeff)
		if err != nil {
			t.Fatal(err)
		}
		v := make([]int64, a.WorkLen())
		if a.Mul(tmp, x, 1, v) != nil || !slices.Equal(tmp, y[code*m:(code+1)*m]) {
			t.Fatal(code)
		}
		if a.Mul(tmp, g[code*m:(code+1)*m], 1, v) != nil {
			t.Fatal(code)
		}
		for i, q := range tmp {
			sum[i] += q
		}
	}
	if !slices.Equal(z, sum) {
		t.Fatal("adjoint")
	}
	t.Log(p.Rows(), p.WorkLen(), p.TransposeWorkLen(), p.RetainedBytes())
}

func TestProfileCubeBounds(t *testing.T) {
	for _, q := range [][3]int{{4, 2, 0}, {4, 2, -1}, {6, 3, 3}, {6, 2, 3}, {8, 20, 1}, {64, 32, 31}, {54, 24, 22}} {
		if _, err := CompileProfileCube(q[0], q[1], q[2]); err != ErrShape {
			t.Fatal(q, err)
		}
	}
}
