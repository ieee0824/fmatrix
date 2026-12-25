package rankpack

// ConsecutiveGapResidues strengthens ConsecutiveGap with a shortest-path
// certificate for every finite string of short failure intervals. A true
// second result certifies the exact maximum R-C and R<=2*C for all widths.
// The extra test takes O(k^2) time and O(k) space, independent of width.
func ConsecutiveGapResidues(limits []uint32, width uint32) (uint64, bool) {
	if g, ok := ConsecutiveGap(limits, width); ok {
		return g, true
	}
	w, _ := FirstGap(limits)
	if !residueCertificate(limits, w.Skip) {
		return 0, false
	}
	if uint64(width) < w.Width {
		return 0, true
	}
	period := uint64(len(limits)) + 1 + w.Skip + 2 + uint64(limits[len(limits)-1])
	return 1 + (uint64(width)-w.Width)/period, true
}

// A first gap exists, so k+e < B <= 2^32. In particular k*L, k*e
// and k*(D-j) are strictly below 2^64. Never form (A+B)*j directly.
func residueCertificate(limits []uint32, e uint64) bool {
	k := uint64(len(limits)) + 1
	b := uint64(limits[len(limits)-1]) + 1
	l := b - k + e + 1
	cap := k * e
	type step struct{ rank, weight uint64 }
	var steps []step
	for i, d := range limits {
		j, length := uint64(i+1), uint64(d)+1
		if length == b {
			break
		}
		paid, due := k*(length-j), l*j
		if paid < due {
			return false
		}
		if paid-due < cap {
			steps = append(steps, step{j, paid - due})
		}
	}
	if cap <= l {
		return true
	}
	dist := make([]uint64, k)
	done := make([]bool, k)
	for i := 1; i < len(dist); i++ {
		dist[i] = cap
	}
	for {
		u, best := uint64(0), cap
		for i, d := range dist {
			if !done[i] && d < best {
				u, best = uint64(i), d
			}
		}
		if best == cap {
			return true
		}
		// Residue zero represents k, for which the target is nonpositive.
		if u > 0 && l*u < cap-best {
			return false
		}
		done[u] = true
		for _, s := range steps {
			v := (u + s.rank) % k
			if dist[v] > best && s.weight < dist[v]-best {
				dist[v] = best + s.weight
			}
		}
	}
}
