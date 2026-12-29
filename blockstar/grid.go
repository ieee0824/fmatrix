// Package blockstar compiles repeated, scaled blocks into exact
// integer matrix products. A program can mix input aggregation and
// output distribution inside the same block type.
package blockstar

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

// Integer is the element type of a dense left factor.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

var (
	ErrShape = errors.New("blockstar: invalid shape or index")
	ErrMap   = errors.New("blockstar: invalid signed permutation")
	ErrCost  = errors.New("blockstar: cost exceeds uint64")
	ErrWork  = errors.New("blockstar: insufficient workspace")
)

// Block locates one nonzero block in a Grid. Coordinates and Kind
// are zero-based. Map zero is the identity. Scale is nonzero.
type Block struct {
	Row, Col, Kind, Output, Input int
	Scale                         int64
}

// Grid is a compressed or explicitly supplied left factor. It is
// valid to omit zero blocks. Locations must be distinct. Patterns
// are consecutive Height-by-Width blocks in row-major order.
//
// Map j>0 occupies slice [(j-1)*d:j*d] of Outputs or Inputs. A signed
// value +/-a at i maps pattern position i to physical position a-1
// with that sign. Absolute positions in each map must be a permutation
// of 1 through d. Output maps act on rows and input maps on columns.
type Grid struct {
	Rows, Cols, Height, Width int
	Patterns                  []int64
	Outputs, Inputs           []int32
	Blocks                    []Block
}

func shape(m, k, h, w int) bool {
	return m > 0 && k > 0 && h > 0 && w > 0 && m%h == 0 && k%w == 0 &&
		h <= math.MaxInt32 && w <= math.MaxInt32 && h <= math.MaxInt/w &&
		m/h <= math.MaxInt32 && k/w <= math.MaxInt32 && h <= math.MaxInt-w
}

// Magnitude without signed overflow, including MinInt64.
func mag(x int64) uint64 {
	if x < 0 {
		return 0 - uint64(x)
	}
	return uint64(x)
}

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func validMaps(x []int32, d int) bool {
	if len(x) == 0 {
		return true
	}
	if len(x)%d != 0 || len(x)/d >= math.MaxInt32 {
		return false
	}
	seen := make([]int, d)
	for i, v := range x {
		j := mag(int64(v))
		if j == 0 || j > uint64(d) || seen[j-1] == i/d+1 {
			return false
		}
		seen[j-1] = i/d + 1
	}
	return true
}

func (g Grid) check() error {
	h, w := g.Height, g.Width
	if !shape(g.Rows, g.Cols, h, w) || len(g.Patterns)%(h*w) != 0 ||
		len(g.Patterns)/(h*w) >= math.MaxInt32 || len(g.Blocks) > min(math.MaxInt32-1, (math.MaxInt-2)/2) {
		return ErrShape
	}
	if !validMaps(g.Outputs, h) || !validMaps(g.Inputs, w) {
		return ErrMap
	}
	seen := make(map[[2]int]bool, len(g.Blocks))
	for _, e := range g.Blocks {
		key := [2]int{e.Row, e.Col}
		if e.Row < 0 || e.Row >= g.Rows/h || e.Col < 0 || e.Col >= g.Cols/w ||
			e.Kind < 0 || e.Kind >= len(g.Patterns)/(h*w) || e.Scale == 0 || seen[key] {
			return ErrShape
		}
		if e.Output < 0 || e.Output > len(g.Outputs)/h || e.Input < 0 || e.Input > len(g.Inputs)/w {
			return ErrMap
		}
		seen[key] = true
	}
	return nil
}

// Extract selects which exact transformations to try when grouping
// nonzero blocks in a dense matrix.
type Extract struct {
	// Scale removes a common integer factor, including a global sign.
	Scale bool
	// Permute tries signed row and column permutations. Ties in the
	// ordering may prevent a match, but never make a false one.
	Permute bool
}

// Dictionary entries are compared by their complete contents. The
// integer representation of a key is independent of machine byte order.
type extractor struct {
	options                   Extract
	g                         Grid
	patterns, outputs, inputs map[string]int
	tile, temp                []int64
	order                     []int32
	key                       []byte
}

