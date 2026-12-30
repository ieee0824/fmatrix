package orbit

import (
	"errors"
	"slices"
	"unsafe"
)

// SpaceOptions selects the storage objective. By default minimize
// Packed.RetainedBytes. PayloadOnly excludes the Go objects. WorkWidth
// additionally charges the work array for that many right-hand sides.
// Top=0 keeps every distinct row anchor. Top>0 keeps the most frequent
// Top anchors per group plus a free choice and returns a lower bound.
type SpaceOptions struct {
	NoSigns     bool
	PayloadOnly bool
	WorkWidth   int
	Top         int
}

// SpaceStats brackets the optimum in the chosen model. Bytes is the
// price of the returned Packed. Branches counts complete assignments
// reaching directed-edge pricing, including infeasible/pruned ones.
type SpaceStats struct {
	LowerBytes, Bytes uint64
	Branches          int
}

func (p SpaceStats) Exact() bool { return p.LowerBytes == p.Bytes }

// ErrSpaceLimit distinguishes this small all-pairs solver's limits
// from malformed inputs. No option silently changes an exact request
// to a truncated search.
var ErrSpaceLimit = errors.New("orbit: space search exceeds 512 columns, 12 groups or 4096 anchor combinations")

// CompileSpace searches all signed column trees for a fixed grouping.
// Shapes, labels and multiplication follow CompileUnits. A nonzero
// WorkWidth must be valid for Mul. Limits are 512 columns, 12 groups,
// and 4096 anchor combinations per layout AFTER the Top cutoff.
// Construction can still be expensive. See docs/ORBIT_SPACE.md.
func CompileSpace(a []int64, m, n int, labels []int, g int, opt SpaceOptions) (*Packed, SpaceStats, error) {
	if !valid(m, n) || len(a) != m*n || g < 0 || g > m ||
		g < 2 && len(labels) != 0 || g >= 2 && len(labels) != m ||
		opt.Top < 0 || opt.WorkWidth < 0 || opt.WorkWidth > maxElements/max(m, n) {
		return nil, SpaceStats{}, ErrShape
	}
	if n > 512 || g > 12 {
		return nil, SpaceStats{}, ErrSpaceLimit
	}
	// Reuse row grouping. No shifts means one artificial group
	// with its bias permanently disabled.
	k := max(1, g)
	w := &compiler{m: m, n: n, g: k, a: a, labels: labels, opt: Options{NoSigns: opt.NoSigns}}
	if !w.groupRows() {
		return nil, SpaceStats{}, ErrShape
	}
	w.g = g
	s := spaceSolver{
		compiler: w, options: opt, graph: newSpaceTree(n),
		zero: make([]int64, n), guess: make([]int64, k),
		diff: make([]int64, m), hist: make([]map[int64]int, k),
		parents: make([]int, n+1), best: spaceInfinity, lower: spaceInfinity,
	}
	for h := range s.hist {
		s.hist[h] = make(map[int64]int)
	}
	for bias := spaceOff; bias <= spaceRows; bias++ {
		if g == 0 && bias != spaceOff {
			break
		}
		if bias == spaceColumns && g == 1 && idWidth(n) == 1 {
			continue // the single bias row costs at most as much
		}
		for data := spaceOff; data <= spaceRows; data++ {
			domains := make([][]spaceAnchor, k)
			room, active := 4096, int64(0)
			for h := range domains {
				domains[h] = s.anchors(h, data, bias)
				if len(domains[h]) == 0 {
					room = -1
					break
				}
				room /= len(domains[h])
				// Lower bound on the number of active data rows.
				r := domains[h][0].fee / 16
				if bias == spaceRows {
					r--
				}
				active += max(0, r)
			}
			// At most n columns and at most n terms per active row.
			// Skip a dominated layout before applying the branch cap.
			per := 16 - n*max(0, idWidth(m)-idWidth(n))
			if room < 0 || data == spaceRows && int64(per)*active >= 16*int64(n) {
				continue
			}
			if room == 0 {
				return nil, SpaceStats{}, ErrSpaceLimit
			}
			for _, x := range spaceFields(data, m, n) {
				for _, y := range spaceFields(bias, g, n) {
					f := spaceForm{x, y, make([]int, k)}
					s.search(f, domains, 0, s.fixed(x, y), 0)
				}
			}
		}
	}
	p := s.pack()
	bytes := p.RetainedBytes()
	if opt.PayloadOnly {
		bytes = p.Stats().PayloadBytes
	}
	if opt.WorkWidth != 0 {
		bytes += 8 * uint64(p.WorkLen(opt.WorkWidth))
	}
	if s.best == spaceInfinity || uint64(s.lower) > bytes || bytes > uint64(s.best) {
		panic("orbit: inconsistent space certificate")
	}
	return p, SpaceStats{uint64(s.lower), bytes, s.branches}, nil
}

