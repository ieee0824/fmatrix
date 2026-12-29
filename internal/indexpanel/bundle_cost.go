//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe && duoprobe && regscanprobe && slotsprobe && relayprobe && bundleprobe)

package indexpanel

// Fixed costs measured in the relay ARMv6 build. Only used to pick a
// packing. Correctness does not depend on the host matching this model.
const (
	bundleEvent = 13
	bundlePair  = 10
	bundleOpen  = 61
	bundleLimit = 15 * bundleOpen
)

type BundleMode uint8

const (
	BundleFill BundleMode = iota // take repeated pairs, then any available slots
	BundleTrim                   // drop costly hosts, leave all other rows as events
	BundlePaid                   // retain all repeated pairs and optimize singletons
	BundleBest                   // also allow closing a host and releasing its rows
)

type bundleStats struct {
	free, rows, pairs [16]int // free before choosing any repeated pairs
	total, m          int
}

func (s *bundleStats) closure() int { return 33 + 6*((s.m+255)/256) }

// Only the original repeat bundles may be retained. Without singleton
// additions, a host is either kept in full or dropped. The bonus for
// emptying the correction stream is the sole interaction between hosts.
func (s *bundleStats) trim() (uint16, int) {
	var best, all uint16
	gain, joint, covered := 0, 0, 0
	for h, a := range s.pairs {
		if a == 0 {
			continue
		}
		v := bundleEvent*s.rows[h] - bundlePair*a - bundleOpen
		all |= 1 << h
		joint += v
		covered += s.rows[h]
		if v > 0 {
			best |= 1 << h
			gain += v
		}
	}
	if covered == s.total && covered > 0 && joint+s.closure() > gain {
		return all, joint + s.closure()
	}
	return best, gain
}

// A retained bundle of r rows saves r-1 slots relative to assigning
// one fresh pair per row. Use the same savings twice: they enlarge the
// effective coverage and refund the per-slot price. Every open host can
// keep all its repeat bundles, even if other hosts are dropped.
func (s *bundleStats) choose(lock bool) (uint16, int) {
	if s.total == 0 {
		return 0, 0
	}
	var fixed, optional uint16
	offset, gain := 0, 0
	for h, c := range s.free {
		if c == 0 {
			continue
		}
		d := s.rows[h] - s.pairs[h]
		refund := bundlePair*d - bundleOpen
		if refund >= 0 || lock && d > 0 {
			fixed |= 1 << h
			offset += c + d
			gain += refund
		} else {
			optional |= 1 << h
		}
	}
	bonus := s.closure()
	if offset >= s.total {
		return fixed, gain + (bundleEvent-bundlePair)*s.total + bonus
	}
	gain += (bundleEvent - bundlePair) * offset
	if optional == 0 {
		return fixed, gain
	}
	more, delta := s.open(optional, s.total-offset, bonus)
	return fixed | more, gain + delta
}

// For each attainable cost keep only the largest effective capacity.
// The high half stores 1+capacity, the low half the selected mask.
// Optional hosts save at most six slots each. Fixed hosts and the row
// count can exceed 16 bits and are handled outside this array.
func (s *bundleStats) open(optional uint16, need, bonus int) (uint16, int) {
	var dp [bundleLimit + 1]uint32
	dp[0] = 1 << 16
	end := 0
	for h, c := range s.free {
		if optional&(1<<h) == 0 {
			continue
		}
		d := s.rows[h] - s.pairs[h]
		cost := bundleOpen - bundlePair*d
		push := uint32(c+d)<<16 | 1<<h
		for j := end; j >= 0; j-- {
			if dp[j] == 0 {
				continue
			}
			v := dp[j] + push
			if v>>16 > dp[j+cost]>>16 {
				dp[j+cost] = v
			}
		}
		end += cost
	}
	var mask uint16
	gain := 0
	for j, v := range dp[1 : end+1] {
		if v == 0 {
			continue
		}
		c := int(v>>16) - 1
		score := (bundleEvent-bundlePair)*min(c, need) - (j + 1)
		if c >= need {
			score += bonus
		}
		if score > gain {
			mask, gain = uint16(v), score
		}
	}
	return mask, gain
}
