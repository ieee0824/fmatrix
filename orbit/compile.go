// Package orbit compresses a fixed integer matrix as a tree of column
// differences after optional signs and shared offsets. Products are
// exact modulo 2^64. The input is always a row-major rectangle.
package orbit

import (
	"errors"
	"math/rand/v2"
)

var (
	ErrShape = errors.New("orbit: invalid shape, grouping or options")
	ErrWork  = errors.New("orbit: short work buffer")
)

type Search uint8

const (
	// Neighbors only visits consecutive columns after sorting the
	// normalized columns in a shared random row order. Use Hamming
	// weights in that frame, then fit the chosen edges exactly.
	Neighbors Search = iota
	// Refit uses the same candidates and fits every candidate exactly.
	Refit
	// Complete uses all pairs in each normalized frame. With signs and
	// a single offset its expected price is at most three times
	// the minimum. Multiple groups give a factor of four.
	// Construction is quadratic in the column count.
	Complete
	// Exact minimizes the selected objective over every tree, sign
	// and allowed offset using all pairs directly.
	Exact
	// SparseExact obtains the same minimum by indexing deviations
	// from the most common value of each column within each group.
	// It can use more build memory than Exact on dense data.
	SparseExact
)

type Objective uint8

const (
	// Residual counts changed physical entries only.
	Residual Objective = iota
	// Arithmetic counts a multiply and add for every residual and
	// every nonzero group offset, plus one update per nonroot edge.
	Arithmetic
)

type Options struct {
	Objective Objective
	Search    Search
	// Passes is the number of independent random row orders. Zero
	// selects two for Neighbors and Refit, one otherwise. Exact and
	// SparseExact use no randomness and accept zero or one.
	Passes int
	Seed   uint64
	// NoSigns forces positive parent coefficients.
	NoSigns bool
}

// Each dimension and the dense element count must fit. Leave room
// for the virtual zero column, a tree and linear work arrays.
const maxElements = min(1<<28, int(^uint(0)>>1)/128)

func valid(m, n int) bool { return m > 0 && n > 0 && m <= maxElements/n }

// Compile permits a single constant shift over all rows of each edge.
func Compile(a []int64, m, n int, opt Options) (*Plan, error) {
	return CompileGroups(a, m, n, nil, 1, opt)
}

// CompileGroups permits one independent shift per group of rows,
// and a single common sign per edge. For g>=2, labels must contain
// every integer in [0,g) and have length m. With g=0 (no shifts) or
// g=1 (global shift), pass nil. Plans own all their data.
func CompileGroups(a []int64, m, n int, labels []int, g int, opt Options) (*Plan, error) {
	w, err := prepare(a, m, n, labels, g, opt)
	if err != nil {
		return nil, err
	}
	return w.emit(w.selectTree()), nil
}

func (w *compiler) selectTree() []edge {
	opt, n := w.opt, w.n
	var best []edge
	if opt.Search == SparseExact {
		best = w.sparseTree()
	} else if opt.Search == Exact {
		best = w.prim(true)
	} else {
		rng := rand.New(rand.NewPCG(opt.Seed, 0x6398eb8508311e5d))
		w.initFrame()
		if opt.Objective == Arithmetic {
			// Bound the price by fitting every column directly. In
			// particular, all zero columns can attach for zero cost.
			best = make([]edge, n)
			for j := range best {
				best[j] = edge{0, j + 1, w.distance(0, j+1, true)}
			}
		}
		for pass := 0; pass < opt.Passes; pass++ {
			w.normalize(rng)
			var edges []edge
			if opt.Search == Complete {
				edges = w.prim(false)
			} else {
				edges = w.near()
			}
			if len(best) == 0 {
				best = edges
			} else {
				best = overlay(best, edges, w.maxEdge(), n)
			}
		}
	}
	return best
}

// Real column IDs are one based. Column zero is identically zero.
type compiler struct {
	a       []int64
	m, n, g int
	labels  []int
	opt     Options
	// Gather the physical row offsets of each group.
	rows, ends []int
	// Reusable stable sorting and mode search scratch.
	keys         []uint64
	tmp, modeIDs []int
	// A canonical frame is indexed by its pivot rows and one sign
	// per column. No second m*n matrix is materialized.
	order, pivot, cols []int
	sign               []int64
	visits             uint64
	unit               bool
}

func (w *compiler) groupRows() bool {
	if w.g == 0 {
		return true
	}
	w.rows = make([]int, w.m)
	w.ends = make([]int, w.g+1)
	if w.g == 1 {
		for j := range w.m {
			w.rows[j] = j * w.n
		}
		w.ends[1] = w.m
		return true
	}
	for _, g := range w.labels {
		if g < 0 || g >= w.g {
			return false
		}
		w.ends[g+1]++
	}
	for g := range w.g {
		if w.ends[g+1] == 0 {
			return false
		}
		w.ends[g+1] += w.ends[g]
	}
	pos := append([]int(nil), w.ends[:w.g]...)
	for j, g := range w.labels {
		w.rows[pos[g]] = j * w.n
		pos[g]++
	}
	return true
}

func prepare(a []int64, m, n int, labels []int, g int, opt Options) (*compiler, error) {
	if !valid(m, n) || len(a) != m*n || g < 0 || g > m || g < 2 && len(labels) != 0 || g >= 2 && len(labels) != m ||
		opt.Objective > Arithmetic || opt.Search > SparseExact || opt.Passes < 0 || opt.Passes > maxElements || opt.Search >= Exact && opt.Passes > 1 {
		return nil, ErrShape
	}
	if opt.Passes == 0 {
		opt.Passes = 1
		if opt.Search <= Refit {
			opt.Passes = 2
		}
	}
	if opt.Search == Complete && uint64(opt.Passes) > (^uint64(0)-uint64(n))/(uint64(n)*uint64(n+1)/2) {
		return nil, ErrShape
	}
	w := compiler{a: a, m: m, n: n, g: g, labels: labels, opt: opt}
	if !w.groupRows() {
		return nil, ErrShape
	}
	w.keys = make([]uint64, max(m+1, n+1))
	w.tmp = make([]int, max(m+1, n+1))
	w.modeIDs = make([]int, m+1)
	return &w, nil
}
