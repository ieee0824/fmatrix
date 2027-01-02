// Package depthplan schedules full-width bands of a dense product while
// preserving the partial sums of all rows already touched. It counts
// calls and panel words, not computation time or library-internal storage.
package depthplan

import (
	"math"
	"slices"
)

// Shape describes the product AFTER transforming the columns. Words
// includes the panels of expanded inputs and all live partial sums.
type Shape struct {
	Rows, Cols, Inner int
	Words             int64
}

// Band covers the next Rows rows with Calls nearly equal depth panels.
// Depth is the maximum number of terms in one of those panels.
type Band struct {
	Rows, Calls, Depth int
}

func (s Shape) possible() bool {
	m, l := int64(s.Rows), int64(s.Cols)
	if m < 1 || l < 1 || s.Inner < 1 || m > math.MaxInt32 || l > math.MaxInt32 || s.Inner > math.MaxInt32 {
		return false
	}
	// The last band must fit at least a single row of depth one.
	return s.Words >= m*l+l+1
}

type grid struct {
	Shape
	row, term int
}

func (s grid) fits() bool {
	if !s.possible() || s.row < 1 || s.term < 1 || s.Rows%s.row != 0 || s.Inner%s.term != 0 {
		return false
	}
	spare := s.Words - int64(s.Rows)*int64(s.Cols)
	return spare/(int64(s.Cols)+int64(s.row)) >= int64(s.term)
}

// Given a prefix of rows, add one band using a call budget.
// The new prefix before clamping is
// floor((Words + (done-Cols)*p)/(p+Cols)), rounded down again to
// a whole number of row units. Depth p is rounded up to a term unit.
// It is nondecreasing in done. Calculation by differences keeps the
// intermediate values in int64, including on a 32-bit host.
func (s grid) reach(done, p int) int {
	free := s.Words - int64(s.Cols)*(int64(done)+int64(p))
	if free <= 0 {
		return done
	}
	extra := free / (int64(p) + int64(s.Cols))
	return done + int(min(extra, int64(s.Rows-done)))/s.row*s.row
}

func (s grid) extend(done []int, n int) (best, calls int) {
	// For each distinct p only the least number of calls can help.
	// ceil(K/j) = 1+floor((K-1)/j) has at most 2 sqrt(K)+1 values.
	units := s.Inner / s.term
	for j := 1; j <= n; {
		p := 1 + (units-1)/j
		if a := s.reach(done[n-j], p*s.term); a > best {
			best, calls = a, j
			if a == s.Rows {
				break
			}
		}
		if p == 1 {
			break
		}
		j = 1 + (units-1)/(p-1)
	}
	return
}

func (s Shape) band(h, n int) Band {
	return Band{h, n, 1 + (s.Inner-1)/n}
}

func (s grid) band(h, n int) Band {
	return Band{h, n, (1 + (s.Inner/s.term-1)/n) * s.term}
}

// Shortest returns a minimum-call full-width partition. It permits a
// different number of rows and calls in each band. For N calls it uses
// O(N sqrt(Inner)) arithmetic operations and O(N) auxiliary memory.
// Invalid or infeasible dimensions return nil.
func (s Shape) Shortest() []Band { return s.ShortestOn(1, 1) }

// ShortestOn restricts every band height and panel depth to multiples
// of row and term, respectively. Both dimensions must divide exactly.
func (v Shape) ShortestOn(row, term int) []Band {
	s := grid{v, row, term}
	if !s.fits() {
		return nil
	}
	done, last := []int{0}, []int{0}
	for n := 1; ; n++ {
		a, j := s.extend(done, n)
		done, last = append(done, a), append(last, j)
		if a == s.Rows {
			break
		}
	}
	var p []Band
	for n := len(done) - 1; n > 0; {
		j := last[n]
		p = append(p, s.band(done[n]-done[n-j], j))
		n -= j
	}
	slices.Reverse(p)
	return p
}

// FewestBands minimizes the number of full right-input expansions among
// full-width schedules with at most budget calls. Each band consumes
// every right entry once. No input panel is kept between bands.
// It returns nil if no such partition exists. With b bands and an
// n-call budget, the time is O(b n sqrt(Inner)) and space O(b n).
func (s Shape) FewestBands(budget int) []Band { return s.FewestOn(budget, 1, 1) }

// FewestOn uses the same divisibility constraints as ShortestOn.
func (v Shape) FewestOn(budget, row, term int) []Band {
	s := grid{v, row, term}
	if !s.fits() || budget < 1 {
		return nil
	}
	// A single band may already attain the optimum.
	free := s.Words - int64(s.Rows)*int64(s.Cols)
	d := int(min(int64(s.Inner), free/(int64(s.Rows)+int64(s.Cols)))) / term * term
	if d > 0 {
		if n := 1 + (s.Inner-1)/d; n <= budget {
			return []Band{s.band(s.Rows, n)}
		}
	}
	// One row unit at a time always fits, and more calls cannot improve
	// this bound on the budget.
	budget = int(min(int64(budget), int64(s.Rows/row)*int64(s.Inner/term)))
	done := [][]int{make([]int, budget+1)}
	var last [][]int
	for b := 1; b <= min(s.Rows/row, budget); b++ {
		line, tail := make([]int, budget+1), make([]int, budget+1)
		for n := 1; n <= budget; n++ {
			a, j := s.extend(done[b-1], n)
			line[n], tail[n] = a, j
			if a != s.Rows {
				continue
			}
			out := make([]Band, b)
			for i := b - 1; i >= 0; i-- {
				before := done[i][n-j]
				out[i] = s.band(a-before, j)
				n, a = n-j, before
				if i > 0 {
					j = last[i-1][n]
				}
			}
			return out
		}
		done = append(done, line)
		last = append(last, tail)
	}
	return nil
}

// Calls counts the product calls in a schedule.
func Calls(p []Band) (n int) {
	for _, b := range p {
		n += b.Calls
	}
	return
}
