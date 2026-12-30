package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

// Independent subset DP over legal next gates and the previous sign.
// Unlike the compiler this explores every possible sign alternation.
func flatMinimumRuns(p *MergeFlow) int {
	b := len(p.pairs)
	if b == 0 {
		return 0
	}
	best := make([][2]int, 1<<b)
	for i := 1; i < len(best); i++ {
		best[i] = [2]int{b + 1, b + 1}
	}
	first := len(p.coef) + 1
	for mask, price := range best {
		for j, e := range p.pairs {
			if mask&(1<<j) != 0 {
				continue
			}
			a, c := int(e.a)-first, int(flowAbs(e.b))-first
			if (a >= 0 && mask&(1<<a) == 0) || (c >= 0 && mask&(1<<c) == 0) {
				continue
			}
			sign := 0
			if e.b < 0 {
				sign = 1
			}
			next := mask | 1<<j
			k := min(price[sign], price[1-sign]+1)
			if mask == 0 {
				k = 1
			}
			best[next][sign] = min(best[next][sign], k)
		}
	}
	end := best[len(best)-1]
	return min(end[0], end[1])
}

func flatCheck(t *testing.T, p *MergeFlow, a []int64, rng *rand.Rand) {
	t.Helper()
	f := p.Flat()
	layout := p.Layout()
	m, d := p.Rows(), p.Cols()
	if f == nil || f.Rows() != m || f.Cols() != d || f.Runs() > p.depth+1 {
		t.Fatal("flat plan dimensions or run bound")
	}
	if len(p.pairs) <= 9 && f.Runs() != flatMinimumRuns(p) {
		t.Fatal("nonminimal runs", p.pairs, f.ends)
	}
	wantBytes := uint64(unsafe.Sizeof(*f)) + uint64(4*(layout.Leaves+f.Runs()+layout.Negations+m)) +
		uint64(8*(layout.Products+layout.Pairs))
	if f.RetainedBytes() != wantBytes {
		t.Fatal("retained bytes", f.RetainedBytes(), wantBytes)
	}
	lo := 0
	for i, stop := range f.ends {
		hi := int(flowAbs(stop))
		if hi <= lo || hi > len(f.pairs) || (i > 0 && (stop < 0) == (f.ends[i-1] < 0)) {
			t.Fatal("invalid run", f.ends)
		}
		for j := lo; j < hi; j++ {
			e := f.pairs[j]
			if min(e.a, e.b) <= 0 || int(max(e.a, e.b)) >= 1+len(f.input)+j {
				t.Fatal("pair evaluated before its inputs", j, e)
			}
		}
		lo = hi
	}
	if lo != layout.Pairs {
		t.Fatal("pair coverage", lo, layout)
	}
	ref := p.NewWorker()
	for _, width := range []int{1, 4} {
		words := width * (1 + layout.Leaves + layout.Pairs + layout.Negations)
		if f.WorkLen(width) != words {
			t.Fatal("work size", width, words)
		}
		x, y := make([]int64, d*width), make([]int64, m*width)
		work := make([]int64, words+1)
		for i := range work {
			work[i] = -991
		}
		for repeat := range 3 {
			for i := range x {
				switch repeat {
				case 0:
					x[i] = int64(rng.Uint64())
				case 1:
					x[i] = 0
				case 2:
					x[i] = [...]int64{-1 << 63, 1, -1, 1<<63 - 1, 0}[i%5]
				}
			}
			want := make([]int64, len(y))
			for i := range m {
				for j := range width {
					var z uint64
					for k := range d {
						z += uint64(a[i*d+k]) * uint64(x[k*width+j])
					}
					want[i*width+j] = int64(z)
				}
			}
			counts, err := ref.Mul(y, x, width, FlowDense)
			if err != nil || !slices.Equal(y, want) || counts != f.Stats(width) {
				t.Fatal("source circuit", width, err, counts, f.Stats(width))
			}
			for i := range y {
				y[i] = 117
			}
			in := x
			if m == d && repeat != 1 {
				copy(y, x)
				in = y
			}
			if err := f.Mul(y, in, width, work); err != nil || !slices.Equal(y, want) || work[words] != -991 {
				t.Fatalf("width %d repeat %d error %v got %v want %v", width, repeat, err, y, want)
			}
		}
	}
}

