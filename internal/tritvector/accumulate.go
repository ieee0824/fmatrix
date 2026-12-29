package tritvector

// Add2 adds A*B into dst in row order, without a second output buffer.
// As with Mul2, dst and the operands must be disjoint. The sum is int32.
// A caller building the complete product must bound the final sum.
func (p *Plan) Add2(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/16 || len(b) != 256 {
		return ErrShape
	}
	if !add2Native(dst, p.data, b, len(dst)/2) {
		update2Go(dst, p.data, b, len(dst)/2, true)
	}
	return nil
}

// CopyInto copies a prepared panel to caller-provided storage. Its
// address can be selected independently of the packed data. The result
// borrows storage, which must remain unchanged while it is in use.
func (p *Plan) CopyInto(storage []byte) (*Plan, error) {
	if p == nil || len(p.data) == 0 || len(storage) != len(p.data) {
		return nil, ErrShape
	}
	copy(storage, p.data)
	return &Plan{data: storage[:len(storage):len(storage)]}, nil
}
