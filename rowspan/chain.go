package rowspan

import "math/bits"

// ChainWidth matches the largest addressable four-column table segment.
const ChainWidth = 4096

// Chain describes a minimum-cost row segment. The ranges are half-open,
// ordered and disjoint. Payload excludes the common descriptor. Instructions
// is the model for one row of the ARM four-column streaming kernel, including
// the row dispatch, not the cost of choosing or packing the representation.
type Chain struct {
	Ranges                            []Run
	Exceptions, Payload, Instructions int
}

// ChainSolver can be reused for every segment. Its zero value is ready to use.
// The returned Ranges slice is valid only until the next call to Select.
type ChainSolver struct {
	tape [ChainWidth + 1]uint16
	runs [ChainWidth / 8]Run
}

// The first four states group paths by the covered count modulo four
// (outside count for open paths). State 4 preserves complete covers.
const cover = 4
const unreachable = 1 << 30

type chainPoint struct{ key, runs int }

func (v chainPoint) beats(old chainPoint) bool {
	return v.key < old.key || v.key == old.key && v.runs < old.runs
}

// A key encodes lexicographic order in one signed ARM word. In comparing
// histories at the same cut the common prefix and endpoint terms cancel:
// the spread is <=4096 words and <=19*4096 doubled instructions before
// terminal adjustments. Either component can be negative before closing.
type chainPrice struct{ q, w, block, join, pair int }

func newPrice(obj Objective) chainPrice {
	q, w := 1<<13, 1
	if obj == Bytes {
		q, w = 1, 1<<17
	}
	return chainPrice{q, w, 108*q + 4*w, 14*q + w, 19*q + w}
}

func (v chainPrice) decode(key int) (instructions, words int) {
	key += 64 * v.q
	if v.w == 1 {
		return key >> 14, key & 8191
	}
	return (key & 131071) >> 1, key >> 17
}

// Select minimizes (Instructions,Payload) for Loops or the reverse for
// Bytes, then the number of ranges. Width is 1..ChainWidth and alignment
// 1 or 2. The bit order and zero padding match SelectMask. No allocation.
// See docs/ROW_CHAINS.md for the recurrence and traceback.
func (s *ChainSolver) Select(width, alignment int, mask []uint32, objective Objective) (Chain, error) {
	if s == nil || width < 1 || width > ChainWidth || (alignment != 1 && alignment != 2) ||
		objective > Bytes || len(mask) != (width+31)/32 ||
		width&31 != 0 && mask[len(mask)-1]>>uint(width&31) != 0 {
		return Chain{}, ErrInput
	}
	v := newPrice(objective)
	if q, ok := s.separated(width, alignment, mask, v); ok {
		return q, nil
	}
	return s.scan((width+7)&^7, alignment, mask, v), nil
}

func (s *ChainSolver) scan(pad, step int, mask []uint32, v chainPrice) Chain {
	var best [5]chainPoint
	for i := 1; i < cover; i++ {
		best[i].key = unreachable
	}
	var open [8][5]chainPoint
	var seen [8]uint8
	// A mixed optimum needs at least q nonempty slots in either
	// outside block of a range. Complete covers can afford one fewer
	// because removing a block may also introduce the first exception.
	q := 6
	if v.w != 1 {
		q = 5
	}
	cell := uint32(1<<uint(step) - 1)
	p, i := 0, 0
	clear(s.tape[:pad/step+1])
	for base := 0; base <= pad; base += 16 {
		window := neighborhood(mask, base)
		stop := min(base+16, pad+step)
		if window == 0 || window == ^uint32(0) {
			// Neither a block of zeros nor the interior of a fully
			// occupied run needs any updates to the open frontier.
			if window != 0 {
				best[cover].key = unreachable
				p += stop - base
			}
			i += (stop - base) / step
			continue
		}
		for x := base; x < stop; x += step {
			prev, next := window&255, (window>>8)&255
			behind, ahead := prev>>uint(8-step), next&cell
			phase := x & 7
			var finish, begin uint8
			if x >= 8 && (behind != 0 || phase == 0) && next != 255 {
				count := bits.OnesCount8(uint8(prev))
				if count >= q {
					finish = 15
				}
				if count >= q-1 && ahead == 0 {
					finish |= 16
				}
			}
			if x+8 <= pad && behind != cell {
				count := bits.OnesCount8(uint8(next))
				if count >= q {
					begin = 15
				}
				if count >= q-1 && behind == 0 && best[cover].key != unreachable {
					begin |= 16
				}
			}
			finish &= seen[phase]
			if finish|begin != 0 {
				offset := (x/8)*v.block - p*v.pair
				flags := uint16(p&3) << 10
				for live := finish; live != 0; live &= live - 1 {
					e := bits.TrailingZeros8(live)
					c := (p - e) & 3
					if e == cover {
						c = cover
					}
					z := open[phase][e]
					z.key += offset
					if z.beats(best[c]) {
						best[c] = z
						flags |= 1 << uint(c)
					}
				}
				for live := begin; live != 0; live &= live - 1 {
					c := bits.TrailingZeros8(live)
					z := best[c]
					if z.key == unreachable {
						continue
					}
					e := (p - c) & 3
					if c == cover {
						e = cover
					}
					z.key += v.join - offset
					z.runs++
					if seen[phase]&(1<<uint(e)) == 0 || z.beats(open[phase][e]) {
						open[phase][e] = z
						seen[phase] |= 1 << uint(e)
						flags |= 1 << uint(5+e)
					}
				}
				s.tape[i] = flags
			}
			if ahead != 0 {
				best[cover].key = unreachable
				p += bits.OnesCount8(uint8(ahead))
			}
			window >>= uint(step)
			i++
		}
	}
	if p == 0 {
		return Chain{Instructions: 16}
	}
	// Compare pure sparse, pure dense, and the relaxed mixed scores.
	choice := chainPoint{key: p*v.pair + (3*(p&3)-10)*v.q}
	state := -1
	if z := best[cover]; z.key != unreachable {
		z.key += p*v.pair - 26*v.q - v.w
		if z.beats(choice) {
			choice, state = z, cover
		}
	}
	for c := 0; c < cover; c++ {
		z := best[c]
		if z.key == unreachable {
			continue
		}
		z.key += p*v.pair + 3*((p-c)&3)*v.q
		if z.beats(choice) {
			choice, state = z, c
		}
	}
	cost, words := v.decode(choice.key)
	ans := Chain{Exceptions: p, Payload: 4 * words, Instructions: cost}
	if state < 0 {
		return ans
	}
	ans.Ranges = s.runs[:choice.runs:choice.runs]
	blocks := s.restore(ans.Ranges, i-1, step, state)
	ans.Exceptions = words - 4*blocks - choice.runs
	if state == cover {
		ans.Exceptions++
	}
	return ans
}

// A tape cell records updates to five closed and five open states, plus
// the low two bits of the prefix population. On a backward traversal
// those bits suffice to change coordinates at the ends of each interval.
func (s *ChainSolver) restore(out []Run, i, step, c int) (blocks int) {
	for j := len(out) - 1; j >= 0; j-- {
		for s.tape[i]&(1<<uint(c)) == 0 {
			i--
		}
		end := i * step
		e := cover
		if c != cover {
			e = (int(s.tape[i]>>10) - c) & 3
		}
		for i -= 8 / step; s.tape[i]&(1<<uint(5+e)) == 0; i -= 8 / step {
		}
		out[j] = Run{i * step, end}
		blocks += (end - i*step) / 8
		if c != cover {
			c = (int(s.tape[i]>>10) - e) & 3
		}
	}
	return
}