const (
	spaceOff = iota
	spaceColumns
	spaceRows
)

func spaceFields(mode, m, n int) []spaceField {
	if mode == spaceOff {
		return []spaceField{{}}
	}
	id := idWidth(m)
	if mode == spaceRows {
		id = idWidth(n)
	}
	var out []spaceField
	for _, q := range [...]int{1, 2, 4, 8} {
		out = append(out, spaceField{q, id, mode == spaceRows})
	}
	return out
}

type spaceForm struct {
	data, bias spaceField
	anchor     []int
}

type spaceSolver struct {
	*compiler
	options     SpaceOptions
	graph       *spaceTree
	zero, guess []int64
	diff        []int64
	hist        []map[int64]int
	parents     []int
	winner      spaceForm
	best, lower int64
	branches    int
}

func (s *spaceSolver) fixed(x, y spaceField) int64 {
	c := int64(8) * int64(s.options.WorkWidth) * int64(s.n)
	if !s.options.PayloadOnly {
		c += int64(unsafe.Sizeof(Packed{}))
		for _, stream := range [...]spaceField{x, y} {
			if stream.q != 0 {
				c += int64(unsafe.Sizeof(entries[uint8, int8]{}))
			}
		}
	}
	if y.q != 0 {
		c += int64(8) * int64(s.options.WorkWidth) * int64(s.g)
		if s.g > 1 {
			c += 4 * int64(s.m)
		}
	}
	return c
}

type spaceAnchor struct {
	base        int // row offset, len(a) for zero, -1 for a free choice
	fee, rebate int64
}

func (s *spaceSolver) vector(i int) []int64 {
	if i == len(s.a) {
		return s.zero
	}
	return s.a[i : i+s.n]
}

func (s *spaceSolver) anchors(h, data, bias int) []spaceAnchor {
	rows := s.rows[s.ends[h]:s.ends[h+1]]
	if bias == spaceOff || data == spaceOff {
		// Zero residuals force all original rows to be identical.
		base := len(s.a)
		if bias != spaceOff {
			base = rows[0]
		}
		var fee int64
		for _, i := range rows {
			if !slices.Equal(s.vector(i), s.vector(base)) {
				if data == spaceOff {
					return nil
				}
				if data == spaceRows {
					fee += 16
				}
			}
		}
		if bias == spaceRows && !slices.Equal(s.vector(base), s.zero) {
			fee += 16
		}
		return []spaceAnchor{{base, fee, 0}}
	}

	var ids []int
	if data == spaceRows {
		ids = slices.Clone(rows)
	}
	if bias == spaceRows {
		ids = append(ids, len(s.a))
	}
	slices.SortFunc(ids, func(i, j int) int { return slices.Compare(s.vector(i), s.vector(j)) })
	free := spaceAnchor{base: -1, fee: 16 * int64(len(ids))}
	var out []spaceAnchor
	for len(ids) > 0 {
		k := 1
		for k < len(ids) && slices.Equal(s.vector(ids[0]), s.vector(ids[k])) {
			k++
		}
		out = append(out, spaceAnchor{ids[0], free.fee - 16*int64(k), 0})
		ids = ids[k:]
	}
	// Lower fees mean higher multiplicities. Break ties in signed
	// lexicographic order, independent of the physical row order.
	slices.SortStableFunc(out, func(a, b spaceAnchor) int { return int(a.fee - b.fee) })
	if r := s.options.Top; r > 0 && r < len(out) {
		free.rebate = free.fee - out[r].fee
		out = out[:r]
	}
	return append(out, free)
}

// Upper charge: a free anchor pays all row headers. Lower charge:
// an omitted anchor can save at most the largest omitted frequency
// times 16 bytes. Covered anchors have their own exact branches.
func (s *spaceSolver) search(f spaceForm, domains [][]spaceAnchor, h int, fixed, rebate int64) {
	if fixed-rebate >= s.best {
		return
	}
	if h < len(domains) {
		for _, a := range domains[h] {
			f.anchor[h] = a.base
			s.search(f, domains, h+1, fixed+a.fee, rebate+a.rebate)
		}
		return
	}

	s.branches++
	bound := fixed - rebate
	for v := 1; v <= s.n; v++ {
		in := spaceInfinity
		for u := 0; u <= s.n; u++ {
			if u != v {
				c, _ := s.edgePrice(f, u, v, nil)
				s.graph.cost[u*(s.n+1)+v] = c
				in = min(in, c)
			}
		}
		bound += in
		if bound >= s.best {
			return
		}
	}
	c := s.graph.solve()
	if c == spaceInfinity {
		return
	}
	s.lower = min(s.lower, fixed+c-rebate)
	if fixed+c < s.best {
		s.best = fixed + c
		copy(s.parents, s.graph.parent)
		s.winner = spaceForm{f.data, f.bias, slices.Clone(f.anchor)}
	}
}
