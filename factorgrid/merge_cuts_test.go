package factorgrid

import (
	"math/bits"
	"slices"
	"testing"
)

// Reference representation: a bit per value with two or more consumers.
// need[v] and out[i] are the sets of values directly read by that task.
type boundaryReference struct {
	products  int
	need, out []int
}

// Replay slots independently of unpackTape and encode. Raw inputs and
// zeros both have mask zero. Propagate masks through unshared arithmetic.
func boundaryReferenceProgram(t *testing.T, p *linearProgram) boundaryReference {
	t.Helper()
	slot := make([]int, max(1, p.work))
	pair := make([][2]int, len(p.code)+1)
	reads := make([]int, len(pair))
	read := func(k uint32) int {
		v := slot[k&linearIndex]
		reads[v]++
		return v
	}
	for j, e := range p.code {
		pair[j+1][0] = read(e.a)
		if e.to&linearProduct == 0 {
			pair[j+1][1] = read(e.b)
		}
		slot[e.to&linearIndex] = j + 1
	}
	r := boundaryReference{out: make([]int, len(p.out))}
	for i, k := range p.out {
		r.out[i] = read(k)
	}
	named := make([]int, len(pair))
	for _, product := range []bool{true, false} {
		for j, e := range p.code {
			if (e.to&linearProduct != 0) == product && reads[j+1] > 1 {
				if len(r.need) >= 16 {
					t.Fatal("reference graph too large")
				}
				named[j+1] = 1 << len(r.need)
				r.need = append(r.need, 0)
				if product {
					r.products++
				}
			}
		}
	}
	mask := make([]int, len(pair))
	for j, operands := range pair {
		x := mask[operands[0]] | mask[operands[1]]
		mask[j] = x
		if named[j] != 0 {
			r.need[bits.TrailingZeros(uint(named[j]))] = x
			mask[j] = named[j]
		}
	}
	for i, v := range r.out {
		r.out[i] = mask[v]
	}
	return r
}

// Enumerate all completed sets directly. Their intersection gives the
// mandatory work at a boundary. The intersection of the minimizers gives
// the latest optimal schedule. No flow network or lifetime formula is used.
func (r boundaryReference) check(t *testing.T, got MergeBoundaryCuts) {
	t.Helper()
	h, m := len(r.need), len(r.out)
	all := (1 << h) - 1
	future := make([]int, m+1)
	for i := m - 1; i >= 0; i-- {
		future[i] = future[i+1] | r.out[i]
	}
	if got.SharedProducts != r.products || got.Shared != h-r.products ||
		len(got.Minimum) != m+1 || len(got.First) != m+1 ||
		len(got.At) != h || len(got.Until) != h {
		t.Fatal("size", r, got)
	}

	past, previous := 0, 0
	first, at := make([]int, h), make([]int, h)
	for i := 0; i <= m; i++ {
		if i > 0 {
			past |= r.out[i-1]
		}
		must, meet, best := all, all, h+1
		live := func(done int) int {
			pending := future[i]
			for u, args := range r.need {
				if done>>u&1 == 0 {
					pending |= args
				} else if args&^done != 0 {
					return h + 1
				}
			}
			return bits.OnesCount(uint(done & pending))
		}
		for done := 0; done <= all; done++ {
			if past&^done != 0 {
				continue
			}
			c := live(done)
			if c > h {
				continue
			}
			must &= done
			if c < best {
				best, meet = c, done
			} else if c == best {
				meet &= done
			}
		}
		if previous&^meet != 0 || live(meet) != best ||
			got.Minimum[i] != best || got.First[i] != live(must) {
			t.Fatal("boundary", i, best, live(must), r, got)
		}
		for u := range h {
			if must>>u&1 != 0 && first[u] == 0 {
				first[u] = i
			}
			if meet>>u&1 != 0 && at[u] == 0 {
				at[u] = i
			}
		}
		previous = meet
	}

	eligible, advanced, detached := 0, 0, 0
	count := make([]int, m+1)
	for u := range h {
		last := 1
		for j, mask := range r.out {
			if mask>>u&1 != 0 {
				last = j + 1
			}
		}
		latestUse, firstUse := last, last
		same := false
		for v, mask := range r.need {
			if mask>>u&1 == 0 {
				continue
			}
			if at[u] > at[v] {
				t.Fatal("precedence", r, got)
			}
			latestUse = max(latestUse, at[v])
			firstUse = max(firstUse, first[v])
			same = same || at[u] == at[v]
		}
		if firstUse > last {
			eligible++
		}
		if at[u] < first[u] {
			advanced++
			if !same {
				detached++
			}
		}
		if got.At[u] != at[u] || got.Until[u] != latestUse || at[u] < 1 {
			t.Fatal("witness", u, at, latestUse, r, got)
		}
		for i := at[u]; i < latestUse; i++ {
			count[i]++
		}
	}
	if !slices.Equal(got.Minimum, count) || got.FirstLive != slices.Max(got.First) ||
		got.Live != slices.Max(count) || got.Advanced != advanced ||
		got.Detached != detached || got.Eligible != eligible {
		t.Fatal("counts", r, got, count, eligible, advanced, detached)
	}
}