func (b *extractor) permutation(n int, score func(int) int64, negate bool, ids map[string]int, dst *[]int32) int {
	order := b.order[:n]
	for i := range n {
		order[i] = int32(i + 1)
	}
	slices.SortFunc(order, func(x, y int32) int {
		u, v := mag(score(int(x)-1)), mag(score(int(y)-1))
		if u > v {
			return -1
		}
		if u < v {
			return 1
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
		return 0
	})
	identity := true
	for i, x := range order {
		if (score(int(x)-1) < 0) != negate {
			x = -x
			order[i] = x
		}
		identity = identity && int(x) == i+1
		binary.LittleEndian.PutUint32(b.key[i*4:], uint32(x))
	}
	if identity {
		return 0
	}
	code := b.key[:n*4]
	if v := ids[string(code)]; v != 0 {
		return v
	}
	*dst = append(*dst, order...)
	pos := len(*dst) / n
	ids[string(code)] = pos
	return pos
}

func signed(a []int32, no, n, i int) (x int, negative bool) {
	if no == 0 {
		return i, false
	}
	v := a[(no-1)*n+i]
	if v < 0 {
		return int(-v) - 1, true
	}
	return int(v) - 1, false
}

func (b *extractor) emit(i, j int) {
	g := &b.g
	h, w := g.Height, g.Width
	pivot := -1
	firstNeg := false
	var factor uint64
	for k, x := range b.tile {
		if x == 0 {
			continue
		}
		if pivot < 0 {
			firstNeg = x < 0
		}
		if pivot < 0 || mag(x) > mag(b.tile[pivot]) {
			pivot = k
		}
		if b.options.Scale && factor != 1 {
			factor = gcd(factor, mag(x))
		}
	}
	if pivot < 0 {
		return
	}
	e := Block{Row: i, Col: j}
	flip := b.options.Scale && !b.options.Permute && firstNeg
	if !b.options.Scale {
		factor = 1
	}
	e.Scale = int64(factor)
	if flip {
		e.Scale = -e.Scale
	}
	if b.options.Permute {
		e.Output = b.permutation(h, func(r int) int64 { return b.tile[r*w+pivot%w] }, false, b.outputs, &g.Outputs)
		e.Input = b.permutation(w, func(c int) int64 { return b.tile[pivot/w*w+c] }, b.tile[pivot] < 0, b.inputs, &g.Inputs)
	}
	for u := range h {
		r, neg := signed(g.Outputs, e.Output, h, u)
		for v := range w {
			c, opp := signed(g.Inputs, e.Input, w, v)
			x := b.tile[r*w+c]
			z := int64(mag(x) / factor)
			if ((x < 0) != flip) != (neg != opp) {
				z = -z
			}
			b.temp[u*w+v] = z
			binary.LittleEndian.PutUint64(b.key[(u*w+v)*8:], uint64(z))
		}
	}
	id, ok := b.patterns[string(b.key)]
	if !ok {
		id = len(g.Patterns) / (h * w)
		b.patterns[string(b.key)] = id
		g.Patterns = append(g.Patterns, b.temp...)
	}
	e.Kind = id
	g.Blocks = append(g.Blocks, e)
}

// Decompose groups equal blocks, optionally up to exact scalar
// multiples or signed permutations. The returned Grid owns its data.
func Decompose[T Integer](a []T, m, k, h, w int, options Extract) (Grid, error) {
	if !shape(m, k, h, w) || len(a)/m != k || len(a)%m != 0 || h*w > math.MaxInt/8 {
		return Grid{}, ErrShape
	}
	b := extractor{
		options: options, g: Grid{Rows: m, Cols: k, Height: h, Width: w},
		patterns: make(map[string]int), inputs: make(map[string]int), outputs: make(map[string]int),
		tile: make([]int64, h*w), temp: make([]int64, h*w), key: make([]byte, 8*h*w),
		order: make([]int32, max(h, w)),
	}
	for i := range m / h {
		for j := range k / w {
			for u := range h {
				x := (i*h+u)*k + j*w
				for v, t := range a[x : x+w] {
					b.tile[u*w+v] = int64(t)
				}
			}
			b.emit(i, j)
		}
	}
	return b.g, nil
}
