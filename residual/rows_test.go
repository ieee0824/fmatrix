package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate all legal next rows from each reachable subset. A live row
// has been evaluated and has one or more pending children. This solver
// permits arbitrary interleavings between branches.
func bruteSpace(parent []int32, noAlias int) int {
	m := len(parent)
	children := make([]int, m+1)
	for i, p := range parent {
		children[p] |= 1 << i
	}
	best := make([]int, 1<<m)
	for s := 1; s < len(best); s++ {
		best[s] = m + 1
	}
	for done := 0; done < len(best)-1; done++ {
		if best[done] > m {
			continue
		}
		live := 0
		for v := 1; v <= m; v++ {
			if done&(1<<(v-1)) != 0 && children[v]&^done != 0 {
				live++
			}
		}
		for i, p := range parent {
			if done&(1<<i) != 0 || p > 0 && done&(1<<(p-1)) == 0 {
				continue
			}
			next := done | 1<<i
			count := live + 1
			if p != 0 && children[p]&^next == 0 && noAlias&(1<<i) == 0 {
				count--
			}
			best[next] = min(best[next], max(best[done], count))
		}
	}
	return best[len(best)-1]
}

func TestLiveRowsExhaustive(t *testing.T) {
	cases := 0
	for m := 1; m <= 6; m++ {
		parent := make([]int32, m)
		for code := 0; ; code++ {
			x := code
			for j := range m {
				parent[j] = int32(x % (j + 1))
				x /= j + 1
			}
			if x != 0 {
				break
			}
			for noAlias := 0; noAlias < 1<<m; noAlias += 2 {
				// An ideal path of two right columns. Only the nonzero
				// counts are needed by the scheduler.
				p := &Plan{m: m, n: 2, reset: []uint64{1}}
				p.stats.ColLinks = 1
				p.left.parent = parent
				p.left.offset = make([]uint32, m+1)
				for j := range m {
					p.left.offset[j+1] = p.left.offset[j] + 1
					if noAlias&(1<<j) != 0 {
						p.left.offset[j+1] += 2
					}
				}
				q := p.Rows()
				want := bruteSpace(parent, noAlias)
				if q.LiveRows() != want || len(q.steps) != 0 && len(q.steps) != m {
					t.Fatalf("parents %v mask %b got %d want %d", parent, noAlias, q.LiveRows(), want)
				}
				for _, s := range q.steps {
					if int(s.dst) >= want || int(s.src) >= want {
						t.Fatal("slot above optimum")
					}
				}
				cases++
			}
		}
	}
	t.Logf("checked %d forests with overwrite constraints", cases)
}

func TestRowScheduleSigned(t *testing.T) {
	rng := rand.New(rand.NewPCG(33, 129))
	for trial := range 130 {
		m, k, n := 1+rng.IntN(72), 1+rng.IntN(6), 1+rng.IntN(78)
		f := forest{parent: make([]int32, m)}
		order := rng.Perm(m)
		for j, v := range order {
			f.order = append(f.order, uint32(v))
			if j > 0 && rng.IntN(8) > 0 {
				f.parent[v] = int32(order[rng.IntN(j)]+1) * int32(1-2*rng.IntN(2))
			}
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(rng.IntN(7) - 3)
		}
		for i := range b {
			b[i] = float32(rng.IntN(9) - 4)
		}
		q := must(t, a, b, m, k, n, Options{ColSpan: []int{0, 3, 1}[trial%3]})
		p := encode(a, b, m, k, n, f, q.right.forest)
		checkPlan(t, p, a, b, true)
		rows := p.Rows()
		if rows.IndexBytes() != 0 && rows.IndexBytes() != int64(8*m) {
			t.Fatal("schedule size")
		}
		seen := make([]bool, m)
		buf := make([]float32, rows.BufferLen()+1)
		buf[len(buf)-1] = 123
		marks := make([]uint64, rows.ScratchWords())
		if !rows.Visit(buf, marks, func(i int, x []float32) bool {
			link := f.parent[i]
			if len(x) != n || cap(x) != n || seen[i] || link != 0 && !seen[max(link, -link)-1] {
				t.Fatal("invalid order")
			}
			seen[i] = true
			return true
		}) || slices.Contains(seen, false) || buf[len(buf)-1] != 123 {
			t.Fatal("short traversal or buffer overrun")
		}
	}
}

func TestStreamSpace(t *testing.T) {
	const m, k, n = 110000, 3, 129
	p, err := FromChanges(m, k, n, []Change{{0, 1, 1}, {701, 2, 2}}, []Change{{3, 1, 3}, {80, 2, 1}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(p *Plan, want int, linear bool) {
		r := p.Rows()
		if r.LiveRows() != want || (r.IndexBytes() == 0) != linear {
			t.Fatal("unexpected capacity", r.LiveRows(), r.IndexBytes())
		}
		buf, marks := make([]float32, r.BufferLen()), make([]uint64, r.ScratchWords())
		cnt := 0
		if r.Visit(buf, marks, func(i int, x []float32) bool { cnt++; return cnt != 5 }) || cnt != 5 {
			t.Fatal("early stop")
		}
		for _, bad := range []bool{false, true} {
			if bad && len(marks) == 0 {
				continue
			}
			func() {
				defer func() {
					if recover() != ErrShape {
						t.Fatal("undersized output accepted")
					}
				}()
				if bad {
					r.Visit(buf, marks[:len(marks)-1], nil)
				} else {
					r.Visit(buf[:len(buf)-1], marks, nil)
				}
			}()
		}
	}
	check(p, 1, true)
	wide, err := FromChanges(m, k, n, []Change{{2, 0, 1}, {2, 1, 1}, {2, 2, 1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(wide, 2, true)
	// A very long arm and a second child at its end force a general
	// schedule, without recursion or a call stack growing with m.
	p.left.parent[m-1] = m - 2
	check(p, 2, false)
}