func checkBoundaryCuts(t *testing.T, a []int64, m, n int, opt MergeOptions) MergeBoundaryCuts {
	t.Helper()
	p, err := CompileMerge(a, m, n, opt)
	if err != nil {
		t.Fatal(err)
	}
	z, err := p.BoundaryCuts()
	if err != nil {
		t.Fatal(err)
	}
	boundaryReferenceProgram(t, &p.program).check(t, z)
	f, err := p.FirstUse()
	if err != nil {
		t.Fatal(err)
	}
	b := f.Layout()
	if z.ByRows != opt.ByRows || z.FirstLive != b.Live ||
		z.Shared != b.Shared || z.SharedProducts != b.SharedProducts {
		t.Fatal("first use", a, m, n, opt, z, b)
	}
	return z
}

func TestMergeBoundaryCutsAllSmallMatrices(t *testing.T) {
	// All 3x4 binary matrices, both axes and two different trees.
	a := make([]int64, 12)
	for mask := range 1 << len(a) {
		for i := range a {
			a[i] = int64(mask >> i & 1)
		}
		for _, mode := range []MergeMode{MergeBalanced, MergePrefix} {
			for _, tr := range []bool{false, true} {
				checkBoundaryCuts(t, a, 3, 4, MergeOptions{Mode: mode, ByRows: tr})
			}
		}
	}
	// All 3x3 matrices over three symbols, including a signed product.
	a = a[:9]
	for code := range 19683 {
		v := code
		for i := range a {
			a[i] = [3]int64{0, 1, -7}[v%3]
			v /= 3
		}
		checkBoundaryCuts(t, a, 3, 3, MergeOptions{})
	}
}

func TestMergeBoundaryCutsAllSmallDAGs(t *testing.T) {
	// All three-value DAGs in a fixed topological order with four
	// labelled sinks. Include single users and reconvergence to test
	// the flow reduction on a wider class than actual merge programs.
	const h, m = 3, 4
	count, improved := 0, 0
	for mask := range 1 << (3 + m*h) {
		r := boundaryReference{need: []int{0, mask & 1, (mask >> 1) & 3}, out: make([]int, m)}
		d := mergeCutDAG{outputs: m, first: make([]int, h), direct: []int{1, 1, 1}}
		for i := range m {
			r.out[i] = (mask >> (3 + h*i)) & 7
			all := r.out[i]
			for u := h - 1; u >= 0; u-- {
				if r.out[i]>>u&1 != 0 {
					d.direct[u] = i + 1
				}
				if all>>u&1 != 0 {
					all |= r.need[u]
					if d.first[u] == 0 {
						d.first[u] = i + 1
					}
				}
			}
		}
		if slices.Contains(d.first, 0) {
			continue
		}
		for v, mask := range r.need {
			for u := range v {
				if mask>>u&1 != 0 {
					d.uses = append(d.uses, mergeCutUse{u, v})
				}
			}
		}
		z := d.solve()
		r.check(t, z)
		count++
		if !slices.Equal(z.First, z.Minimum) {
			improved++
		}
	}
	if count != 29295 || improved != 159 {
		t.Fatal("coverage", count, improved)
	}
}

