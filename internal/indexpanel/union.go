//go:build !armprobe || unionprobe

package indexpanel

import (
	"unsafe"

	"fmatrix/internal/blockdot"
)

// Union discards columns that are zero throughout the left matrix.
// Positions in use need not be near each other. Every original right
// operand is gathered in the same order before building any subset sums.
type Union struct {
	words     []uint32
	positions []byte
	k, groups int
}

func unionMap(cols []byte, m, k, d int) ([]byte, [256]byte, error) {
	return activeMap(cols, m, k, d, 32)
}

func activeMap(cols []byte, m, k, d, limit int) ([]byte, [256]byte, error) {
	var index [256]byte
	if d < 1 || d > 32 || !validColumns(cols, m, k, d) {
		return nil, index, ErrShape
	}
	for _, x := range cols {
		index[x] = 1
	}
	n := 0
	for _, used := range index[:k] {
		n += int(used)
	}
	if n > limit {
		return nil, index, ErrShape
	}
	active := make([]byte, 0, n)
	for j, used := range index[:k] {
		if used != 0 {
			index[j] = byte(len(active))
			active = append(active, byte(j))
		}
	}
	return active, index, nil
}

// PackUnion takes a fixed number d of strictly increasing positions per
// row. Choose 3, 4 or 5 groups. At least one column per group must be
// live and at most 32 original columns may be live across all m rows.
func PackUnion(cols []byte, m, k, d, groups int) (*Union, error) {
	if groups < 3 || groups > 5 {
		return nil, ErrShape
	}
	active, index, err := unionMap(cols, m, k, d)
	if err != nil || len(active) < groups {
		return nil, ErrShape
	}
	return mappedUnion(cols, m, k, d, groups, active, &index), nil
}

func mappedUnion(cols []byte, m, k, d, groups int, active []byte, index *[256]byte) *Union {
	p := &Union{words: make([]uint32, m), positions: active, k: k, groups: groups}
	for i := range m {
		var mask uint32
		for _, x := range cols[i*d : (i+1)*d] {
			mask |= 1 << index[x]
		}
		p.words[i] = mask
	}
	return p
}

func (p *Union) Bytes() int { return 4*len(p.words) + len(p.positions) }
func (p *Union) WorkLen4() int {
	n, g := len(p.positions), p.groups
	// g-r narrow groups, then r groups that are one position wider.
	return 2*((g+n%g)<<(n/g)) + n
}

// Each row is four bytes. The returned slice aliases the last len(active)
// words of caller scratch. The gather remains inside the timed product.
func unionGather(active []byte, b []int8, space []uint32) []int8 {
	z := unsafe.Slice((*int8)(unsafe.Pointer(&space[0])), 4*len(active))
	for i, x := range active {
		j := int(x) * 4
		copy(z[4*i:4*i+4], b[j:j+4])
	}
	return z
}

func (p *Union) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*len(p.words) || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	n, g := len(p.positions), p.groups
	end := p.WorkLen4() - n
	rhs := unionGather(p.positions, b, w[end:])
	native := (n == 28 || n == 32) && quotaNative(rhs, w)
	var widths [5]int
	var bases [5]int
	at, base := 0, 0
	for j := range g {
		width := (n + j) / g
		widths[j], bases[j] = width, base
		ordinary(w[:end], rhs, base, at, width, native)
		at += width
		base += 1 << width
	}
	if native {
		// 0..2 are 28 positions. 3..5 are 32 positions.
		id := g - 3
		if n == 32 {
			id += 3
		}
		unionRows(&dst[0], &p.words[0], &w[0], len(p.words), id)
		return nil
	}
	unionGeneric(dst, p.words, w, g, &bases, &widths)
	return nil
}

func unionGeneric(dst []int32, words, w []uint32, g int, bases, widths *[5]int) {
	for i, word := range words {
		var sum [4]int32
		for j := range g {
			v := bases[j] + int(word&((1<<widths[j])-1))
			word >>= widths[j]
			for c := range 4 {
				sum[c] += int32(int16(w[2*v+c/2] >> (16 * (c & 1))))
			}
		}
		copy(dst[4*i:], sum[:])
	}
}

// UnionDense isolates the effect of dropping all-zero columns while
// keeping the same four-column dense kernel, including its row padding.
type UnionDense struct {
	dense     *blockdot.Dense4
	positions []byte
	m, k      int
}

func PackUnionDense(cols []byte, m, k, d int) (*UnionDense, error) {
	active, index, err := unionMap(cols, m, k, d)
	if err != nil {
		return nil, err
	}
	return activeDense(cols, m, k, d, active, &index)
}

func activeDense(cols []byte, m, k, d int, active []byte, index *[256]byte) (*UnionDense, error) {
	n := len(active)
	a := make([]int8, m*n)
	for i := range m {
		for _, x := range cols[i*d : (i+1)*d] {
			a[i*n+int(index[x])] = 1
		}
	}
	dense, err := blockdot.BindDense4(a, m, n)
	if err != nil {
		return nil, err
	}
	return &UnionDense{dense, active, m, k}, nil
}

func (p *UnionDense) Bytes() int    { return p.dense.Bytes() + len(p.positions) }
func (p *UnionDense) WorkLen4() int { return p.dense.WorkLen4() + len(p.positions) }
func (p *UnionDense) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.dense == nil || len(dst) != 4*p.m || len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	end := p.dense.WorkLen4()
	rhs := unionGather(p.positions, b, w[end:])
	if err := p.dense.Right4(rhs, w[:end]); err != nil {
		return err
	}
	return p.dense.Mul4(dst, w[:end])
}
