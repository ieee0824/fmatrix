package factorgrid

// coverShape records the maximum cost of a proper, nonempty prefix,
// a proper, nonempty suffix, and an arbitrary nonempty interval. A
// leaf has no such proper prefix or suffix. At each internal node all
// complete consecutive children of an interval can be joined for cost 1.
type coverShape struct{ prefix, suffix, any int }

// A group has count identical children followed by one child which
// can be shorter. Three identical children suffice for every extremum:
// an endpoint, a full interior child and another endpoint. The last
// child is always kept separately.
func coverGroup(full coverShape, count int, tail coverShape) coverShape {
	if count == 0 {
		return tail
	}
	k := min(count, 3)
	a := [4]coverShape{full, full, full, full}
	a[k] = tail
	v := coverShape{1, 1, 1}
	for i := 0; i <= k; i++ {
		p, s := a[i].prefix, a[i].suffix
		v.any = max(v.any, a[i].any)
		if p != 0 {
			if i > 0 {
				p++
			}
			v.prefix = max(v.prefix, p)
		}
		if s != 0 {
			if i < k {
				s++
			}
			v.suffix = max(v.suffix, s)
		}
		for j := i + 1; j <= k; j++ {
			// Endpoints both full, one partial, or both partial.
			x, y := a[i].suffix, a[j].prefix
			v.any = max(v.any, 1+x, 1+y)
			if x != 0 && y != 0 {
				u := x + y
				if j > i+1 {
					u++
				}
				v.any = max(v.any, u)
			}
		}
	}
	return v
}

// MergeScheduleTransposeRatio computes the sharp worst reverse
// addition ratio after optimizing each group of an ordered schedule.
// The optimum in the denominator is over all ordered common trees,
// also run in reverse. The contribution of inactive inputs is common
// to every tree. A binary matrix with two rows attains the bound for
// every active >= 2. Widths follow MergeScheduleWorstRatio. Time is
// linear in the number of levels, with constant extra storage.
func MergeScheduleTransposeRatio(active int, widths []int) (int, error) {
	if active < 0 || active > linearMax {
		return 0, ErrShape
	}
	if active < 2 && len(widths) == 0 {
		return 1, nil
	}
	d := active
	full := coverShape{any: 1}
	tail := full
	for _, b := range widths {
		if b < 2 || d < 2 {
			return 0, ErrShape
		}
		tail = coverGroup(full, (d-1)%b, tail)
		d = 1 + (d-1)/b
		if d > 1 {
			full = coverGroup(full, b-1, full)
		}
	}
	if d != 1 || active < 2 {
		return 0, ErrShape
	}
	return tail.any, nil
}
