package main

import (
	"fmatrix/factorgrid"
	"slices"
	"unsafe"
)

func (v knownLayer) storage() uint64 {
	return uint64(unsafe.Sizeof(v)) + uint64(cap(v.rows)+cap(v.cols))*uint64(unsafe.Sizeof(labelScale{}))
}
func (v knownLayer) gather(x, work []int64, width, col int) {
	for i := len(v.cols) - 1; i >= 0; i-- {
		s := v.cols[i]
		a := x[i*width+col] * s.scale
		if s.row < 0 {
			work[^s.row] += a
		} else {
			work[s.row] = a
		}
	}
}
func (v knownLayer) scatter(y, work []int64, width, col int) {
	for i, s := range v.rows {
		y[i*width+col] = s.scale * work[s.row]
	}
}

// The known colex order and scales eliminate dense recognition.
// The independent stream materializes neither interval lists nor
// Pascal tables with k rows. Use the same top sign as SubsetSums.
func (s layerSpec) stream(v knownLayer) plan {
	w := s.weights()
	if s.base == 2 && s.r&1 != 0 {
		for i, z := range w {
			w[i] = -z
		}
		v.rows = slices.Clone(v.rows)
		for i := range v.rows {
			v.rows[i].scale = -v.rows[i].scale
		}
	}
	p, err := factorgrid.CompileIntersection(s.k, w)
	if err != nil || p.Order() != s.size()-s.extra {
		panic("stream order")
	}
	st := p.Stats()
	return plan{fixedWork: true, words: p.WorkLen(), bytes: p.RetainedBytes() + v.storage(),
		mulCount: st.Multiplies + 2*s.size(), addCount: st.Additions + s.extra,
		mul: func(y, x, work []int64, width int) {
			for col := range width {
				v.gather(x, work, width, col)
				if err := p.MulWorkspace(work); err != nil {
					panic(err)
				}
				v.scatter(y, work, width, col)
			}
		}}
}

// A power kernel is a restriction of the k-fold tensor product of
// [1 1; Q 1]. Zero-fill on every right side. Every step works in
// place on consecutive half-blocks, sharing the first output.
func (s layerSpec) cube(v knownLayer) plan {
	if s.k > 14 || s.r*2 != s.k || s.base < 2 {
		panic("unsupported cube")
	}
	words := 1 << s.k
	masks := s.masks()
	pack := func(src []labelScale) []labelScale {
		out := make([]labelScale, len(src))
		for i, u := range src {
			id := int(masks[labelRank(u.row)][0])
			if u.row < 0 {
				id = ^id
			}
			out[i] = labelScale{id, u.scale}
		}
		return out
	}
	v = knownLayer{pack(v.rows), pack(v.cols)}
	mult := 2 * s.size()
	d := int64(s.base - 1)
	if d != 1 {
		mult += s.k * words / 2
	}
	return plan{fixedWork: true, words: words, bytes: v.storage() + 8,
		mulCount: mult, addCount: s.k*words + s.extra,
		mul: func(y, x, a []int64, width int) {
			for col := range width {
				clear(a)
				v.gather(x, a, width, col)
				for step := 1; step < words; step *= 2 {
					for i := 0; i < words; i += 2 * step {
						left, right := a[i:i+step], a[i+step:i+2*step]
						if d == 1 {
							for j, b := range left {
								z := b + right[j]
								left[j], right[j] = z, z+b
							}
						} else {
							for j, b := range left {
								z := b + right[j]
								left[j], right[j] = z, z+d*b
							}
						}
					}
				}
				v.scatter(y, a, width, col)
			}
		}}
}
