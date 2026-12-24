package rowspan

import "math/bits"

// See docs/CHAIN_CUTS.md. A run here consists of occupied slots, not
// the possibly padded dense interval selected to represent those slots.
func nextChange(mask []uint32, x, width int, invert uint32) int {
	for x < width {
		w := (mask[x/32] ^ invert) & (^uint32(0) << uint(x&31))
		if w != 0 {
			return min(width, x&^31+bits.TrailingZeros32(w))
		}
		x = x&^31 + 32
	}
	return width
}

type chainStats struct{ blocks, runs, outside int }

func (t chainStats) price(v chainPrice) chainPoint {
	key := t.blocks*v.block + t.runs*v.join + t.outside*v.pair + 3*(t.outside&3)*v.q
	if t.runs == 0 {
		key -= 10 * v.q
	} else if t.outside == 0 {
		key -= 26*v.q + v.w
	}
	return chainPoint{key, t.runs}
}

func (s *ChainSolver) separated(width, step int, mask []uint32, v chainPrice) (Chain, bool) {
	first := nextChange(mask, 0, width, 0)
	if first == width {
		return Chain{Instructions: 16}, true
	}
	align := step - 1
	// For widths at least eight, round up if the extra block
	// captures at least threshold slots. The very first block of
	// each run must also pay a join and needs one additional slot.
	threshold := 6
	if v.w != 1 {
		threshold = 5
	}
	var mixed, all chainStats
	total, pending, short := 0, 0, 0
	for start := first; start < width; {
		end := nextChange(mask, start, width, ^uint32(0))
		n := end - start
		total += n
		if n < 4 {
			pending += n
			short += n
			mixed.outside += n
		} else {
			if all.runs > 0 {
				left := (s.runs[all.runs-1].End + align) &^ align
				if pending > 1 || (start&^align)-left < 16-step {
					return Chain{}, false
				}
			}
			pending = 0
			// At least 4 occupied and 5 intervening empty slots per
			// stored run, so at most 456 within the largest segment.
			s.runs[all.runs] = Run{start, end}
			all.runs++
			all.blocks += (((end + align) &^ align) - (start &^ align) + 7) / 8
			length := relaxedLength(n, threshold)
			if length != 0 {
				mixed.runs++
			}
			mixed.blocks += length / 8
			if length < n {
				mixed.outside += n - length
			} else if length == n && start&align != 0 {
				mixed.outside++
			}
		}
		start = nextChange(mask, end, width, 0)
		if start < width && start-end < 5 {
			return Chain{}, false
		}
	}
	best := chainStats{outside: total}
	selected := best.price(v)
	complete := false
	if short == 0 {
		if full := all.price(v); full.beats(selected) {
			best, selected, complete = all, full, true
		}
	}
	if z := mixed.price(v); z.beats(selected) {
		best, selected, complete = mixed, z, false
	}
	cost, words := v.decode(selected.key)
	ans := Chain{Instructions: cost, Payload: 4 * words, Exceptions: best.outside}
	if best.runs == 0 {
		return ans, true
	}
	ans.Ranges = s.runs[:best.runs:best.runs]
	j := 0
	for _, r := range s.runs[:all.runs] {
		n := r.End - r.Start
		end := (r.End + align) &^ align
		length := relaxedLength(n, threshold)
		if complete {
			length = (end - (r.Start &^ align) + 7) &^ 7
		}
		if length == 0 {
			continue
		}
		x := max(0, end-length)
		if length <= n {
			x = (r.Start + align) &^ align
			if x+length > r.End {
				x -= step
			}
		}
		ans.Ranges[j] = Run{x, x + length}
		j++
	}
	return ans, true
}

func relaxedLength(n, threshold int) int {
	if n < 8 {
		if n > threshold {
			return 8
		}
		return 0
	}
	if n&7 >= threshold {
		return (n + 7) &^ 7
	}
	return n &^ 7
}
