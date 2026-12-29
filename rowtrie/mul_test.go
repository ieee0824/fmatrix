package rowtrie

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Count the operations of the actual emitted program without consulting
// its optimizer. Check first-use masks, overwrites and slot validity.
func checkProgram(t *testing.T, p *Matrix, l Layout) {
	t.Helper()
	var adds, scaled uint64
	prev := make([]bool, p.rows)
	t0, e0 := 0, 0
	for _, d := range p.blocks {
		live := map[uint32]bool{}
		for _, v := range p.terms[t0:d.endTerm] {
			if v.value == 0 {
				t.Fatal("zero scale")
			}
			if v.value != 1 {
				scaled++
			}
			for _, e := range p.edges[e0:v.end] {
				if e.src != 0 {
					if !live[e.src] {
						t.Fatal("uninitialized term", e)
					}
					adds++
				}
				if e.dst == 0 || int(e.dst) > p.peak || live[e.dst] && e.src != e.dst {
					t.Fatal("illegal destination", e)
				}
				live[e.dst] = true
			}
			e0 = v.end
		}
		t0 = d.endTerm
		for i := range p.rows {
			x := p.ids[d.offset+i*d.width:]
			var id uint32
			switch d.width {
			case 1:
				id = uint32(x[0])
			case 2:
				id = uint32(binary.LittleEndian.Uint16(x))
			case 4:
				id = binary.LittleEndian.Uint32(x)
			default:
				t.Fatal("invalid code size")
			}
			if id == 0 {
				continue
			}
			if !live[id] {
				t.Fatal("unknown slot")
			}
			copyOnly := d.first == copyRows || d.first >= 0 && p.first[d.first+i/8]&(1<<(i%8)) != 0
			if copyOnly == prev[i] {
				t.Fatal("wrong first use")
			}
			if !copyOnly {
				adds++
			}
			prev[i] = true
		}
	}
	if p.PayloadBytes() != l.PayloadBytes || t0 != len(p.terms) || e0 != len(p.edges) || uint64(e0) != l.Steps ||
		scaled != l.Multiplies || adds != l.Additions || uint64(len(p.ids)) != l.IndexBytes ||
		p.clearOutput != slices.Contains(prev, false) {
		t.Fatal("operation mismatch", adds, scaled, l)
	}
}

func reference[T Integer](a []T, b []int64, m, k, n int) []int64 {
	out := make([]int64, m*n)
	for i := range m {
		for j := range n {
			for h := range k {
				out[i*n+j] += int64(a[i*k+h]) * b[h*n+j]
			}
		}
	}
	return out
}

func productCase[T Integer](t *testing.T, a []T, m, k int, opt Options, rng *rand.Rand) {
	t.Helper()
	original := slices.Clone(a)
	p, l, err := Compile(a, m, k, opt)
	if err != nil {
		t.Fatal(m, k, opt, err)
	}
	if !slices.Equal(a, original) {
		t.Fatal("input changed")
	}
	checkProgram(t, p, l)
	clear(a)
	for _, n := range []int{1, 3, 8, 17} {
		b := make([]int64, k*n)
		for i := range b {
			b[i] = int64(rng.Uint64())
		}
		want := reference(original, b, m, k, n)
		keep := slices.Clone(b)
		for _, w := range []int{1, 2, n} {
			const guard = 123456789
			work := make([]int64, p.WorkLen(w)+2)
			out := make([]int64, m*n+2)
			for i := range work {
				work[i] = guard
			}
			for i := range out {
				out[i] = guard
			}
			err = p.Mul(out[1:len(out)-1], b, n, work[1:len(work)-1])
			if err != nil || !slices.Equal(out[1:len(out)-1], want) || !slices.Equal(b, keep) ||
				work[0] != guard || work[len(work)-1] != guard || out[0] != guard || out[len(out)-1] != guard {
				t.Fatalf("product/guard m=%d k=%d n=%d w=%d: %v, blocks=%v", m, k, n, w, err, l.Blocks)
			}
		}
	}
}

func TestMatrix(t *testing.T) {
	rng := rand.New(rand.NewPCG(80, 90211))
	for trial := range 320 {
		m, k := 1+rng.IntN(79), 1+rng.IntN(31)
		alphabet := 2 + rng.IntN(8)
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(4) != 0 && trial%17 != 0 {
				a[i] = int8(rng.IntN(alphabet) - alphabet/2)
			}
		}
		productCase(t, a, m, k, Options{MaxPatterns: alphabet + rng.IntN(15), PerStep: uint32(rng.IntN(3))}, rng)
	}
	for _, n := range []int{255, 256, 257, 65535, 65536} {
		a := make([]int, n)
		for i := range a {
			a[i] = i + 1
		}
		productCase(t, a, n, 1, Options{}, rng)
	}
	productCase(t, []int64{math.MinInt64, -1, 0, math.MaxInt64, 1, math.MinInt64}, 2, 3, Options{}, rng)
	productCase(t, []uint64{math.MaxUint64, 2, 1, 0, math.MaxUint64, 3}, 2, 3, Options{}, rng)
}

func TestValidationAndReuse(t *testing.T) {
	if _, _, err := Compile([]int{1, 2}, 2, 1, Options{MaxPatterns: 1}); err != ErrLimit {
		t.Fatal(err)
	}
	if _, _, err := Compile([]int{1}, 1, 2, Options{}); err != ErrShape {
		t.Fatal(err)
	}
	a := []int8{0, 1, 0, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1}
	p, l, err := Compile(a, 4, 4, Options{MaxPatterns: 1})
	if err != nil {
		t.Fatal(err)
	}
	checkProgram(t, p, l)
	b, d := make([]int64, 8), make([]int64, 8)
	work := make([]int64, p.WorkLen(2))
	if p.WorkLen(math.MaxInt) != -1 || p.WorkLen(0) != -1 ||
		p.Mul(d, b, 2, work[:p.WorkLen(1)-1]) != ErrShape || p.Mul(d, b, 0, work) != ErrShape ||
		p.Mul(d[:7], b, 2, work) != ErrShape || p.Mul(d, b[1:], 2, work) != ErrShape {
		t.Fatal("invalid dimensions")
	}
	if n := testing.AllocsPerRun(20, func() {
		b[0]++
		if err := p.Mul(d, b, 2, work); err != nil {
			panic(err)
		}
	}); n != 0 || !slices.Equal(d, reference(a, b, 4, 4, 2)) {
		t.Fatal(n, d)
	}
}
