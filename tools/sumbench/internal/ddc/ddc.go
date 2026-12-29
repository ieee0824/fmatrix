// Package ddc implements a portable, fixed-column-group Dense Dictionary Coding
// baseline. Multiplication is over the integers modulo 2^64. No generated code,
// architecture-dependent assembly or external module is required.
package ddc

import (
	"errors"
	"math"
	"math/bits"
	"reflect"
)

var (
	ErrShape  = errors.New("ddc: invalid dimensions, input length or width")
	ErrBinary = errors.New("ddc: binary input must contain only 0 and 1")
	ErrWork   = errors.New("ddc: insufficient workspace")
	ErrStats  = errors.New("ddc: statistic exceeds uint64")
)

type mode uint8

const (
	write mode = iota
	add
	mixed
)

// Exactly one ID array is retained per nonempty column group. ID zero is
// implicit in the dictionary and denotes an all-zero tuple, even when absent.
type group struct {
	col, width, stride, q int
	dict                  []byte
	ids8                  []uint8
	ids16                 []uint16
	ids32                 []uint32
	first                 []byte // mixed groups only, one bit per output row
	mode                  mode
	dense                 bool // all m IDs nonzero
}

// Plan owns its compressed data. A plan can be shared by concurrent Mul calls
// with independent output and work slices.
type Plan struct {
	m, k, peak, active      int
	groups                  []group
	binary                  bool
	dictAdds, outAdds, muls uint64 // per RHS column
}

type source uint8

const (
	signed source = iota
	binary
	packedRows
	packedCols
)

func bitLen(n int) int { return 1 + (n-1)/8 }

func idWidth(q int) int {
	switch {
	case q <= math.MaxUint8:
		return 1
	case q <= math.MaxUint16:
		return 2
	default:
		return 4
	}
}

func own[T any](s []T) []T {
	out := make([]T, len(s))
	copy(out, s)
	return out
}

// Pack encodes signed, row-major m-by-k A, grouping consecutive columns.
// width >= k uses one group and performs whole-row deduplication. Widths
// need not divide k. Use PackBinary for a bit-packed 0/1 dictionary.
func Pack(a []int8, m, k, width int) (*Plan, error) {
	return pack(a, nil, m, k, width, signed)
}

// PackBinary accepts a row-major 0/1 matrix and retains 1 bit per coefficient
// in each dictionary tuple, padding the last byte of each tuple with zeros.
func PackBinary(a []int8, m, k, width int) (*Plan, error) {
	return pack(a, nil, m, k, width, binary)
}

// PackBits accepts packed binary rows. Each row starts on a byte boundary,
// column c uses bit c%8 (least significant first). Padding bits are ignored.
func PackBits(a []byte, m, k, width int) (*Plan, error) {
	return pack(nil, a, m, k, width, packedRows)
}

// PackBitColumns is PackBits for column-major packed input, bit r%8 of row r.
func PackBitColumns(a []byte, m, k, width int) (*Plan, error) {
	return pack(nil, a, m, k, width, packedCols)
}

