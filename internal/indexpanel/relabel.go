//go:build !armprobe

package indexpanel

import "slices"

// PackRelabeled is an offline constructor for the same Matched product.
// label maps each original column to a distinct number in [0,128). This
// permits using the full dictionary even when the actual matrix is narrower.
// Only the constructor needs the relabeled list. The saved keys and any
// residual exceptions refer directly to the caller's original right operand.
func PackRelabeled(cols []byte, m, k, d int, layout MatchLayout, label []byte) (*Matched, error) {
	if k > 128 || m > 1<<24 || d > 16 || layout > MatchSingle || len(label) != k || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	var undo [128]byte
	for j := range undo {
		undo[j] = 255
	}
	for j, x := range label {
		if x >= 128 || undo[x] != 255 {
			return nil, ErrShape
		}
		undo[x] = byte(j)
	}
	renamed := make([]byte, len(cols))
	for i := range m {
		row := renamed[i*d : (i+1)*d]
		for n, j := range cols[i*d : (i+1)*d] {
			row[n] = label[j]
		}
		slices.Sort(row)
	}
	p, err := PackMatched(renamed, m, 128, d, layout)
	if err != nil {
		return nil, err
	}
	for slot := range p.key {
		for q, j := range p.key[slot] {
			if j != 255 {
				p.key[slot][q] = undo[j]
			}
		}
	}
	for i, x := range p.extra {
		p.extra[i] = x&^255 | uint32(undo[byte(x)])
	}
	p.body.k = k
	return p, nil
}
