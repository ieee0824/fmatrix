//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/coindex"
)

// PackActiveTrios drops all-zero source bytes before finding groups. The
// header retains original source IDs, so subsequent products consume the
// original right matrix. No gather or scatter is needed on the hot path.
func PackActiveTrios(a []int8, m, k, limit int) (*TrioPlan, error) {
	if k%8 != 0 || limit < 1 || limit > 3 {
		return nil, ErrShape
	}
	src, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	n, ids := compactActive(src)
	mode := [...]TrioMode{TrioSolo, TrioPairOps, TrioOps}[limit-1]
	var s trioSet
	var c coindex.TripleCosts
	s.costs(src.rows, n, mode, &c)
	p, err := s.emitTrios(src, mode, &c)
	if err != nil || n == k/8 {
		return p, err
	}
	p.k = k
	for i := range p.Groups() {
		code := p.data[stripHeader+4*i:]
		local := binary.LittleEndian.Uint16(code)
		count := local >> 12
		original := count << 12
		for j := range count {
			original |= uint16(ids[(local>>(4*j))&15]) << (4 * j)
		}
		binary.LittleEndian.PutUint16(code, original)
	}
	return p, nil
}

// compactActive shortens the private row buffer in place and preserves
// source coordinates for the right input.
func compactActive(src *BinaryLUT) (int, [16]byte) {
	m, k := src.m, src.k
	var present, ids [16]byte
	stride := k / 8
	for row := src.rows; len(row) > 0; row = row[stride:] {
		for j, x := range row[:stride] {
			present[j] |= x
		}
	}
	n := 0
	for j, x := range present[:stride] {
		if x != 0 {
			ids[n] = byte(j)
			n++
		}
	}
	// Keep a valid one-group representation even if every row is empty.
	n = max(n, 1)
	if n < stride {
		// Output never overtakes the next source, even inside a row.
		for i := range m {
			for j, g := range ids[:n] {
				src.rows[i*n+j] = src.rows[i*stride+int(g)]
			}
		}
		src.k = 8 * n
		src.rows = src.rows[:n*m]
	}
	return n, ids
}