func pack(a []int8, raw []byte, m, k, width int, src source) (*Plan, error) {
	if m <= 0 || k <= 0 || width <= 0 || uint64(m) > math.MaxUint32 || m > math.MaxInt/k {
		return nil, ErrShape
	}
	rb, cb := bitLen(k), bitLen(m)
	switch src {
	case signed, binary:
		if len(a) != m*k {
			return nil, ErrShape
		}
	case packedRows:
		if len(raw) != m*rb {
			return nil, ErrShape
		}
	case packedCols:
		if len(raw) != k*cb {
			return nil, ErrShape
		}
	}
	width = min(k, width)
	p := &Plan{m: m, k: k, binary: src != signed}
	codes := make([]uint32, m)
	active := make([]bool, m)
	first := make([]byte, cb)
	for col := 0; col < k; {
		w := min(width, k-col)
		stride := w
		if p.binary {
			stride = bitLen(w)
		}
		g := group{col: col, width: w, stride: stride}
		key := make([]byte, stride)
		unique := make(map[string]uint32)
		count, fresh := 0, 0
		clear(first)
		for r := 0; r < m; r++ {
			nonzero := false
			if src == signed {
				row := a[r*k+col : r*k+col+w]
				for j, x := range row {
					key[j] = byte(x)
					nonzero = nonzero || x != 0
				}
			} else {
				clear(key)
				for j := 0; j < w; j++ {
					c := col + j
					var x byte
					switch src {
					case binary:
						x = byte(a[r*k+c])
						if x > 1 {
							return nil, ErrBinary
						}
					case packedRows:
						x = raw[r*rb+c/8] >> uint(c%8) & 1
					case packedCols:
						x = raw[c*cb+r/8] >> uint(r%8) & 1
					}
					key[j/8] |= x << uint(j%8)
					nonzero = nonzero || x != 0
				}
			}
			if !nonzero {
				codes[r] = 0
				continue
			}
			id := unique[string(key)]
			if id == 0 {
				g.q++
				id = uint32(g.q)
				unique[string(key)] = id
				g.dict = append(g.dict, key...)
				nnz := 0
				for _, v := range key {
					if p.binary {
						nnz += bits.OnesCount8(v)
					} else if v != 0 {
						nnz++
						if v != 1 {
							p.muls++
						}
					}
				}
				p.dictAdds += uint64(nnz - 1)
			}
			codes[r] = id
			count++
			if !active[r] {
				active[r] = true
				first[r/8] |= 1 << uint(r%8)
				fresh++
			}
		}
		col += w
		if g.q == 0 {
			continue
		} // empty groups need no descriptor or ID stream
		g.dict = own(g.dict)
		g.dense = count == m
		switch {
		case fresh == count:
			g.mode = write
		case fresh == 0:
			g.mode = add
		default:
			g.mode = mixed
			g.first = own(first)
		}
		p.active += fresh
		p.outAdds += uint64(count - fresh)
		p.peak = max(p.peak, g.q)
		switch idWidth(g.q) {
		case 1:
			g.ids8 = make([]uint8, m)
			for r, id := range codes {
				g.ids8[r] = uint8(id)
			}
		case 2:
			g.ids16 = make([]uint16, m)
			for r, id := range codes {
				g.ids16[r] = uint16(id)
			}
		case 4:
			g.ids32 = own(codes)
		}
		p.groups = append(p.groups, g)
	}
	p.groups = own(p.groups)
	return p, nil
}

// WorkLen returns the required number of int64 words, or -1 for an invalid n.
// A single table is reused across groups. An all-zero A needs no workspace.
func (p *Plan) WorkLen(n int) int {
	if p == nil || p.m == 0 || p.k == 0 || n <= 0 || n > math.MaxInt/max(p.m, p.k) {
		return -1
	}
	return p.peak * n
}

