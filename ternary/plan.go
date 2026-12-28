// Package ternary packs a reusable row-major matrix of -1, 0 and 1 and
// multiplies it by arbitrary row-major signed bytes. Products are exact
// int32 values in their original order. Plan.Mul uses one goroutine and
// caller-owned scratch. No expansion of the complete left is needed.
package ternary

import (
	"errors"
	"math"

	"fmatrix/internal/tritbudget"
	"fmatrix/internal/tritslim"
	"fmatrix/internal/trittail"
	"fmatrix/internal/tritvector"
)

// MaxInner keeps the absolute sum of products bounded by 128*k.
const MaxInner = math.MaxInt32 / 128

const width = 128

var (
	ErrShape  = errors.New("ternary: invalid dimensions, settings or buffers")
	ErrValue  = errors.New("ternary: left matrix contains a value outside {-1,0,1}")
	errLayout = errors.New("ternary: inconsistent packed size or table")
)

// Strategy controls the work spent preparing each full 128-column tile.
// Every strategy uses the same product and the same overall byte ceiling.
type Strategy uint8

const (
	// Auto uses register-based vector code on ARM64 where available,
	// and the inexpensive Fixed planner on other builds.
	Auto Strategy = iota
	// Vector always uses the two-bit layout, including its portable fallback.
	Vector
	// Fixed tries fixed-width and literal formats using a static ARMv6
	// instruction estimate. It does not search for shared rows or columns.
	Fixed
	// Reuse also searches for row references and column dictionaries.
	// Each full tile fits in 32 bytes per row on average.
	Reuse
	// Pooled can spend the bytes saved in one tile on another. The bounded
	// search minimizes the same estimate across all full-width tiles.
	// Remainders of one to three inner columns are packed across rows.
	Pooled
	// VectorAdd packs the same left as Vector. With two right columns,
	// it adds subsequent full panels directly to the previous sum. An
	// inner remainder may still require scratch. Other widths use Vector.
	VectorAdd
)

func (s Strategy) vector() bool { return s == Vector || s == VectorAdd }

// Only independent vector panels may use a running total. A reference
// to a parent row must see the parent's panel sum, not its total.
func (p *Plan) adds(k, n int) bool {
	return n == 2 && k == width && p.strategy == VectorAdd
}

// Options has usable zero values. TableBytes limits the live partial-sum
// table alone. Right/output staging and one-time packing memory are separate.
type Options struct {
	Strategy   Strategy
	Rows       int // Maximum rows in one tile, 1..4096. Default 4096.
	TableBytes int // 2048 or 4096. Default 4096.
	// Pooled normally visits at most 256 branching nodes and borrows the
	// candidate lists. A positive Frontier requests the alternative dynamic
	// program with at most this many retained states per step.
	Frontier int
}

// Tile describes an immutable part of the packed left. Method labels are
// diagnostics and may change. Instructions is the ARMv6 kernel estimate
// for one product with four columns, excluding setup and outer copies.
// Zero denotes a format with no price in the selection objective.
type Tile struct {
	Row, Column, Rows, Columns int
	Method                     string
	Bytes, TableBytes          int
	Instructions               int
}

