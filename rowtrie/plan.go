// Package rowtrie partitions a matrix into column intervals and shares each
// distinct row prefix inside an interval. It has no machine-specific paths.
package rowtrie

import (
	"errors"
	"math"
	"slices"
	"unsafe"
)

// Integer is the domain of the fixed left matrix. No fingerprints are used.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

var (
	ErrShape = errors.New("rowtrie: invalid shape or option")
	ErrLimit = errors.New("rowtrie: a column exceeds the nonzero pattern limit")
	ErrCost  = errors.New("rowtrie: objective may overflow uint64")
)

// Options selects the exact additive objective, per right-hand column.
// The zero value minimizes additions without a limit. A positive MaxPatterns
// limits the simultaneous nonzero row classes of any one block.
// Extra prices are nonnegative integer units of one scalar addition.
type Options struct {
	MaxPatterns                     int
	PerStep, PerIndexByte, PerBlock uint32
	// PerPayloadByte charges all used array contents, including row IDs,
	// first-use masks and metadata. PerIndexByte is an additional price.
	PerPayloadByte uint32
}

// Block is a nonempty half-open interval [First, End). Patterns excludes
// the implicit all-zero row. Active counts rows with a nonzero pattern.
type Block struct {
	First, End       int
	Patterns, Active int
}

// Layout describes the chosen partition and its exact operation counts.
// Steps counts distinct nonzero extensions, including copies. Multiplies
// omits unit coefficients and is independent of the choice of cuts.
// IndexBytes counts only packed row IDs, not the transition program.
type Layout struct {
	// Order maps block positions to original column indices. Nil means identity.
	Order                                           []int
	Blocks                                          []Block
	Score, Additions, Multiplies, Steps, IndexBytes uint64
	DirectAdditions, PayloadBytes                   uint64
	PeakPatterns                                    int
}

func idBytes(d int) int {
	switch {
	case d == 0:
		return 0
	case d <= math.MaxUint8:
		return 1
	case d <= math.MaxUint16:
		return 2
	default:
		return 4
	}
}

// Until the last column, first contributions to the output count as
// additions too. Their total is independent of the choice of cuts.
type path struct {
	score, adds, steps, ids, payload uint64
	blocks, start, prior             int
}

const (
	edgeSize  = uint64(unsafe.Sizeof(edge{}))
	termSize  = uint64(unsafe.Sizeof(term{}))
	blockSize = uint64(unsafe.Sizeof(block{}))
)

// A term is shared by all prefixes using a coefficient in one column.
// Terms are invariant under cuts and permutations, so add them at the end.
func (p *path) extend(adds, steps uint64, opt Options) {
	b := steps * edgeSize
	p.payload += b
	p.steps += steps
	p.adds += adds
	p.score += adds + steps*uint64(opt.PerStep) + b*uint64(opt.PerPayloadByte)
}

// Count every active row here. Exactly one contribution per globally
// active row is free, independent of cuts. Only a mix of new and old rows
// requires a first-use bitmap in the emitted program.
func (p *path) close(rows, patterns, active, fresh int, opt Options) {
	ids := uint64(rows) * uint64(idBytes(patterns))
	size := ids
	if patterns != 0 {
		size += blockSize
	}
	if 0 < fresh && fresh < active {
		size += uint64(1 + (rows-1)/8)
	}
	p.ids += ids
	p.blocks++
	p.payload += size
	p.adds += uint64(active)
	p.score += uint64(active) + uint64(opt.PerBlock) + ids*uint64(opt.PerIndexByte) + size*uint64(opt.PerPayloadByte)
}

func (p path) layout(terms, nonzero, active, scaled uint64, opt Options) Layout {
	size := terms * termSize
	return Layout{Score: p.score - active + size*uint64(opt.PerPayloadByte), Additions: p.adds - active,
		DirectAdditions: nonzero - active, Multiplies: scaled, Steps: p.steps, IndexBytes: p.ids, PayloadBytes: p.payload + size}
}

func (p path) before(q path) bool {
	if p.score != q.score {
		return p.score < q.score
	}
	if p.adds != q.adds {
		return p.adds < q.adds
	}
	if p.steps != q.steps {
		return p.steps < q.steps
	}
	if p.ids != q.ids {
		return p.ids < q.ids
	}
	if p.blocks != q.blocks {
		return p.blocks < q.blocks
	}
	return p.start < q.start
}

type change struct{ classes, active, steps, adds int }

type frontier struct {
	candidates                 []path
	freq                       []change
	rename                     []int
	order, next, gaps, updated []int
	symbols, ends, places      []int
	rmq                        maxima
}

func newFrontier(m int, history bool) *frontier {
	size := m + 2
	if history {
		size += m
	}
	ints := func() []int { return make([]int, m+1) }
	f := &frontier{candidates: make([]path, 1, size), freq: make([]change, size), rename: make([]int, size),
		order: ints(), next: ints(), gaps: ints(), updated: ints(),
		symbols: ints(), ends: ints(), places: ints()}
	f.order[0] = m // a permanent all-zero sentinel
	for i := range m {
		f.order[i+1] = i
	}
	return f
}

