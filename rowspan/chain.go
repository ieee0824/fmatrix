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
	return s.scan((width+7)&^7, alignment, mask, newPrice(objective)), nil
}

func (s *ChainSolver) scan(pad, step int, mask []uint32, v chainPrice) Chain {
	var best [5]chainPoint
	for i := 1; i < cover; i++ {
		best[i].key = unreachable
	}
	var open [8][5]chainPoint
	var seen [8]uint8
	p, i := 0, 0
	var data uint32
	for x := 0; x <= pad; x += step {
		if x&31 == 0 && x < pad {
			data = mask[x/32]
		}
		q := x & 7
		offset := (x/8)*v.block - p*v.pair
		flags := uint16(p&3) << 10
		// Only an earlier cut with the same phase can close here.
		for live := seen[q]; live != 0; live &= live - 1 {
			e := bits.TrailingZeros8(live)
			c := (p - e) & 3
			if e == cover {
				c = cover
			}
			z := open[q][e]
			z.key += offset
			if z.beats(best[c]) {
				best[c] = z
				flags |= 1 << uint(c)
			}
		}
		if x+8 <= pad {
			for c, z := range best {
				if z.key == unreachable {
					continue
				}
				e := (p - c) & 3
				if c == cover {
					e = cover
				}
				z.key += v.join - offset
				z.runs++
				if seen[q]&(1<<uint(e)) == 0 || z.beats(open[q][e]) {
					open[q][e] = z
					seen[q] |= 1 << uint(e)
					flags |= 1 << uint(5+e)
				}
			}
		}
		s.tape[i] = flags
		i++
		u := data & uint32(1<<uint(step)-1)
		if u != 0 {
			best[cover].key = unreachable
			p += bits.OnesCount8(uint8(u))
		}
		data >>= uint(step)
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
