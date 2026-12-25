//go:build chainbench || armprobe

package blockdot

// Parent offsets define the change of basis. Neither the number of
// records nor the sign chosen to store them affects the basis.
func sameRouteParents(a, b []uint32) bool {
	for i, t := range a {
		if (t^b[i])>>28 != 0 {
			return false
		}
	}
	return true
}

// Subtract in postorder: the parent must still contain the original
// value when the last child is updated. Descending child order reverses
// restoreRoute's sequence of additions. A return from j resumes the
// search strictly below j with no traversal stack.
func subtractRoute(dst []int32, tags []uint32, radius int) {
	for root, t := range tags {
		if t>>28 != 0 || t&(routeUpper|routeLower) == 0 {
			continue
		}
		i, next := root, len(tags)
	walk:
		for {
			tag := tags[i]
			if tag&(routeUpper|routeLower) != 0 {
				lo := max(0, i-radius)
				for j := min(next-1, i+radius); j >= lo; j-- {
					if j != i && j+int(int32(tags[j])>>28) == i {
						i, next = j, len(tags)
						continue walk
					}
				}
			}
			if i == root {
				break
			}
			parent := i + int(int32(tag)>>28)
			v, u := dst[4*i:4*i+4], dst[4*parent:4*parent+4]
			for d := range v {
				v[d] = int32(uint32(v[d]) - uint32(u[d]))
			}
			i, next = parent, i
		}
	}
}

// MulRebased4 is a scratch-free alternative to Mul4 for any number of
// slabs. Store the running product in the current tree's difference
// coordinates. Transient residues can exceed signed int32; addition and
// subtraction are modulo 2^32 (including signed addition in restoreRoute).
// The final product is in range because k <= 131071.
func (p *CompactRoute4) MulRebased4(dst []int32, b []int8) error {
	if p == nil || p.q.m == 0 || len(dst) != 4*p.q.m || len(b) != 4*p.q.k {
		return ErrShape
	}
	q := &p.q
	data := q.data
	var old []uint32
	for h := 0; h < len(q.desc)/q.m; h++ {
		tags := q.desc[h*q.m : (h+1)*q.m]
		if h > 0 && !sameRouteParents(old, tags) {
			restoreRoute(dst, old, p.radius)
			subtractRoute(dst, tags, p.radius)
		}
		rhs := b[h*8192*4 : min(len(b), (h+1)*8192*4)]
		for i, t := range tags {
			var z [4]int32
			data = routeDot(&z, rhs, data, expandRoute(t))
			row := dst[4*i : 4*i+4]
			if h == 0 {
				copy(row, z[:])
			} else {
				for d := range row {
					row[d] = int32(uint32(row[d]) + uint32(z[d]))
				}
			}
		}
		old = tags
	}
	restoreRoute(dst, old, p.radius)
	return nil
}
