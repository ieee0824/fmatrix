//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe)

package indexpanel

// Give every pair used on two or more remaining rows the same first
// chance as RelayProfit. Record assigned row counts before reusing the
// selector's row lists. Only this phase needs the 3840-byte selector.
func (s *relayBuild) repeatPass(n int, rows []peelMask, stats *bundleStats) []peelMask {
	var order [15]int
	count := 0
	for j := range n {
		if j == s.drop {
			continue
		}
		stats.free[j] = 256 - len(s.groups[j].terms)
		if stats.free[j] == 0 {
			continue
		}
		i := count
		for i > 0 && stats.free[order[i-1]] < stats.free[j] {
			order[i] = order[i-1]
			i--
		}
		order[i] = j
		count++
	}
	d := s.groups[s.drop].code
	live := relayRows(rows, d, s.zero)
	var selector relaySelector
	for _, j := range order[:count] {
		if len(live) == 0 {
			break
		}
		before := len(live)
		h := s.groups[j]
		s.links[j], live = selector.take(live, h.code, d, s.zero, len(h.terms), 1, false)
		stats.rows[j] = before - len(live)
		stats.pairs[j] = len(s.links[j].extra)
	}
	return live
}

// A repeat bundle preserves both original IDs in its recipe. Closing
// a host restores those IDs only on rows originally assigned to it.
func (s *relayBuild) release(n int, mask uint16) bool {
	changed := false
	d := s.groups[s.drop].code
	for h := range n {
		extra := s.links[h].extra
		if len(extra) == 0 || mask&(1<<h) != 0 {
			continue
		}
		g := s.groups[h]
		q := len(g.terms)
		for i, code := range g.code {
			if int(code) >= q {
				pair := extra[int(code)-q]
				g.code[i], d[i] = byte(pair), byte(pair>>8)
			}
		}
		s.links[h].extra = nil
		changed = true
	}
	return changed
}

// A singleton is a fresh slot owned by exactly one row. Even when a
// release causes two identical recipes, keep them as two slots: this
// is the candidate family for which the activation DP is exact.
func (s *relayBuild) fillSingles(n int, mask uint16, live []peelMask) int {
	d := s.groups[s.drop].code
	for h := range n {
		if len(live) == 0 {
			break
		}
		if mask&(1<<h) == 0 || h == s.drop {
			continue
		}
		g := s.groups[h]
		a := s.links[h].extra
		q := len(g.terms)
		count := min(256-q-len(a), len(live))
		if count == 0 {
			continue
		}
		dst := make([]uint16, len(a)+count)
		copy(dst, a)
		for j, item := range live[:count] {
			row := item[0]
			dst[len(a)+j] = uint16(g.code[row]) | uint16(d[row])<<8
			g.code[row], d[row] = byte(q+len(a)+j), s.zero
		}
		s.links[h].extra = dst
		live = live[count:]
	}
	return len(live)
}

func (s *relayBuild) bundle(n int, rows []peelMask, mode BundleMode) {
	if s.events == 0 {
		return
	}
	stats := bundleStats{total: s.events, m: len(rows)}
	live := s.repeatPass(n, rows, &stats)
	mask := ^uint16(0)
	switch mode {
	case BundleTrim:
		mask, _ = stats.trim()
	case BundlePaid, BundleBest:
		mask, _ = stats.choose(mode == BundlePaid)
	}
	if mode != BundleFill && mode != BundlePaid && s.release(n, mask) {
		live = relayRows(rows, s.groups[s.drop].code, s.zero)
	}
	s.events = len(live)
	if mode != BundleTrim && s.events > 0 {
		s.events = s.fillSingles(n, mask, live)
	}
}

// PackBundle retains the exact RelayPlan representation and multiplier.
// It changes the left-hand packing decision only.
func PackBundle(a []int8, m, k, start int, mode BundleMode) (*RelayPlan, error) {
	if mode > BundleBest || start < 0 || start >= k {
		return nil, ErrShape
	}
	rows, active, err := panelRows(a, m, k)
	if err != nil {
		return nil, err
	}
	var s relayBuild
	var b shortBuilder
	s.drop = -1
	for j := range k / 8 {
		s.groups[j], active = b.take(rows, active, k, start, ShortTrack)
		if active == (peelMask{}) {
			n := j + 1
			if n > 1 {
				s.selectDrop(n)
			}
			if s.drop >= 0 {
				s.bundle(n, rows, mode)
			}
			return s.emit(n, m, k)
		}
	}
	return nil, ErrShape
}