// Mul overwrites the row-major m-by-n dst with A*B. B is a row-major k-by-n
// matrix. The three buffers must not overlap. Extra work space is ignored.
// Each call evaluates the distinct tuples anew, with no cached RHS products.
func (p *Plan) Mul(dst, b, work []int64, n int) error {
	need := p.WorkLen(n)
	if need < 0 || len(dst) != p.m*n || len(b) != p.k*n {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	if p.active < p.m {
		clear(dst)
	}
	for i := range p.groups {
		g := &p.groups[i]
		table := work[:g.q*n]
		rhs := b[g.col*n : (g.col+g.width)*n]
		if n == 1 {
			g.build1(table, rhs, p.binary)
		} else {
			g.build(table, rhs, n, p.binary)
		}
		switch {
		case g.ids8 != nil:
			scatter(dst, table, n, g, g.ids8)
		case g.ids16 != nil:
			scatter(dst, table, n, g, g.ids16)
		default:
			scatter(dst, table, n, g, g.ids32)
		}
	}
	return nil
}

// First nonzero terms initialize sums. Zero coefficients are skipped, unit
// coefficients are copies, and every other coefficient uses signed multiply.
func (g *group) build1(table, rhs []int64, packed bool) {
	for i := range table {
		row := g.dict[i*g.stride : (i+1)*g.stride]
		var sum int64
		first := true
		if packed {
			for j, v := range row {
				for v != 0 {
					x := rhs[8*j+bits.TrailingZeros8(v)]
					if first {
						sum = x
						first = false
					} else {
						sum += x
					}
					v &= v - 1
				}
			}
		} else {
			for j, v := range row {
				if v == 0 {
					continue
				}
				x := rhs[j]
				if v != 1 {
					x *= int64(int8(v))
				}
				if first {
					sum = x
					first = false
				} else {
					sum += x
				}
			}
		}
		table[i] = sum
	}
}

func (g *group) build(table, rhs []int64, n int, packed bool) {
	for i := 0; i < g.q; i++ {
		row := g.dict[i*g.stride : (i+1)*g.stride]
		out := table[i*n : (i+1)*n]
		first := true
		if packed {
			for j, v := range row {
				for v != 0 {
					start := (8*j + bits.TrailingZeros8(v)) * n
					term(out, rhs[start:start+n], 1, first)
					first = false
					v &= v - 1
				}
			}
		} else {
			for j, v := range row {
				if v == 0 {
					continue
				}
				term(out, rhs[j*n:(j+1)*n], int64(int8(v)), first)
				first = false
			}
		}
	}
}

func term(out, x []int64, c int64, first bool) {
	if first {
		if c == 1 {
			copy(out, x)
			return
		}
		for j, v := range x {
			out[j] = c * v
		}
		return
	}
	if c == 1 {
		for j, v := range x {
			out[j] += v
		}
		return
	}
	for j, v := range x {
		out[j] += c * v
	}
}

func (g *group) initRow(r int) bool {
	return g.mode == write || (g.mode == mixed && g.first[r/8]&(1<<uint(r%8)) != 0)
}

func scatter[T uint8 | uint16 | uint32](dst, table []int64, n int, g *group, ids []T) {
	if n == 1 {
		if g.dense && g.mode == write {
			for r, id := range ids {
				dst[r] = table[int(id)-1]
			}
		} else if g.dense && g.mode == add {
			for r, id := range ids {
				dst[r] += table[int(id)-1]
			}
		} else {
			for r, id := range ids {
				if id == 0 {
					continue
				}
				v := table[int(id)-1]
				if g.initRow(r) {
					dst[r] = v
				} else {
					dst[r] += v
				}
			}
		}
		return
	}
	if n == 4 {
		for r, id := range ids {
			if id == 0 {
				continue
			}
			k := (int(id) - 1) * 4
			x, y := dst[4*r:4*r+4], table[k:k+4]
			if g.initRow(r) {
				x[0], x[1], x[2], x[3] = y[0], y[1], y[2], y[3]
			} else {
				x[0] += y[0]
				x[1] += y[1]
				x[2] += y[2]
				x[3] += y[3]
			}
		}
		return
	}
	for r, id := range ids {
		if id == 0 {
			continue
		}
		k := (int(id) - 1) * n
		x, y := dst[r*n:(r+1)*n], table[k:k+n]
		if g.initRow(r) {
			copy(x, y)
		} else {
			for j, v := range y {
				x[j] += v
			}
		}
	}
}

// Stats separates logical payload, Go descriptors and caller-provided scratch.
// No allocator size-class rounding, GC metadata, setup maps, dst or B included.
// IDGroups[b] counts groups with b-byte IDs. Patterns exclude implicit zero.
type Stats struct {
	Groups, Patterns, ActiveRows, PeakPatterns             int
	IDGroups                                               [5]int
	DictionaryBytes, IDBytes, MaskBytes, PayloadBytes      uint64
	MetadataBytes, RetainedBytes, WorkBytes                uint64
	WorkWords                                              int
	DictionaryAdds, OutputAdds, Additions, Multiplications uint64
}

// Stats reports scalar arithmetic for one full multiply with n RHS columns.
// It counts -1 as a non-unit coefficient, even if a compiler lowers it to negation.
func (p *Plan) Stats(n int) (Stats, error) {
	words := p.WorkLen(n)
	if words < 0 {
		return Stats{}, ErrShape
	}
	if uint64(words) > math.MaxUint64/8 || max(p.dictAdds+p.outAdds, p.muls) > math.MaxUint64/uint64(n) {
		return Stats{}, ErrStats
	}
	s := Stats{Groups: len(p.groups), ActiveRows: p.active, PeakPatterns: p.peak, WorkWords: words, WorkBytes: 8 * uint64(words),
		DictionaryAdds: p.dictAdds * uint64(n), OutputAdds: p.outAdds * uint64(n), Multiplications: p.muls * uint64(n)}
	s.Additions = s.DictionaryAdds + s.OutputAdds
	s.MetadataBytes = uint64(reflect.TypeOf(Plan{}).Size()) + uint64(cap(p.groups))*uint64(reflect.TypeOf(group{}).Size())
	for i := range p.groups {
		g := &p.groups[i]
		s.Patterns += g.q
		s.IDGroups[idWidth(g.q)]++
		s.DictionaryBytes += uint64(cap(g.dict))
		s.IDBytes += uint64(cap(g.ids8)) + 2*uint64(cap(g.ids16)) + 4*uint64(cap(g.ids32))
		s.MaskBytes += uint64(cap(g.first))
	}
	s.PayloadBytes = s.DictionaryBytes + s.IDBytes + s.MaskBytes
	s.RetainedBytes = s.MetadataBytes + s.PayloadBytes
	return s, nil
}
