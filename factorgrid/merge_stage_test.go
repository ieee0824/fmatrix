package factorgrid

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

// Enumerate every cut of the private tree of each shared root. If a
// gate is kept binary, all references below it have to be available
// before the start of the group. No sorting by dependency is used.
func bruteStage(a *tapeGraph, limit, price int) stageValue {
	base := 1 + a.inputs + len(a.products)
	rank := make([]int, len(a.gates))
	var roots []int
	for i, x := range a.gates {
		if x.uses > 1 {
			roots = append(roots, i)
			rank[i] = len(roots)
		}
	}
	var early func(int, int) bool
	early = func(v, first int) bool {
		if v < base {
			return true
		}
		i := v - base
		if rank[i] != 0 {
			return rank[i] <= first
		}
		x := a.gates[i]
		return early(x.x, first) && early(x.y, first)
	}
	var cuts func(int, int) []int
	cuts = func(v, first int) []int {
		if v < base || rank[v-base] != 0 {
			return []int{1}
		}
		var widths []int
		if early(v, first) {
			widths = append(widths, 1)
		}
		x := a.gates[v-base]
		left, right := cuts(x.x, first), cuts(x.y, first)
		for _, u := range left {
			for _, w := range right {
				if u+w <= limit {
					widths = append(widths, u+w)
				}
			}
		}
		return widths
	}
	var best stageValue
	var step func(int, stageValue)
	step = func(start int, x stageValue) {
		if start == len(roots) {
			if x.better(best) {
				best = x
			}
			return
		}
		step(start+1, x)
		possible := map[int]bool{}
		for j := start; j < len(roots); j++ {
			v := a.gates[roots[j]]
			left, right := cuts(v.x, start), cuts(v.y, start)
			next := map[int]bool{}
			for _, l := range left {
				for _, r := range right {
					k := l + r
					if k >= 3 && k <= limit && (j == start || possible[k]) {
						next[k] = true
					}
				}
			}
			if len(next) == 0 {
				return
			}
			possible = next
			for k := range possible {
				u := x
				d := int64((k - 2) * (j - start + 1))
				u.expanded += d
				u.score += d - int64(price)
				u.groups++
				step(j+1, u)
			}
		}
	}
	step(0, stageValue{})
	return best
}

func TestMergeStageDependency(t *testing.T) {
	for _, direct := range []bool{false, true} {
		q := 6
		if direct {
			q--
		}
		n := q + 2
		a := make([]int64, 4*n)
		for i, end := range []int{3, q, n, n} {
			for j := 0; j < end; j++ {
				a[i*n+j] = 1
			}
		}
		p, e := CompileMerge(a, 4, n, MergeOptions{Mode: MergePrefix})
		if e != nil {
			t.Fatal(e)
		}
		x, z, e := p.StageTape(3, 2, 4)
		if e != nil {
			t.Fatal(e)
		}
		// The second sum may need one hidden reference to the first.
		// A single batch of three gives a positive saving only without it.
		want := int64(0)
		if direct {
			want++
		}
		if z.Outputs.Cost-z.Cost != want || z.Expanded != 2+int(want) {
			t.Fatal(direct, z)
		}
		rng := rand.New(rand.NewPCG(155, 922))
		checkArithmetic(t, a, 4, n, rng, x)
		checkTapePanel(t, a, 4, n, x, rng)
		ys, bs, ws := make([]int64, 16), make([]int64, n*4), make([]int64, x.WorkLenFor(4))
		if v := testing.AllocsPerRun(20, func() {
			if x.Mul(ys, bs, 4, ws) != nil || x.MulTranspose(bs, ys, 4, ws) != nil {
				panic("shape")
			}
		}); v != 0 {
			t.Fatal("allocations", v)
		}
	}
}

func TestMergeStageOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(1908, 519))
	checked := 0
	for it := range 240 {
		m, n := 2+rng.IntN(7), 2+rng.IntN(7)
		if it%4 == 0 {
			m = n
		}
		a := make([]int64, m*n)
		for j := range a {
			switch it % 6 {
			case 0:
				if j/n%2 != 0 {
					a[j] = int64(rng.Uint64())
				}
			case 1, 2:
				if j/n%2 != 0 {
					a[j] = a[j-n]
				} else {
					a[j] = int64(rng.IntN(7) - 3)
				}
			default:
				a[j] = int64(rng.IntN(2))
			}
		}
		for _, tr := range []bool{false, true} {
			mode := []MergeMode{MergeBalanced, MergeIntervals, MergePrefix, MergeGuarded}[it%4]
			p, e := CompileMerge(a, m, n, MergeOptions{Mode: mode, ByRows: tr})
			if e != nil {
				t.Fatal(e)
			}
			g := unpackTape(&p.program)
			for _, maxTerms := range []int{1, 3, 4, 0} {
				limit := maxTerms
				if limit == 0 {
					limit = linearMax
				}
				for _, price := range []int{0, 1, 2, 6} {
					q, z, e := p.StageTape(maxTerms, price, 4)
					if e != nil {
						t.Fatal(e)
					}
					b := bruteStage(&g, limit, price)
					if z.Groups > 0 {
						checked++
					}
					v := q.Layout()
					if z.Outputs.Cost-z.Cost != b.score || int64(z.Expanded) != b.expanded || z.Groups != b.groups || z.Trials > len(g.gates) ||
						z.Outputs.Expanded+z.Expanded+v.Named != len(g.gates) || v.Mode != MergeStageTape || v.Headers != 0 ||
						q.Stats().Additions != p.Stats().Additions || q.TransposeStats().Additions != p.TransposeStats().Additions ||
						q.Stats().Multiplies != p.Stats().Multiplies || q.RetainedBytes() <= uint64(q.Stats().IndexBytes) {
						t.Fatal(m, n, tr, maxTerms, price, z, b, v)
					}
					checkArithmetic(t, a, m, n, rng, q)
					checkTapePanel(t, a, m, n, q, rng)
					if maxTerms == 0 && price == 6 {
						alt, e := p.Tape(MergeStageTape)
						if e != nil || !reflect.DeepEqual(q, alt) {
							t.Fatal("default", e)
						}
					}
				}
			}
		}
	}
	if checked < 100 {
		t.Fatal("too few grouped sums", checked)
	}
}

func TestMergeStageLimits(t *testing.T) {
	p, e := CompileMerge([]int64{0}, 1, 1, MergeOptions{})
	if e != nil {
		t.Fatal(e)
	}
	for _, b := range [][3]int{{-1, 6, 4}, {0, -1, 4}, {0, 6, -1}, {0, linearMax + 1, 4}, {0, 6, linearMax + 1}} {
		if _, _, e := p.StageTape(b[0], b[1], b[2]); e != ErrShape {
			t.Fatal(b, e)
		}
	}
	if _, e := (*MergeTree)(nil).Tape(MergeStageTape); e != ErrShape {
		t.Fatal(e)
	}
	if _, _, e := new(MergeTree).StageTape(0, 6, 4); e != ErrShape {
		t.Fatal(e)
	}
}