func TestMergeBoundaryCutsEarly(t *testing.T) {
	// Two shared products feed a shared sum. The second output requires
	// one more slot under first use. Generating the sum then retires both
	// products. Reversing their direct use order tests residual rerouting.
	for _, a := range [][]int64{
		{2, 0, 0, -3, 2, -3, 2, -3},
		{0, -3, 2, 0, 2, -3, 2, -3},
	} {
		z := checkBoundaryCuts(t, a, 4, 2, MergeOptions{})
		if !slices.Equal(z.First, []int{0, 1, 2, 1, 0}) ||
			!slices.Equal(z.Minimum, []int{0, 1, 1, 1, 0}) ||
			z.SharedProducts != 2 || z.Shared != 1 || z.Advanced != 1 || z.Detached != 1 {
			t.Fatal(z)
		}
	}

	// Equal maxima do not imply that the first-use schedule is optimal
	// at every boundary. The trailing pair of products fixes both peaks.
	a := []int64{
		2, 0, 0, 0, 0, -3, 0, 0, 2, -3, 0, 0, 2, -3, 0, 0,
		0, 0, 4, 0, 0, 0, 0, 5, 0, 0, 4, 0, 0, 0, 0, 5,
	}
	z := checkBoundaryCuts(t, a, 8, 4, MergeOptions{})
	if z.Live != 2 || z.FirstLive != 2 || z.Minimum[2] != 1 || z.First[2] != 2 {
		t.Fatal(z)
	}

	// Advancing W = A+B+E would release A and B but also start E.
	// At the first boundary {A,B} and {W,E} tie. The latest witness
	// must choose the first option, not just any minimum cut.
	a = []int64{2, 1, 3, 0, 2, 0, 3, 5, 2, 0, 3, 5, 0, 0, 0, 5}
	z = checkBoundaryCuts(t, a, 4, 4, MergeOptions{})
	if z.Eligible != 2 || z.Advanced != 0 || !slices.Equal(z.First, z.Minimum) {
		t.Fatal(z)
	}

	// Two groups of four disjoint two-term sums, then two copies of
	// each group sum. There are no products to hide the improvement.
	a = make([]int64, 12*16)
	for i := range 8 {
		a[i*16+2*i], a[i*16+2*i+1] = 1, 1
	}
	for i := range 4 {
		for j := range 8 {
			a[(8+i)*16+8*(i/2)+j] = 1
		}
	}
	z = checkBoundaryCuts(t, a, 12, 16, MergeOptions{})
	if z.FirstLive != 8 || z.Live != 3 || z.Shared != 10 ||
		!slices.Equal(z.Minimum, []int{0, 1, 2, 2, 1, 2, 3, 3, 2, 2, 1, 1, 0}) {
		t.Fatal(z)
	}
}

// All four products feed every one of three shared sums. Calculating
// those sums before the second output lowers the boundary count to three,
// at the price of three standalone definitions.
func TestMergeBoundaryCutsNotWorkspace(t *testing.T) {
	a := make([]int64, 8*8)
	for i, c := range []int64{1, 2, 3, 3, 4, 4, 5, 5} {
		for j := range 4 {
			a[8*i+2*j], a[8*i+2*j+1] = 2, c
		}
	}
	z := checkBoundaryCuts(t, a, 8, 8, MergeOptions{})
	if z.SharedProducts != 4 || z.Shared != 3 || z.Advanced != 3 || z.Detached != 3 ||
		!slices.Equal(z.First, []int{0, 4, 4, 5, 4, 5, 4, 1, 0}) ||
		!slices.Equal(z.Minimum, []int{0, 4, 3, 3, 2, 2, 1, 1, 0}) {
		t.Fatal(z)
	}
}

func TestMergeBoundaryCutsShape(t *testing.T) {
	for _, p := range []*MergeTree{nil, new(MergeTree)} {
		if _, err := p.BoundaryCuts(); err != ErrShape {
			t.Fatal(err)
		}
	}
	// A reused raw input is always available. A repeated product here
	// is evaluated once and remains live across the intervening zero.
	a := []int64{1, 0, 1, 0, 0, -1 << 63, 0, 0, 0, -1 << 63}
	z := checkBoundaryCuts(t, a, 5, 2, MergeOptions{})
	if z.Shared != 0 || z.SharedProducts != 1 || z.Eligible != 0 ||
		!slices.Equal(z.Minimum, []int{0, 0, 0, 1, 1, 0}) {
		t.Fatal(z)
	}
}
