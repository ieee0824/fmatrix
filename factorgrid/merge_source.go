package factorgrid

// A mergeEntry is a single nonzero in the chosen orientation. No two
// entries occupy the same coordinate. Their order is immaterial.
type mergeEntry struct {
	leaf, out int
	value     int64
}

func (s mergeSource) nonzeros(limit int) ([]mergeEntry, error) {
	n := 0
	for _, v := range s.data {
		if v != 0 {
			n++
			if n > limit {
				return nil, ErrMergeLimit
			}
		}
	}
	e := make([]mergeEntry, 0, n)
	for i := range s.leaves {
		for j := range s.outputs {
			if v := s.data[i*s.step+j*s.stride]; v != 0 {
				e = append(e, mergeEntry{i, j, v})
			}
		}
	}
	return e, nil
}
