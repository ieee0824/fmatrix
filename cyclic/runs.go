package cyclic

import (
	"errors"
	"math"
	"unsafe"
)

var ErrPattern = errors.New("cyclic: run ends must increase from zero to a divisor of k")

// Run assigns Value up to, but not including, End. The start is zero
// for the first run and the preceding End otherwise.
type Run struct {
	End, Value int32
}

// Pattern describes a periodic row or column. Its period p is the
// final End and must divide the inner dimension k. At position i look
// up (Step*i + Offset) mod p in Runs. Any number of distinct values
// and any signed step (including zero) are allowed.
type Pattern struct {
	Step, Offset int32
	Runs         []Run
}

// Earlier levels end at the sorted boundaries cuts[lo:hi].
// There are no unreachable runs.
type runSignal struct {
	period, step, offset uint32
	last                 int32
	total                int64
	lo, hi               int
}

// RunFamily owns the normalized descriptions of one input matrix.
// Its backing arrays are immutable after construction.
type RunFamily struct {
	k       uint32
	left    bool
	peak    int64
	maxCuts int
	items   []runSignal
	cuts    []Run
}

// NewRunLeft prepares one compressed pattern per row of an m by k matrix.
func NewRunLeft(k int, rows []Pattern) (*RunFamily, error) {
	return runFamily(k, rows, true)
}

// NewRunRight prepares one compressed pattern per column of a k by n matrix.
func NewRunRight(k int, cols []Pattern) (*RunFamily, error) {
	return runFamily(k, cols, false)
}

// Bytes counts the two retained arrays, excluding the RunFamily header.
func (f *RunFamily) Bytes() int64 {
	return int64(cap(f.items))*int64(unsafe.Sizeof(runSignal{})) +
		int64(cap(f.cuts))*int64(unsafe.Sizeof(Run{}))
}

func runFamily(k int, src []Pattern, left bool) (*RunFamily, error) {
	if !dimension(k) || !dimension(len(src)) {
		return nil, ErrShape
	}
	f := &RunFamily{k: uint32(k), left: left, items: make([]runSignal, len(src))}
	count := 0
	for i, x := range src {
		if len(x.Runs) == 0 {
			return nil, ErrPattern
		}
		p := x.Runs[len(x.Runs)-1].End
		if p <= 0 || k%int(p) != 0 {
			return nil, ErrPattern
		}
		m := uint32(p)
		a, b := residue(x.Step, m), residue(x.Offset, m)
		g, inv := reduction(a, m)
		s := runSignal{period: m / g, lo: count}
		n, peak, valid := compress(&s, x.Runs, g, b%g, nil)
		if !valid {
			return nil, ErrPattern
		}
		if n > math.MaxInt-count {
			return nil, ErrShape
		}
		count += n
		s.hi = count
		if n == 0 {
			s.period, s.total = 1, int64(s.last)
		} else if left {
			s.step, s.offset = inv, negative(productMod(inv, b/g, s.period), s.period)
		} else {
			s.step, s.offset = a/g, b/g
		}
		f.peak = max(f.peak, peak)
		f.items[i] = s
		f.maxCuts = max(f.maxCuts, n)
	}
	// Only allocate reachable boundaries. A long list may normalize
	// to a single constant and need no entries at all.
	f.cuts = make([]Run, count)
	for i, s := range f.items {
		if s.lo == s.hi {
			continue
		}
		x := src[i]
		p := uint32(x.Runs[len(x.Runs)-1].End)
		g := p / s.period
		compress(&s, x.Runs, g, residue(x.Offset, p)%g, f.cuts[s.lo:s.hi])
	}
	return f, nil
}

// For each boundary count positions in [0,End) congruent to r mod g.
// Unreachable runs contribute neither boundaries nor amplitude bounds.
func compress(s *runSignal, runs []Run, g, r uint32, dst []Run) (n int, peak int64, valid bool) {
	var prev int32
	var from uint32
	s.total = 0
	for _, x := range runs {
		if x.End <= prev {
			return 0, 0, false
		}
		prev = x.End
		end := (uint32(x.End) + g - 1 - r) / g
		if from == end {
			continue
		}
		if from != 0 && s.last != x.Value {
			if dst != nil {
				dst[n] = Run{int32(from), s.last}
			}
			n++
		}
		peak = max(peak, magnitude(x.Value))
		s.last = x.Value
		s.total += int64(end-from) * int64(x.Value)
		from = end
	}
	return n, peak, true
}

// RunPlan holds references to two prepared matrices.
type RunPlan struct{ a, b *RunFamily }

// PrepareRuns checks dimensions and the same sufficient signed bound as Prepare.
func PrepareRuns(a, b *RunFamily) (RunPlan, error) {
	if a == nil || b == nil || !a.left || b.left || a.k == 0 || a.k != b.k {
		return RunPlan{}, ErrShape
	}
	if a.peak > 0 && b.peak > math.MaxInt64/a.peak/int64(a.k) {
		return RunPlan{}, ErrRange
	}
	return RunPlan{a, b}, nil
}

// Dims returns the product dimensions m, k, n.
func (p RunPlan) Dims() (m, k, n int) {
	if p.a == nil {
		return 0, 0, 0
	}
	return len(p.a.items), int(p.a.k), len(p.b.items)
}
