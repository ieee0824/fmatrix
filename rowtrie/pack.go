package rowtrie

import (
	"encoding/binary"
	"errors"
	"math"
	"unsafe"
)

// Matrix is an immutable, reusable compressed left factor.
// A standard product does not require the original matrix or a decoded copy.
type Matrix struct {
	rows, cols, peak int
	terms            []term
	edges            []edge
	blocks           []block
	ids, first       []byte
	clearOutput      bool
}

type edge struct{ src, dst uint32 }
type term struct {
	value       int64
	column, end int
}
type block struct {
	endTerm, width, offset, first int
}

const (
	copyRows = -2
	addRows  = -1
)

type extension struct {
	src, dst uint32
	symbol   int
}

type compiler struct {
	slot, edgeAt  []uint32
	previous      []bool
	lasts, counts []int
	values        []int64
	numbered      map[int64]int
	extended      map[uint64]uint32
	next          []extension
}

func newCompiler(m int) *compiler {
	return &compiler{slot: make([]uint32, m), edgeAt: make([]uint32, m),
		previous: make([]bool, m), lasts: make([]int, m+1), counts: make([]int, m+1),
		values: make([]int64, 0, m), numbered: make(map[int64]int),
		extended: make(map[uint64]uint32), next: make([]extension, 0, m)}
}

// Bind the zero successor to its parent. Otherwise the last successor
// takes its parent's slot: no subsequent term can need the old value.
// Group children by new symbol to scale a row of the right factor once.
func extend[T Integer](p *Matrix, g *compiler, a []T, j, live int) int {
	clear(g.lasts[:live+1])
	clear(g.numbered)
	clear(g.extended)
	g.values = g.values[:0]
	g.next = g.next[:0]
	for r, parent := range g.slot {
		x := int64(a[r*p.cols+j])
		if x == 0 {
			g.lasts[parent] = -1
			g.edgeAt[r] = 0
			continue
		}
		id := g.numbered[x]
		if id == 0 {
			g.values = append(g.values, x)
			id = len(g.values)
			g.numbered[x] = id
			g.counts[id] = 0
		}
		key := uint64(parent)<<32 | uint64(id)
		at := g.extended[key]
		if at == 0 {
			g.next = append(g.next, extension{src: parent, symbol: id})
			at = uint32(len(g.next))
			g.extended[key] = at
			g.counts[id]++
			if g.lasts[parent] != -1 {
				g.lasts[parent] = max(g.lasts[parent], id)
			}
		}
		g.edgeAt[r] = at
	}
	begin := len(p.edges)
	for i, x := range g.values {
		end := begin + g.counts[i+1]
		p.terms = append(p.terms, term{value: x, column: j, end: end})
		g.counts[i+1] = begin
		begin = end
	}
	p.edges = p.edges[:begin]
	for i, v := range g.next {
		y := v.src
		if y == 0 || g.lasts[v.src] != v.symbol {
			live++
			y = uint32(live)
		}
		g.next[i].dst = y
		at := g.counts[v.symbol]
		p.edges[at] = edge{src: v.src, dst: y}
		g.counts[v.symbol]++
	}
	for r, e := range g.edgeAt {
		if e != 0 {
			g.slot[r] = g.next[e-1].dst
		}
	}
	return live
}

// Store no first-use bitmap for a block that only copies or only adds.
func (p *Matrix) emit(g *compiler, b Block, offset int) (int, int) {
	width := idBytes(b.Patterns)
	if width == 0 {
		return offset, 0
	}
	d := block{endTerm: len(p.terms), width: width, offset: offset, first: addRows}
	fresh := 0
	for i, h := range g.slot {
		if h != 0 && !g.previous[i] {
			fresh++
		}
		switch width {
		case 1:
			p.ids[offset] = byte(h)
		case 2:
			binary.LittleEndian.PutUint16(p.ids[offset:], uint16(h))
		case 4:
			binary.LittleEndian.PutUint32(p.ids[offset:], h)
		}
		offset += width
	}
	if fresh == b.Active {
		d.first = copyRows
	} else if fresh > 0 {
		d.first = len(p.first)
		p.first = append(p.first, make([]byte, 1+(p.rows-1)/8)...)
	}
	for i, h := range g.slot {
		if h != 0 && !g.previous[i] {
			if d.first >= 0 {
				p.first[d.first+i/8] |= 1 << (i % 8)
			}
			g.previous[i] = true
		}
	}
	p.blocks = append(p.blocks, d)
	return offset, fresh
}

// Compile chooses an optimal layout and makes a second pass to emit a
// reusable matrix program. The input is row-major and is not retained.
func Compile[T Integer](a []T, rows, cols int, opt Options) (*Matrix, Layout, error) {
	l, err := Optimize(a, rows, cols, opt)
	if err != nil {
		return nil, Layout{}, err
	}
	return compileLayout(a, rows, cols, l)
}

func compileLayout[T Integer](a []T, rows, cols int, l Layout) (*Matrix, Layout, error) {
	if l.IndexBytes > math.MaxInt || l.Steps > uint64(math.MaxInt)/uint64(unsafe.Sizeof(edge{})) ||
		l.Multiplies+uint64(cols) > uint64(math.MaxInt)/uint64(unsafe.Sizeof(term{})) {
		return nil, Layout{}, ErrShape
	}
	p := &Matrix{rows: rows, cols: cols, peak: l.PeakPatterns, edges: make([]edge, 0, int(l.Steps)),
		ids: make([]byte, int(l.IndexBytes)), blocks: make([]block, 0, len(l.Blocks))}
	g := newCompiler(rows)
	cursor, covered := 0, 0
	for _, b := range l.Blocks {
		clear(g.slot)
		live := 0
		for j := b.First; j < b.End; j++ {
			column := j
			if l.Order != nil {
				column = l.Order[j]
			}
			live = extend(p, g, a, column, live)
		}
		if live != b.Patterns {
			return nil, Layout{}, errors.New("rowtrie: inconsistent slot count")
		}
		var added int
		cursor, added = p.emit(g, b, cursor)
		covered += added
	}
	if cursor != len(p.ids) || len(p.edges) != int(l.Steps) || p.PayloadBytes() != l.PayloadBytes {
		return nil, Layout{}, errors.New("rowtrie: inconsistent program size")
	}
	p.clearOutput = covered < rows
	return p, l, nil
}

// PayloadBytes counts used array contents, including coefficients, block
// metadata, row IDs and first-use masks. It excludes slice headers,
// spare capacity, the planning workspace, the returned Layout and outputs.
func (p *Matrix) PayloadBytes() uint64 {
	return uint64(len(p.edges))*uint64(unsafe.Sizeof(edge{})) +
		uint64(len(p.terms))*uint64(unsafe.Sizeof(term{})) +
		uint64(len(p.blocks))*uint64(unsafe.Sizeof(block{})) +
		uint64(len(p.ids)) + uint64(len(p.first))
}

// RetainedBytes includes the Matrix descriptor and capacities of all
// retained arrays, excluding allocator rounding and GC bookkeeping.
// The returned Layout, workspace and outputs are separate.
func (p *Matrix) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + edgeSize*uint64(cap(p.edges)) + termSize*uint64(cap(p.terms)) +
		blockSize*uint64(cap(p.blocks)) + uint64(cap(p.ids)) + uint64(cap(p.first))
}
