package cyclic

func findRun(v []Run, b uint32) int {
	lo, hi := 0, len(v)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if uint32(v[mid].End) <= b {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// At equal periods and equal or opposite steps, walk the two lists of
// runs simultaneously. y starts at b and wraps at most once. A right
// boundary is consumed only when the current overlap actually ends.
func ordered(x, y *runSignal, u, v []Run, z runAxes) int64 {
	m := z.d
	at := uint32(0)
	ax, by := 0, findRun(v, z.b)
	cx, cy := uint32(u[0].End), uint32(0)
	vx, vy := u[0].Value, y.last
	first, last := interval(v, by, m)
	if by < len(v) {
		vy = v[by].Value
	}
	if z.a == 1 {
		cy = last - z.b
	} else {
		cy = z.b - first + 1
	}
	var sum int64
	for {
		end := min(cx, cy)
		sum += int64(end-at) * int64(vx) * int64(vy)
		if end == m {
			break
		}
		at = end
		if at == cx {
			ax++
			if ax == len(u) {
				cx, vx = m, x.last
			} else {
				cx, vx = uint32(u[ax].End), u[ax].Value
			}
		}
		if at == cy {
			if z.a == 1 {
				by++
				if by > len(v) {
					by = 0
				}
			} else {
				by--
				if by < 0 {
					by = len(v)
				}
			}
			first, last = interval(v, by, m)
			cy += last - first
			vy = y.last
			if by < len(v) {
				vy = v[by].Value
			}
		}
	}
	return sum * int64(z.h)
}

func interval(v []Run, j int, m uint32) (uint32, uint32) {
	var lo uint32
	if j > 0 {
		lo = uint32(v[j-1].End)
	}
	if j < len(v) {
		m = uint32(v[j].End)
	}
	return lo, m
}
