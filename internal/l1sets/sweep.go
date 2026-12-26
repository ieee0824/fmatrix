// Package l1sets counts cold write-allocate LRU misses for all relative
// cache-set offsets of two disjoint regions in a single pass.
package l1sets

const (
	Sets  = 128
	ways  = 4
	group = 16
)

// A Profile separates misses within each region from those caused by
// the two regions competing for a set. Access type 0 is load, 1 store.
type Profile struct {
	Floor [2]uint32
	Extra [2][Sets]uint32
}

type entry struct{ line, stamp uint32 }

type region struct {
	sets   [Sets][ways]entry
	latest [ways]uint32
	block  [ways][Sets / group]uint32
}

// A Sweep can be reused across intervals by assigning Sweep{}.
// Lines are identified within their own region. Move region 1, keep 0 fixed.
type Sweep struct {
	stamp  uint32
	data   [2]region
	Counts Profile
}

// Touch records a single cache line. The two regions move by complete lines
// without aliasing, so relative placement is just a cyclic set permutation.
func (s *Sweep) Touch(line uint32, pool, rw int) {
	s.stamp++
	if s.stamp == 0 {
		panic("l1sets: too many accesses")
	}
	own := &s.data[pool]
	i := int(line & (Sets - 1))
	row := &own.sets[i]
	depth := 0
	for depth < ways && (row[depth].stamp == 0 || row[depth].line != line) {
		depth++
	}
	if depth == ways {
		s.Counts.Floor[rw]++
		depth--
	} else {
		old := row[depth].stamp
		// 'depth' distinct lines from this region have been touched
		// since old. At least ways-depth more from the other region evict it.
		other := &s.data[1-pool]
		slot := ways - 1 - depth
		if other.latest[slot] > old {
			counts := &s.Counts.Extra[rw]
			for b, top := range other.block[slot] {
				if top <= old {
					continue
				}
				for j := b * group; j < (b+1)*group; j++ {
					if other.sets[j][slot].stamp <= old {
						continue
					}
					shift := i - j
					if pool == 1 {
						shift = -shift
					}
					counts[shift&(Sets-1)]++
				}
			}
		}
	}
	for k := depth; k > 0; k-- {
		row[k] = row[k-1]
	}
	row[0] = entry{line, s.stamp}
	// The timestamp of the kth most recent distinct line never decreases.
	// No invalidation is required for the maxima over sets or blocks.
	for k := 0; k <= depth; k++ {
		t := row[k].stamp
		own.latest[k] = max(own.latest[k], t)
		own.block[k][i/group] = max(own.block[k][i/group], t)
	}
}
