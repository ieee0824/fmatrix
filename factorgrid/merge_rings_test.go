package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkRingsPanel(t *testing.T, q *MergeRings, a []int64, rng *rand.Rand) {
	t.Helper()
	m, n := q.Rows(), q.Cols()
	for _, tr := range []bool{false, true} {
		h, w, apply := m, n, q.Mul
		if tr {
			h, w, apply = n, m, q.MulTranspose
		}
		for _, k := range []int{4, 11} {
			x, y := make([]int64, w*k), make([]int64, h*k)
			work := make([]int64, q.WorkLenFor(k))
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			for i := range work {
				work[i] = int64(rng.Uint64())
			}
			want := reference(a, x, m, n, k, tr)
			if err := apply(y, x, k, work); err != nil || !slices.Equal(y, want) {
				t.Fatal("panel", tr, k, q.Layout(), err)
			}
			if m == n && (apply(x, x, k, work) != nil || !slices.Equal(x, want)) {
				t.Fatal("panel in place", tr, k, q.Layout())
			}
		}
	}
}

func TestMergeRings(t *testing.T) {
	rng := rand.New(rand.NewPCG(127, 443))
	modes := []MergeMode{MergeBalanced, MergePrefix, MergeIntervals, MergeWaves, MergeGreedy, MergeGuarded}
	for iter := range 140 {
		m, n := rng.IntN(20)+1, rng.IntN(21)+1
		if iter%3 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for i := range a {
			switch iter % 7 {
			case 0:
			case 1:
				a[i] = 1
			case 2:
				a[i] = int64(rng.Uint64())
			case 3:
				a[i] = []int64{0, 1, -1, math.MinInt64, math.MaxInt64, 0}[rng.IntN(6)]
			default:
				a[i] = int64(rng.IntN(2))
			}
		}
		for _, byRows := range []bool{false, true} {
			opt := MergeOptions{Mode: modes[iter%len(modes)], ByRows: byRows}
			p, err := CompileMerge(a, m, n, opt)
			if err != nil {
				t.Fatal(err)
			}
			q, err := p.Rings()
			if err != nil {
				t.Fatal(err)
			}
			z, s, ts := q.Layout(), q.Stats(), q.TransposeStats()
			refs := 2*p.program.adds + len(p.program.out)
			indexBytes := refs*(z.IndexBits/8) + 8*(p.program.mult+(p.program.mult+refs+63)/64)
			if q.Rows() != m || q.Cols() != n || s.CoreRows != m || s.CoreCols != n ||
				s.Additions != p.Stats().Additions || ts.Additions != p.TransposeStats().Additions ||
				z.ByRows != byRows || z.Sums != p.program.adds || z.References != refs ||
				s.Multiplies != p.program.mult || ts.Multiplies != p.program.mult ||
				s.Coefficients != len(p.program.constants) || s.IndexBytes != indexBytes ||
				ts.IndexBytes != indexBytes || q.RetainedBytes() <= uint64(indexBytes+8*s.Coefficients) ||
				z.Live > z.Scratch || z.Left+z.Right > z.Scratch || z.Scratch > z.Sums+s.Multiplies ||
				z.ProductOffset+s.Multiplies > z.Scratch || q.WorkLen() != 1+len(p.program.in)+z.Scratch ||
				q.WorkLenFor(3) != q.WorkLen() || q.WorkLenFor(4) != 4*q.WorkLen() {
				t.Fatal("layout", m, n, opt, z, s, ts)
			}
			checkArithmetic(t, a, m, n, rng, q)
			checkRingsPanel(t, q, a, rng)
		}
	}
}

// Find the smallest ring by directly trying every size and rejecting
// any attempted overwrite of an unexpired value. Step t reads before
// writing, so expiration exactly at t is legal.
func bruteRingSize(last []int, right []bool, side bool) int {
	for size := 0; ; size++ {
		buf := make([]int, size)
		at, ok := 0, true
		for i, expires := range last {
			if right[i] != side {
				continue
			}
			if size == 0 || buf[at] > i+1 {
				ok = false
				break
			}
			buf[at] = expires
			at = (at + 1) % size
		}
		if ok {
			return size
		}
	}
}

// Try every injection of products, even noncontiguous ones, independently
// of the deadline sort and the prefix formula used by the planner.
func bruteRingWords(last []int, right []bool, l, r int) int {
	for size := max(len(last), l+r); ; size++ {
		init := make([]int, size)
		var assign func(int) bool
		assign = func(j int) bool {
			if j < len(last) {
				for k, t := range init {
					if t == 0 {
						init[k] = last[j]
						if assign(j + 1) {
							return true
						}
						init[k] = 0
					}
				}
				return false
			}
			x, y := 0, 0
			for i, b := range right {
				var k int
				if b {
					k = size - 1 - y%r
					y++
				} else {
					k = x % l
					x++
				}
				if init[k] > i+1 {
					return false
				}
			}
			return true
		}
		if assign(0) {
			return size
		}
	}
}

