package main

import (
	"fmt"

	"fmatrix/corner"
)

// Each non-leading signal has d common length-q intervals and a
// private one. Move the right common intervals alone to turn many
// overlaps on and off without changing either side's degrees.
func islands(q, d int, aligned, dense bool) pair {
	if d < 1 || d >= q {
		panic("bad island count")
	}
	h := q
	k := 6 * h * (q - 1)
	e, f := []corner.Entry{{Row: 0, Col: 0, Value: 1}}, []corner.Entry{{Row: 0, Col: 0, Value: 1}}
	for i := 1; i < q; i++ {
		for s := 0; s <= d; s++ {
			u := 6*s*h + i
			v := u + 2*h
			if aligned {
				v = u
			}
			if s == d {
				u = (6*i - 2) * h
				v = u
			}
			e = append(e, corner.Entry{Row: int32(i), Col: int32(u), Value: 1},
				corner.Entry{Row: int32(i), Col: int32(u + h), Value: -1})
			f = append(f, corner.Entry{Row: int32(v), Col: int32(i), Value: 1},
				corner.Entry{Row: int32(v + h), Col: int32(i), Value: -1})
		}
	}
	tag := "apart"
	if aligned {
		tag = "aligned"
	}
	name := fmt.Sprintf("%s-%d-%d", tag, q, d)
	if dense {
		return fromMarks(name, q, k, q, e, f)
	}
	// No m*k or k*n allocation. The oracle constructs the exact
	// matrix of overlaps, then sums its rows and columns.
	return pair{name: name, m: q, k: k, n: q, e: e, f: f, closed: func(dst []int64) {
		for i := range q {
			var sum int64
			for j := range q {
				z := 0
				switch {
				case i == 0 && j == 0:
					z = k
				case i == 0 || j == 0:
					z = (d + 1) * h
				default:
					if aligned {
						z = d * (h - max(i-j, j-i))
					}
					if i == j {
						z += h
					}
				}
				sum += int64(z)
				dst[i*q+j] = sum
				if i > 0 {
					dst[i*q+j] += dst[(i-1)*q+j]
				}
			}
		}
	}}
}
