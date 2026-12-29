//go:build exhaustive

package productgrid

import (
	"math/bits"
	"slices"
	"testing"
)

// Finite lower bounds for exactly two specific four-input integer
// circuits. Directions are projective, so an arbitrary constant
// scaling of any existing signal is allowed during the search.
type four [4]int
type primitive struct {
	i, j int
	a, b int
}
type planeSearch struct {
	p                         int
	inv                       []int
	targets                   [4]four
	rows                      [4]four
	basis                     [4]four
	seen                      map[[3]four]bool
	successes, graphs, parity int
	hist                      [15]int
}

func (s *planeSearch) norm(x four) (four, int) {
	for _, a := range x {
		if a%s.p == 0 {
			continue
		}
		d := s.inv[a%s.p]
		for j := range x {
			x[j] = x[j] * d % s.p
		}
		return x, d
	}
	panic("zero combination")
}
func (s *planeSearch) line(x, y four, c int) (four, int) {
	for j := range x {
		x[j] += c * y[j]
	}
	return s.norm(x)
}
func (s *planeSearch) visit(aux [3]four, h int) {
	slices.SortFunc(aux[:h], func(a, b four) int { return slices.Compare(a[:], b[:]) })
	if s.seen[aux] {
		return
	}
	s.seen[aux] = true
	// Saturate available target directions. Later, parent choices
	// will be enumerated independently of this schedule.
	var buf [11]four
	copy(buf[:], s.basis[:])
	copy(buf[4:], aux[:h])
	current := buf[:4+h]
	var offered []four
	for i := 1; i < len(current); i++ {
		for _, v := range current[:i] {
			for t := 1; t < s.p; t++ {
				z, _ := s.line(current[i], v, t)
				if slices.Contains(current, z) {
					continue
				}
				if slices.Contains(s.targets[:], z) {
					current = append(current, z)
				} else if h < 3 {
					offered = append(offered, z)
				}
			}
		}
	}
	if len(current) == 8+h {
		if h < 3 {
			panic("a cheaper additive circuit exists")
		}
		s.successes++
		s.parents(aux)
		return
	}
	if h == 3 {
		return
	}
	// The final helper must make at least one new target available
	// using one previously available direction. Test the same line
	// starting from the target so proportional copies are covered.
	var useful map[four]bool
	if h == 2 {
		useful = make(map[four]bool)
		for _, y := range s.targets {
			if slices.Contains(current, y) {
				continue
			}
			for _, x := range current {
				for c := 1; c < s.p; c++ {
					z, _ := s.line(x, y, c)
					useful[z] = true
				}
			}
		}
	}
	for _, z := range offered {
		if h == 2 && !useful[z] {
			continue
		}
		v := aux
		v[h] = z
		s.visit(v, h+1)
	}
}
func (s *planeSearch) parents(aux [3]four) {
	var all [11]four
	copy(all[:4], s.basis[:])
	copy(all[4:], aux[:])
	copy(all[7:], s.targets[:])
	var choices [11][]primitive
	for i := range all {
		for j := 0; j < i; j++ {
			for c := 1; c < s.p; c++ {
				z, k := s.line(all[i], all[j], c)
				if d := slices.Index(all[:], z); d >= 4 {
					choices[d] = append(choices[d], primitive{i, j, k, c * k % s.p})
				}
			}
		}
	}
	var chosen [11]primitive
	var dfs func(int)
	dfs = func(h int) {
		if h < 11 {
			for _, op := range choices[h] {
				chosen[h] = op
				dfs(h + 1)
			}
			return
		}
		// Acyclic choices only. Test the seven additions in topological order.
		var order [7]int
		seen := 15
		for i := range order {
			l := seen
			for k := 4; k < 11; k++ {
				op := chosen[k]
				if seen>>k&1 == 0 && seen>>op.i&1 != 0 && seen>>op.j&1 != 0 {
					order[i] = k
					seen |= 1 << k
					break
				}
			}
			if l == seen {
				return
			}
		}
		s.graphs++
		if s.p == 7 {
			s.hist[s.minScales(chosen)]++
		} else if s.canBeOdd(chosen, order) {
			s.parity++
		}
	}
	dfs(4)
}

// Each primitive output has an integer coefficient 1, so it cannot
// require a final integer multiplier except a sign. Count distinct
// scales of each direction up to sign, not individual edge uses.
func (s *planeSearch) minScales(ops [11]primitive) int {
	cls := func(x int) int { z := x % s.p; return min(z, s.p-z) }
	best := 15
	for c := range 27 {
		a := [11]int{1, 1, 1, 1, 1 + c%3, 1 + c/3%3, 1 + c/9}
		for k, r := range s.rows {
			a[k+7] = cls(r[0])
		}
		var required [11]uint
		for i, m := range a {
			required[i] = 1 << m
		}
		for k := 4; k < 11; k++ {
			o := ops[k]
			required[o.i] |= 1 << cls(a[k]*o.a)
			required[o.j] |= 1 << cls(a[k]*o.b)
		}
		cost := 0
		for _, r := range required {
			cost += bits.OnesCount(r) - 1
		}
		best = min(cost, best)
	}
	return best
}

// Relax every edge independently to 0 or 1 modulo 2. This test
// only uses the graph, not the other reduction's coefficients.
func (s *planeSearch) canBeOdd(ops [11]primitive, order [7]int) bool {
	a := [11]int{1, 2, 4, 8}
	for i, r := range s.rows {
		for j, x := range r {
			a[i+7] |= (x & 1) << j
		}
	}
	var visit func(int) bool
	visit = func(i int) bool {
		if i == 7 {
			return true
		}
		k := order[i]
		o := ops[k]
		u, v := a[o.i], a[o.j]
		for _, x := range [4]int{0, u, v, u ^ v} {
			if k >= 7 && a[k] != x {
				continue
			}
			a[k] = x
			if visit(i + 1) {
				return true
			}
		}
		return false
	}
	return visit(0)
}

func TestSevenAdditions(t *testing.T) {
	for _, r := range []int{2, 3} {
		p := 7
		if r == 3 {
			p = 17
		}
		s := planeSearch{p: p, inv: make([]int, p), seen: map[[3]four]bool{}}
		for i := 1; i < p; i++ {
			for j := 1; j < p; j++ {
				if i*j%p == 1 {
					s.inv[i] = j
				}
			}
		}
		for i := range 4 {
			s.basis[i][i] = 1
			for j := range 4 {
				s.rows[i][j] = four{2 * r, 2, r, 1}[i^j]
			}
			s.targets[i], _ = s.norm(s.rows[i])
		}
		s.visit([3]four{}, 0)
		t.Log(2, r, p, len(s.seen), s.successes, s.graphs, s.parity, s.hist)
		want := [15]int{6: 186, 7: 268, 8: 104}
		if p == 7 && (s.successes != 134 || s.graphs != 558 || s.hist != want) {
			t.Fatal("equal factors")
		}
		if p == 17 && (s.successes != 16 || s.graphs != 16 || s.parity != 0) {
			t.Fatal("unequal factors")
		}
	}
}
