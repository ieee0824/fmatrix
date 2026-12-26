//go:build statesprobe

package indexpanel

// PackStateOrder takes only a public order of column positions and the
// lengths of the groups, never a product or precomputed state map.
// It is the integer-only second phase of PackStates for the ARM guest.
func PackStateOrder(a []int8, m, k int, recipe []byte, o StateOptions) (*StateTables, error) {
	if len(recipe) < 1 || recipe[0] < 1 || recipe[0] > 8 || len(recipe) <= int(recipe[0]) {
		return nil, ErrShape
	}
	c, err := stateTranspose(a, m, k)
	if err != nil {
		return nil, err
	}
	g := int(recipe[0])
	path := statePath{count: g, order: recipe[1+g:]}
	if len(c.live) != len(path.order) {
		return nil, ErrShape
	}
	var allowed [128]bool
	for _, j := range c.live {
		allowed[j] = true
	}
	for _, j := range path.order {
		if j >= 128 || !allowed[j] {
			return nil, ErrShape
		}
		allowed[j] = false
	}
	end := 0
	ids := make([]byte, m)
	for i, v := range recipe[1 : 1+g] {
		if v == 0 || end+int(v) > len(path.order) {
			return nil, ErrShape
		}
		// A cap violation must reject the input, even when the supplied
		// order is well formed. emit can trust the checked bound.
		if m > 256 {
			clear(ids)
			n := 1
			var s stateStage
			for _, j := range path.order[end : end+int(v)] {
				if !s.extend(ids, c.col[j], n) {
					return nil, ErrShape
				}
				n += s.splits
			}
		}
		end += int(v)
		path.cuts[i] = byte(end)
	}
	if end != len(path.order) {
		return nil, ErrShape
	}
	return c.emit(path, ids, o), nil
}