// Refine classes in colexicographic order. gaps[j] separates rows j-1
// and j at exactly the start states below gaps[j]. Non-neighbours are
// separated below the maximum boundary between them.
func (f *frontier) refine(kinds int) {
	n := len(f.candidates)
	clear(f.freq[:n+1])
	counts := f.ends[:kinds+1]
	clear(counts)
	for _, s := range f.symbols {
		counts[s]++
	}
	end := 0
	for s, c := range counts {
		counts[s] = end
		end += c
	}
	for j, s := range f.symbols {
		f.places[counts[s]] = j
		counts[s]++
	}
	// The sentinel stays first. A few symbol buckets can scan the
	// old gaps directly: the ranges within each bucket are disjoint.
	if kinds > 3 {
		f.rmq.build(f.gaps)
	}
	f.next[0] = f.order[0]
	left, reach := 1, 0
	for s, stop := range counts {
		prev := 0
		for j := left; j < stop; j++ {
			pos := f.places[j]
			var sep int
			if kinds > 3 {
				sep = f.rmq.get(prev+1, pos)
			} else {
				for _, x := range f.gaps[prev+1 : pos+1] {
					sep = max(sep, x)
				}
			}
			// For the first occurrence of s, compare the old prefix
			// with the sentinel. A nonzero parent needs an addition.
			if s != 0 {
				f.freq[sep].adds++
			}
			if j == left && s != 0 {
				sep = n
			}
			if s != 0 {
				f.freq[sep].steps++
			}
			f.next[j] = f.order[pos]
			f.updated[j] = sep
			f.freq[sep].classes++
			reach = max(reach, sep)
			f.freq[reach].active++
			prev = pos
		}
		left = stop
	}
	f.order, f.next = f.next, f.order
	f.gaps, f.updated = f.updated, f.gaps
}

// Charge one more column to every open interval, close the best,
// then merge adjacent starts that induce the same row partition.
func (f *frontier) advance(rows, end, used int, opt Options) (path, Block, bool) {
	var best path
	var block Block
	var sum change
	for i := len(f.candidates) - 1; i >= 0; i-- {
		c := f.freq[i+1]
		sum.classes += c.classes
		sum.steps += c.steps
		sum.adds += c.adds
		sum.active += c.active
		p := f.candidates[i]
		p.extend(uint64(sum.adds), uint64(sum.steps), opt)
		f.candidates[i] = p
		if opt.MaxPatterns > 0 && sum.classes > opt.MaxPatterns {
			continue
		}
		p.close(rows, sum.classes, sum.active, used-p.prior, opt)
		if block.End == 0 || p.before(best) {
			best = p
			block = Block{First: p.start, End: end, Patterns: sum.classes, Active: sum.active}
		}
	}
	if block.End == 0 {
		return path{}, Block{}, false
	}
	fresh := best
	fresh.start = end
	fresh.prior = used
	f.candidates = append(f.candidates, fresh)
	last := 0
	for i := 1; i < len(f.candidates); i++ {
		p := f.candidates[i]
		// For a priced mask, equal suffix partitions are interchangeable
		// only when the two starts also agree on prior active rows.
		// This monotone count changes at most rows times.
		if f.freq[i].classes != 0 || (opt.PerPayloadByte != 0 && p.prior != f.candidates[last].prior) {
			last++
			f.candidates[last] = p
		} else if p.before(f.candidates[last]) {
			f.candidates[last] = p
		}
		f.rename[i] = last
	}
	f.candidates = f.candidates[:last+1]
	for j, d := range f.gaps {
		f.gaps[j] = f.rename[d]
	}
	return best, block, true
}

func valid(cells, rows, cols int, opt Options) error {
	if rows <= 0 || cols <= 0 || rows > math.MaxInt-2 || uint64(rows) > math.MaxUint32 ||
		cells/rows != cols || cells%rows != 0 || opt.MaxPatterns < 0 {
		return ErrShape
	}
	if opt.PerPayloadByte != 0 && rows > (math.MaxInt-2)/2 {
		return ErrShape
	}
	const bytesPerCell = edgeSize + termSize + blockSize + 4 + 1
	limit := uint64(2) + uint64(opt.PerStep) + 4*uint64(opt.PerIndexByte) + uint64(opt.PerBlock) + bytesPerCell*uint64(opt.PerPayloadByte)
	if uint64(cells) > math.MaxUint64/max(limit, bytesPerCell) {
		return ErrCost
	}
	return nil
}

// Optimize finds an optimal partition in the fixed column order. Each
// block evaluates one trie of the observed row prefixes, with zero edges
// passed through for free. Output rows accumulate nonempty block values.
// Time is O(rows*cols) with expected O(1) symbol interning. The planner
// uses O(rows+cols) words and retains no copy of the input.
func Optimize[T Integer](a []T, rows, cols int, opt Options) (Layout, error) {
	var out Layout
	if err := valid(len(a), rows, cols, opt); err != nil {
		return out, err
	}
	f := newFrontier(rows, opt.PerPayloadByte != 0)
	seen := make([]bool, rows)
	symbols := make(map[T]int)
	back := make([]Block, cols)
	var nonzero, active, terms uint64
	var final path
	for j := range cols {
		clear(symbols)
		for i, r := range f.order[1:] {
			x := a[r*cols+j]
			id := 0
			if x != 0 {
				nonzero++
				if !seen[r] {
					seen[r] = true
					active++
				}
				id = symbols[x]
				if id == 0 {
					id = len(symbols) + 1
					symbols[x] = id
					if x != 1 {
						out.Multiplies++
					}
				}
			}
			f.symbols[i+1] = id
		}
		terms += uint64(len(symbols))
		f.refine(len(symbols))
		var ok bool
		final, back[j], ok = f.advance(rows, j+1, int(active), opt)
		if !ok {
			return Layout{}, ErrLimit
		}
	}
	out = final.layout(terms, nonzero, active, out.Multiplies, opt)
	out.Blocks = make([]Block, 0, final.blocks)
	for end := cols; end > 0; {
		b := back[end-1]
		out.PeakPatterns = max(out.PeakPatterns, b.Patterns)
		out.Blocks = append(out.Blocks, b)
		end = b.First
	}
	slices.Reverse(out.Blocks)
	return out, nil
}
