package rowfrontier

import (
	"math/rand/v2"
	"slices"

	"fmatrix/internal/roworder"
)

// Reconnection retains exactly one visit per row. A successful certificate
// applies to this schedule, independently of how the cuts were chosen.
type Reconnection struct {
	Plan               roworder.Plan
	Cost               Cost
	Attempts, Accepted int
	Certified          bool
}

// An index is a position in the current order. Both orientations include
// all rows between first and last, inclusive.
type piece struct {
	first, last, step int
	saved             int64
}

type reconnect struct {
	rows    [][]uint16
	order   []int
	rng     *rand.Rand
	parts   []piece
	between []int64
	score   []int64
	parent  []int8
}

func newReconnect(rows [][]uint16, n int, seed uint64) *reconnect {
	if n < 1 || n > 8 || n > len(rows) {
		panic("rowfrontier: invalid number of pieces")
	}
	size := 2 * n * (1 << n)
	return &reconnect{rows: rows, order: make([]int, len(rows)), rng: rand.New(rand.NewPCG(20261226, seed)),
		parts: make([]piece, 2*n), between: make([]int64, 4*n*n),
		score: make([]int64, size), parent: make([]int8, size)}
}

func (s *reconnect) visit(plan roworder.Plan) {
	for i, v := range plan.Visits {
		s.order[i] = v.Row
	}
}

func (s *reconnect) gains(i, j int) (int64, int64) {
	a, b := s.rows[s.order[i]], s.rows[s.order[j]]
	x, y := roworder.Changes(a, b)
	return int64(max(0, len(b)-x-y)), int64(max(0, len(a)-x-y))
}

func (s *reconnect) gain(i, j int) int64 {
	g, _ := s.gains(i, j)
	return g
}

// partition computes both internal costs. Starts inside a piece are free
// to change when the piece is reversed.
func (s *reconnect) partition(cuts []int) {
	if len(s.parts) != 2*(len(cuts)+1) {
		panic("rowfrontier: missing cut")
	}
	left := 0
	for i := range len(cuts) + 1 {
		right := len(s.order) - 1
		if i < len(cuts) {
			right = cuts[i] - 1
		}
		if right < left || right >= len(s.order) {
			panic("rowfrontier: invalid cut")
		}
		a, b := piece{left, right, 1, 0}, piece{right, left, -1, 0}
		for k := left; k < right; k++ {
			up, down := s.gains(k, k+1)
			a.saved += up
			b.saved += down
		}
		s.parts[2*i], s.parts[2*i+1] = a, b
		left = right + 1
	}
	for i, p := range s.parts {
		for j, q := range s.parts {
			if i/2 != j/2 {
				s.between[i*len(s.parts)+j] = s.gain(p.last, q.first) + q.saved
			}
		}
	}
}

// solve returns the best reference count achievable by permuting and
// reversing these pieces. The starting cost is implicit in total.
func (s *reconnect) solve(cuts []int, total int64) roworder.Plan {
	s.partition(cuts)
	n := len(s.parts)
	last := (1 << (n / 2)) - 1
	for i := range s.score {
		s.score[i] = -1
	}
	for i, p := range s.parts {
		pos := (1<<(i/2))*n + i
		s.score[pos] = p.saved
		s.parent[pos] = -1
	}
	for mask := 1; mask < last; mask++ {
		for i := range n {
			before := s.score[mask*n+i]
			if before < 0 {
				continue
			}
			for j := range n {
				bit := 1 << (j / 2)
				if mask&bit != 0 {
					continue
				}
				k := (mask|bit)*n + j
				if v := before + s.between[i*n+j]; v > s.score[k] {
					s.score[k], s.parent[k] = v, int8(i)
				}
			}
		}
	}
	end := 0
	for j := 1; j < n; j++ {
		if s.score[last*n+j] > s.score[last*n+end] {
			end = j
		}
	}
	out := roworder.Plan{Visits: make([]roworder.Visit, len(s.order)),
		Reads: total - s.score[last*n+end]}
	offset := len(s.order)
	for mask := last; mask != 0; {
		p := s.parts[end]
		prior := int(s.parent[mask*n+end])
		mask ^= 1 << (end / 2)
		for i := p.last; ; i -= p.step {
			offset--
			v := roworder.Visit{Row: s.order[i]}
			if i != p.first {
				v.Start = s.gain(i-p.step, i) == 0
			} else {
				v.Start = prior < 0 || s.gain(s.parts[prior].last, i) == 0
			}
			out.Visits[offset] = v
			if i == p.first {
				break
			}
		}
		end = prior
	}
	if offset != 0 || end != -1 {
		panic("rowfrontier: inconsistent traceback")
	}
	return out
}

// guidedCuts exposes one end of a costly link. Prefer a second cut whose
// old link can be replaced with a better connection to this end. Continue
// the search from the other, newly exposed end. The DP is free to choose
// a completely different arrangement of the resulting pieces.
func (s *reconnect) guidedCuts(n int) []int {
	if n == 0 {
		return nil
	}
	m := len(s.order)
	saved := make([]int64, m)
	for i := 1; i < m; i++ {
		saved[i] = s.gain(i-1, i)
	}
	a, b := 1+s.rng.IntN(m-1), 1+s.rng.IntN(m-1)
	cost := func(i int) int64 { return int64(len(s.rows[s.order[i]])) - saved[i] }
	if cost(b) > cost(a) {
		a = b
	}
	cuts := []int{a}
	used := make([]bool, m)
	used[a] = true
	tip := a - s.rng.IntN(2)
	for len(cuts) < n {
		var best int64
		ties, chosen, next := 0, 0, 0
		for i := 1; i < m; i++ {
			if used[i] {
				continue
			}
			for j := i - 1; j <= i; j++ {
				if tip == j {
					continue
				}
				x, y := s.gains(tip, j)
				score := max(x, y) - saved[i]
				if ties == 0 || score > best {
					ties = 0
					best = score
				}
				if score == best {
					ties++
					if ties == 1 || s.rng.IntN(ties) == 0 {
						chosen, next = i, 2*i-1-j
					}
				}
			}
		}
		if chosen == 0 {
			panic("rowfrontier: could not choose cut")
		}
		cuts = append(cuts, chosen)
		used[chosen] = true
		tip = next
	}
	slices.Sort(cuts)
	return cuts
}

// Reconnect changes only the order and starts. A false result means the
// supplied lower bounds proved no simultaneous ratio for this candidate.
func Reconnect(rows [][]uint16, initial roworder.Plan, lower Cost, attempts int, guided bool, seed uint64) Reconnection {
	if attempts < 0 {
		panic("rowfrontier: negative attempt budget")
	}
	x := Reconnection{Plan: initial, Cost: Count(rows, initial)}
	x.Certified = lower.Covers(x.Cost)
	if len(rows) < 2 || x.Certified || attempts == 0 {
		return x
	}
	var total int64
	for _, row := range rows {
		total += int64(len(row))
	}
	n := min(8, len(rows))
	s := newReconnect(rows, n, seed)
	s.visit(initial)
	for x.Attempts < attempts && !x.Certified {
		x.Attempts++
		var cuts []int
		if guided {
			cuts = s.guidedCuts(n - 1)
		} else {
			cuts = s.rng.Perm(len(rows) - 1)[:n-1]
			for i := range cuts {
				cuts[i]++
			}
			slices.Sort(cuts)
		}
		p := s.solve(cuts, total)
		if p.Reads < x.Cost.Reads {
			x.Plan = p
			x.Cost = Count(rows, p)
			x.Certified = lower.Covers(x.Cost)
			x.Accepted++
			s.visit(p)
		}
	}
	return x
}
