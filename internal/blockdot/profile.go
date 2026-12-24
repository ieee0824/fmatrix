//go:build armprobe

package blockdot

import "fmatrix/proximity"

// RepeatedProfile is the dense baseline. It uses the same ARM counting
// pass as PackNear on each radius. Input dimensions have been checked.
func RepeatedProfile(src []int8, m, k int, p proximity.Policy) proximity.Profile {
	out := proximity.Profile{Segments: int64(m * (1 + (k-1)/p.Span)), ByRadius: make([]proximity.Count, p.Radius+1)}
	for r := range out.ByRadius {
		var records, groups int
		for i := range m {
			row := src[i*k : (i+1)*k]
			for len(row) > 0 {
				n := min(len(row), p.Span)
				v := nearCount(row[:n], r)
				records += v
				groups += v / 8
				if r == 0 && v != 0 {
					out.Occupied++
				}
				row = row[n:]
			}
		}
		out.ByRadius[r] = proximity.Count{Records: int64(records), Groups: int64(groups), Tail: int64(records - 8*groups)}
	}
	return out
}