// Build a disjoint-support program for the specified death dates. Every
// non-output has exactly one consumer. Raw leaves fill empty input ports.
func checkRingsDates(t *testing.T, due []int, m int) {
	t.Helper()
	d := len(due) - m
	b := linearBuilder{inputs: 1 + 2*d + m, limit: d + m}
	ids := make([]wire, len(due))
	for i := range m {
		ids[i] = b.scale(wire(2*d+1+i), int64(-7-i))
	}
	for i := range d {
		pair := [2]wire{wire(2*i + 1), wire(2*i + 2)}
		k := 0
		for j, v := range due[:m+i] {
			if v == i+1 {
				pair[k] = ids[j]
				k++
			}
		}
		ids[m+i] = b.add(pair[0], pair[1])
	}
	roots := []wire{0}
	for j, v := range due {
		if v == d+1 {
			roots = append(roots, ids[j])
		}
	}
	prog, ok := b.finish(roots)
	if !ok {
		t.Fatal("oracle program")
	}
	p := &MergeTree{program: prog}
	q, err := p.Rings()
	if err != nil {
		t.Fatal(err)
	}
	best, threshold := d, 0
	for k := 0; k <= d; k++ {
		score := k
		for i, v := range due[m:] {
			if v-i-1 > k {
				score++
			}
		}
		if score <= best {
			best, threshold = score, k
		}
	}
	live := 0
	for j := 0; j <= d; j++ {
		count := 0
		for _, v := range due[:m+j] {
			if v > j {
				count++
			}
		}
		live = max(live, count)
	}
	right := make([]bool, d)
	area := 0
	for i, v := range due[m:] {
		right[i] = v-i-1 > threshold
		area += v - i - 1
	}
	l := bruteRingSize(due[m:], right, false)
	r := bruteRingSize(due[m:], right, true)
	words := bruteRingWords(due[:m], right, l, r)
	z := q.Layout()
	if z.Threshold != threshold || z.Live != live || z.Left != l || z.Right != r ||
		z.Scratch != words || l+r > best || best*(best+1) > 2*area ||
		(words == m+d) != (len(roots)-1 == m+d) {
		t.Fatal("death dates", due, m, z, l, r, words, live)
	}
	// The two programs also have independent reverse interpreters.
	for _, tr := range []bool{false, true} {
		h, w, old, packed := p.Rows(), p.Cols(), p.Mul, q.Mul
		if tr {
			h, w, old, packed = w, h, p.MulTranspose, q.MulTranspose
		}
		x, y, want := make([]int64, 4*w), make([]int64, 4*h), make([]int64, 4*h)
		for i := range x {
			x[i] = int64(i+17) * 0x3f193f4676bda43
		}
		if old(want, x, 4, make([]int64, p.WorkLen())) != nil ||
			packed(y, x, 4, make([]int64, q.WorkLenFor(4))) != nil || !slices.Equal(y, want) {
			t.Fatal("lifetimes", due, m, tr, z)
		}
	}
}

func TestMergeRingsExhaustive(t *testing.T) {
	count := 0
	for d := 0; d <= 5; d++ {
		for m := 0; m <= 2; m++ {
			due, ports := make([]int, d+m), make([]int, d+2)
			var visit func(int)
			visit = func(i int) {
				if i == len(due) {
					checkRingsDates(t, due, m)
					count++
					return
				}
				for j := max(1, i-m+2); j <= d+1; j++ {
					if j <= d && ports[j] == 2 {
						continue
					}
					due[i] = j
					ports[j]++
					visit(i + 1)
					ports[j]--
				}
			}
			visit(0)
		}
	}
	if count != 4494 {
		t.Fatal("schedule count", count)
	}
	// Both rings have capacity one. Sum 4 replaces sum 1 in the
	// right ring on its last read. Products are stored in reverse order.
	checkRingsDates(t, []int{1, 2, 4, 3, 4, 8, 6, 7, 8}, 2)
}

func TestMergeRingsLimits(t *testing.T) {
	var missing *MergeTree
	if _, e := missing.Rings(); e != ErrShape {
		t.Fatal("nil tree")
	}
	if _, e := new(MergeTree).Rings(); e != ErrShape {
		t.Fatal("empty tree")
	}
	var invalid *MergeRings
	if invalid.Mul(nil, nil, 1, nil) != ErrShape || new(MergeRings).MulTranspose(nil, nil, 0, nil) != ErrShape {
		t.Fatal("invalid shape")
	}
	rng := rand.New(rand.NewPCG(99, 91))
	for _, n := range []int{65534, 65535} {
		// One sum overwrites one product, so its slot is exactly n+1.
		a := make([]int64, n)
		a[0], a[n-1] = 1, -3
		terms := []MergeTerm{{Row: 0, Col: 0, Value: 1}, {Row: 0, Col: n - 1, Value: -3}}
		p, err := CompileMergeSparse(terms, 1, n, MergeOptions{Mode: MergeGuarded})
		if err != nil {
			t.Fatal(err)
		}
		q, err := p.Rings()
		if err != nil || q.WorkLen() != n+2 || (q.Layout().IndexBits == 16) != (n == 65534) {
			t.Fatal("index threshold", n, err)
		}
		both := make([]int64, n)
		if q.Mul(both[:1], both, 1, nil) != ErrShape {
			t.Fatal("rectangular alias")
		}
		checkRingsPanel(t, q, a, rng)
	}
}

func TestMergeRingsOwnership(t *testing.T) {
	a := []int64{
		-7, 1, 1, 0, 3,
		-7, 1, 1, 0, 3,
		-7, 0, 0, 0, 0,
		1, 1, 0, 4, 3,
		0, 0, 0, 0, 0,
	}
	p, err := CompileMerge(a, 5, 5, MergeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	q, err := p.Rings()
	if err != nil {
		t.Fatal(err)
	}
	clear(p.program.constants)
	clear(p.program.code)
	clear(p.program.in)
	clear(p.program.out)
	rng := rand.New(rand.NewPCG(193, 17))
	checkArithmetic(t, a, 5, 5, rng, q)
	checkRingsPanel(t, q, a, rng)
	x, y := make([]int64, 25), make([]int64, 25)
	w := make([]int64, q.WorkLenFor(5))
	if n := testing.AllocsPerRun(20, func() {
		if q.Mul(y, x, 5, w) != nil || q.MulTranspose(x, y, 5, w) != nil {
			panic("rings product")
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
}