type reader interface {
	Bytes() int
	BackingBytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

type block struct {
	plan   reader // nil denotes an all-zero tile
	method string
	price  int
	first  bool // first nonzero contribution, or the sole clear of an empty row tile
}

// Plan owns its compressed streams. It does not retain the input. Different
// calls may run concurrently with separate, non-overlapping buffers.
type Plan struct {
	m, k, rows  int
	strategy    Strategy
	blocks      []block // inner tiles, then row tiles
	size        int
	scratch     [5]Sizes // 0 is strided n>4, otherwise index by n
	cost, bound int64
	exact       bool
}

// Bytes reports retained payload bytes including all programs, indices and
// tags. It excludes Go objects, slice descriptors and allocator rounding.
func (p *Plan) Bytes() int { return p.size }

// Tiles is the number of row/inner blocks in the plan.
func (p *Plan) Tiles() int { return len(p.blocks) }

// Tile returns the i-th block's layout. It returns false for an invalid i.
func (p *Plan) Tile(i int) (Tile, bool) {
	if i < 0 || i >= len(p.blocks) {
		return Tile{}, false
	}
	b := p.blocks[i]
	r, c := p.origin(i)
	t := Tile{Row: r, Column: c, Rows: min(p.rows, p.m-r), Columns: min(width, p.k-c), Method: b.method, Instructions: b.price}
	if b.plan != nil {
		t.Bytes = b.plan.Bytes()
		t.TableBytes = b.plan.WorkLen4() * 4
	}
	return t, true
}

// Objective reports the static cost of the selected full-width kernels and
// a lower bound over the candidates considered under this strategy. Exact
// means a least-cost choice has been proved for this candidate list, with
// bytes as tie-breaker. It says nothing about elapsed time. Tail kernels,
// zero tiles, unpriced Vector code and staging contribute zero to both sums.
func (p *Plan) Objective() (cost, lower int64, exact bool) { return p.cost, p.bound, p.exact }

func (p *Plan) origin(i int) (int, int) {
	nr := (p.m-1)/p.rows + 1
	return (i % nr) * p.rows, (i / nr) * width
}

// panel returns either a contiguous input or a row-major tile in scratch.
func (p *Plan) panel(a []int8, i int, buf []int8) ([]int8, int, int) {
	r, c := p.origin(i)
	m, k := min(p.rows, p.m-r), min(width, p.k-c)
	at := r*p.k + c
	if k == p.k || m == 1 {
		return a[at : at+m*k], m, k
	}
	for j := range m {
		copy(buf[j*k:(j+1)*k], a[at:at+k])
		at += p.k
	}
	return buf[:m*k], m, k
}

func (p *Plan) install(i int, b block, o Options) error {
	if b.plan != nil {
		size, w := b.plan.Bytes(), b.plan.WorkLen4()
		limit := p.m * ((p.k + 3) / 4)
		if size < 0 || size > limit-p.size || b.plan.BackingBytes() != size || w < 0 || w > o.TableBytes/4 {
			return errLayout
		}
		p.size += size
	}
	p.blocks[i] = b
	return nil
}

// Pack validates and copies m*k ternary values into at most
// m*ceil(k/4) retained bytes. The final partial byte rounds up per row.
// Matrix dimensions must be positive, k <= MaxInner, with addressable
// input and output. The zero Options value chooses Auto.
func Pack(a []int8, m, k int, o Options) (*Plan, error) {
	if o.Rows == 0 {
		o.Rows = 4096
	}
	if o.TableBytes == 0 {
		o.TableBytes = 4096
	}
	if m < 1 || k < 1 || k > MaxInner || m > math.MaxInt/4 || m > math.MaxInt/k || len(a) != m*k ||
		o.Rows < 1 || o.Rows > 4096 || o.Frontier < 0 || o.Strategy > VectorAdd ||
		(o.TableBytes != 2048 && o.TableBytes != 4096) {
		return nil, ErrShape
	}
	directTail := o.Strategy.vector()
	if o.Strategy == Auto {
		o.Strategy = Fixed
		if nativeVector {
			o.Strategy = Vector
		}
	}
	// Full vector tiles and both tail readers validate every digit while
	// packing. Search strategies require valid input *before* scoring it.
	if !o.Strategy.vector() {
		for _, x := range a {
			if x < -1 || x > 1 {
				return nil, ErrValue
			}
		}
	}
	nr := (m-1)/o.Rows + 1
	count := nr * ((k-1)/width + 1)
	p := &Plan{m: m, k: k, rows: o.Rows, strategy: o.Strategy, blocks: make([]block, count), exact: true}
	var buf []int8
	if k > width && min(o.Rows, m) > 1 {
		buf = make([]int8, min(o.Rows, m)*width)
	}
	var search searcher
	var pending []menu
	for i := range p.blocks {
		x, h, w := p.panel(a, i, buf)
		var b block
		switch {
		case allZero(x):
			b.method = "zero"
		case w <= 3 && o.Strategy == Pooled:
			t, err := tritslim.Pack(x, h, w)
			if err != nil {
				return nil, err
			}
			b = block{plan: t, method: "slim"}
		case w < width:
			packTail := trittail.Pack
			if directTail {
				packTail = trittail.PackDirect
			}
			t, err := packTail(x, h, w, o.TableBytes)
			if err != nil {
				// h, w, input length and the table budget were checked above.
				if err == trittail.ErrShape {
					return nil, ErrValue
				}
				return nil, err
			}
			b = block{plan: t, method: "tail"}
		case o.Strategy.vector():
			t, err := tritvector.Pack(x, h, o.TableBytes)
			if err == tritvector.ErrTrit {
				return nil, ErrValue
			}
			if err != nil {
				return nil, err
			}
			b = block{plan: t, method: "vector"}
		default:
			list, err := search.candidates(x, h, o)
			if err != nil {
				return nil, err
			}
			if o.Strategy == Pooled {
				pending = append(pending, menu{i, list})
				continue
			}
			best := list.best()
			b, err = best.pack(x, h)
			if err != nil {
				return nil, err
			}
			p.cost += int64(b.price)
			p.bound = p.cost
		}
		if err := p.install(i, b, o); err != nil {
			return nil, err
		}
	}
	if len(pending) > 0 {
		if err := p.combine(pending, o, a, buf); err != nil {
			return nil, err
		}
	}
	p.staging(nr)
	return p, nil
}

// A leading zero inner tile need not clear a later result. The first
// nonzero tile can write directly to any supported contiguous output.
func (p *Plan) staging(nr int) {
	p.scratch = [5]Sizes{}
	for i := range nr {
		seen := false
		rows := min(p.rows, p.m-i*p.rows)
		for j := i; j < len(p.blocks); j += nr {
			b := &p.blocks[j]
			b.first = false
			if b.plan == nil {
				continue
			}
			b.first = !seen
			k := min(width, p.k-(j/nr)*width)
			for n := range p.scratch {
				s := &p.scratch[n]
				lanes := p.lanes(k, n)
				s.Table = max(s.Table, words(b.plan, lanes))
				if lanes != n {
					s.Right = max(s.Right, k*lanes)
				}
				if lanes != n || (seen && !p.adds(k, n)) {
					s.Output = max(s.Output, rows*lanes)
				}
			}
			seen = true
		}
		if !seen {
			p.blocks[i].first = true
		}
	}
}

func allZero(x []int8) bool {
	for _, v := range x {
		if v != 0 {
			return false
		}
	}
	return true
}

type menu struct {
	index   int
	choices candidates
}

// A tile may never need another tile's spare bytes. Take the independent
// minimizers first. Only run the global search if their sum is too large.
func (p *Plan) combine(menus []menu, o Options, a, buf []int8) error {
	budget := int64(p.m*((p.k+3)/4) - p.size)
	total := int64(0)
	var choice []int
	for _, v := range menus {
		total += int64(v.choices.best().size)
	}
	if total > budget {
		win, err := allocate(menus, budget, o.Frontier)
		if err != nil {
			return err
		}
		choice, p.bound, p.exact = win.Choice, win.LowerBound, win.Exact
	}
	for j, v := range menus {
		x, h, _ := p.panel(a, v.index, buf)
		index := 0
		if choice == nil {
			index = v.choices.bestIndex()
		} else {
			index = choice[j]
		}
		b, err := v.choices[index].pack(x, h)
		if err != nil {
			return err
		}
		if err = p.install(v.index, b, o); err != nil {
			return err
		}
		p.cost += int64(b.price)
	}
	if total <= budget {
		p.bound = p.cost
	}
	return nil
}

func allocate(menus []menu, budget int64, frontier int) (tritbudget.Plan, error) {
	count := func(i int) int { return len(menus[i].choices) }
	price := func(i, j int) tritbudget.Option {
		c := &menus[i].choices[j]
		return tritbudget.Option{Bytes: int64(c.size), Cost: int64(c.price)}
	}
	if frontier == 0 {
		return tritbudget.SecantFunc(len(menus), count, price, budget, 256)
	}
	tiles := make([][]tritbudget.Option, len(menus))
	for i := range menus {
		tiles[i] = make([]tritbudget.Option, count(i))
		for j := range tiles[i] {
			tiles[i][j] = price(i, j)
		}
	}
	return tritbudget.Bounded(tiles, budget, frontier)
}