func TestMergeFlatFlow(t *testing.T) {
	const z = -1 << 63
	rng := rand.New(rand.NewPCG(4734, 617))
	for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
		check := func(m, d int, a []int64) {
			t.Helper()
			p, err := CompileMergeFlow(a, m, d, mode)
			if err != nil {
				t.Fatal(err)
			}
			flatCheck(t, p, a, rng)
		}
		check(3, 6, make([]int64, 18))
		check(4, 1, []int64{1, -1, -1, 0})
		check(6, 6, []int64{
			z, 1, z, -2, 0, 0,
			z, -1, z, 2, 0, 0,
			z, -1, z, 2, 0, 0,
			0, 0, 0, 0, 0, 0,
			1, 0, -9, 0, 21, -13,
			0, z, 0, z, 0, z,
		})
		for range 120 {
			m, d := 1+rng.IntN(11), 1+rng.IntN(10)
			a := make([]int64, m*d)
			for i := range a {
				a[i] = [...]int64{0, 0, 0, 1, -1, 2, -7, 1<<63 - 1, z, int64(rng.Uint64())}[rng.IntN(10)]
			}
			check(m, d, a)
		}
	}
}

func TestMergeFlatFlowSparse(t *testing.T) {
	// The two independent subtractions can share the first run.
	// (x0-x1)+x2 forces a later addition even if the other row runs first.
	p, err := CompileMergeFlowSparse([]MergeTerm{
		{1, 4, -1}, {0, 2, 1}, {0, 1, -1}, {0, 0, 1}, {1, 3, 1},
	}, 2, 5, MergePrefix)
	if err != nil {
		t.Fatal(err)
	}
	flatCheck(t, p, []int64{1, -1, 1, 0, 0, 0, 0, 0, 1, -1}, rand.New(rand.NewPCG(783, 98)))
	f := p.Flat()
	if !slices.Equal(f.ends, []int32{-2, 3}) {
		t.Fatal(f.ends)
	}
	for _, width := range []int{1, 4} {
		y := make([]int64, width*f.Rows())
		x := make([]int64, width*f.Cols())
		work := make([]int64, f.WorkLen(width))
		if n := testing.AllocsPerRun(10, func() {
			if err := f.Mul(y, x, width, work); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Fatal("unexpected per-call allocations", width, n)
		}
	}
}

func TestMergeFlatFlowReject(t *testing.T) {
	var nilPlan *MergeFlow
	if nilPlan.Flat() != nil || (&MergeFlow{}).Flat() != nil {
		t.Fatal("invalid source")
	}
	var empty *MergeFlatFlow
	if empty.Mul(nil, nil, 1, nil) != ErrShape || empty.WorkLen(1) != 0 || empty.Stats(1) != (MergeFlowStats{}) {
		t.Fatal("nil flat program")
	}
	p, err := CompileMergeFlow([]int64{2, -1}, 1, 2, MergePrefix)
	if err != nil {
		t.Fatal(err)
	}
	f := p.Flat()
	if f.Stats(2) != (MergeFlowStats{}) || f.WorkLen(2) != 0 {
		t.Fatal("unsupported width")
	}
	y, x := []int64{17}, []int64{3, 4}
	w := make([]int64, f.WorkLen(1))
	for i := range w {
		w[i] = 91
	}
	saved := slices.Clone(w)
	if f.Mul(y, x, 0, w) != ErrShape || f.Mul(y, x, 2, w) != ErrShape ||
		f.Mul(y, x, 4, w) != ErrShape || f.Mul(y, x[:1], 1, w) != ErrShape ||
		f.Mul(nil, x, 1, w) != ErrShape || f.Mul(y, x, 1, w[:len(w)-1]) != ErrShape ||
		f.Mul(x[:1], x, 1, w) != ErrShape || f.Mul(w[:1], x, 1, w) != ErrShape ||
		f.Mul(y, w[:2], 1, w) != ErrShape || y[0] != 17 || x[0] != 3 || !slices.Equal(saved, w) {
		t.Fatal("bad call accepted or modified data")
	}
	if err := f.Mul(y, x, 1, w); err != nil || y[0] != 2 {
		t.Fatal("failed to recover", y, err)
	}
}
