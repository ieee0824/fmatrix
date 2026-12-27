//go:build !armprobe || translateprobe

package indexpanel

import "math/bits"

// TranslateMode selects source search and segmentation for a general
// binary left matrix. No mode assumes a row order or a fixed weight.
type TranslateMode byte

const (
	TranslateLiteral TranslateMode = 1 + iota // one length and a list per row
	TranslateForward                          // greedy longest, forward with addition only
	TranslateSigned                           // greedy longest, either direction and sign
	TranslateAnchor                           // minimum bytes for unrestricted first-row anchors
	TranslateDelta                            // consider sparse deltas for one longest source per start
	TranslateWindow                           // all signs and sources, every read at most 64 rows back
	TranslatePair                             // add period-two shifts to TranslateDelta
	TranslateBlend                            // union of TranslatePair and TranslateWindow
	TranslateCount                            // minimum number of records with periods one and two
	TranslatePrefix                           // only positive, forward references to row zero
)

const (
	shiftTwo  byte = 4
	shiftRaw  byte = 8 // next bit flags the odd offsets of a period-two match
	shiftSpan      = 64
	shiftTag       = 144
)

func shiftWeight(a shiftMask) int {
	return bits.OnesCount64(a[0]) + bits.OnesCount64(a[1])
}
func shiftXor(a, b shiftMask) shiftMask { return shiftMask{a[0] ^ b[0], a[1] ^ b[1]} }
func shiftStep(f byte) int              { return 1 + int((f&shiftTwo)>>2) }
func shiftDir(f byte) int               { return 1 - int(f&shiftReverse) }

// The tie break is the number of four-lane additions or subtractions
// starting each literal or delta at zero. An anchor needs one extra
// operation to infer its shift, then skips that first shifted output.
type shiftPrice struct{ size, adds int }

func (u shiftPrice) less(v shiftPrice) bool {
	return u.size < v.size || u.size == v.size && u.adds < v.adds
}
func (u shiftPrice) plus(v shiftPrice) shiftPrice {
	return shiftPrice{u.size + v.size, u.adds + v.adds}
}
func shiftLiteralPrice(x shiftMask) shiftPrice {
	n := shiftWeight(x)
	return shiftPrice{1 + n, n}
}

// Every match has a 5-byte descriptor and one length-prefixed list
// per residue. For subtraction the correction is a sum, so the first
// child row is never more expensive than a literal list of its terms.
func shiftPriceOf(x []shiftMask, t int, c shiftMatch, sparse bool) (shiftMatch, shiftPrice) {
	n := shiftStep(c.flags)
	cost := shiftPrice{5 + n, int(c.length)}
	for j := 0; j < n; j++ {
		w := shiftWeight(x[t+j])
		if sparse && c.flags&shiftSubtract == 0 {
			z := shiftWeight(shiftXor(x[t+j], x[int(c.from)+j*shiftDir(c.flags)]))
			if z < w {
				w = z
				c.flags |= shiftRaw << j
			}
		}
		cost.size += w
		cost.adds += w
	}
	return c, cost
}

// For fixed t and source, an end u costs dp[u]+(0,u) plus a constant.
// A suffix remains legal as long as it has at least step+1 rows.
// Thus max(t+step,t+length[t]) never moves right when t decreases.
// For a missing match the code uses hi=t instead: either bound empties
// the deque since all retained ends exceed t+step. A deque per period
// evaluates every prefix of the longest match in linear time.
type shiftDeque struct {
	indices []int
	first   int
}

func shiftEndScore(dp []shiftPrice, i int) shiftPrice {
	v := dp[i]
	v.adds += i
	return v
}
func (q *shiftDeque) end(dp []shiftPrice, lo, hi int) int {
	for q.first < len(q.indices) && q.indices[q.first] > hi {
		q.first++
	}
	if lo > hi {
		return 0
	}
	key := shiftEndScore(dp, lo)
	for q.first < len(q.indices) && key.less(shiftEndScore(dp, q.indices[len(q.indices)-1])) {
		q.indices = q.indices[:len(q.indices)-1]
	}
	q.indices = append(q.indices, lo)
	return q.indices[q.first]
}

func shiftChange(a, b shiftMask) shiftDiff {
	return shiftDiff{b[0] &^ a[0], b[1] &^ a[1], a[0] &^ b[0], a[1] &^ b[1]}
}

// Lengths for all four orientations and every backward distance. A
// forward match retains its distance d. Reverse reading increases the
// age of each successive parent by two, so it advances to d+2.
type shiftWindow struct {
	length [4][shiftSpan + 3]uint16
}

func (w *shiftWindow) choose(x []shiftMask, t int, dp []shiftPrice, choice *shiftMatch) {
	if t+1 == len(x) {
		return
	}
	var end [shiftSpan + 1]int
	at := t + 2
	for j := 2; j <= min(shiftSpan, len(x)-t); j++ {
		if shiftEndScore(dp, t+j).less(shiftEndScore(dp, at)) {
			at = t + j
		}
		end[j] = at
	}
	right := shiftChange(x[t], x[t+1])
	left := shiftDiff{right[2], right[3], right[0], right[1]}
	for d := 1; d <= min(t, shiftSpan); d++ {
		p := t - d
		f := shiftChange(x[p], x[p+1])
		var r shiftDiff
		if p > 0 {
			r = shiftChange(x[p], x[p-1])
		}
		hit := [4]bool{d > 1 && f == right, d > 1 && f == left, d+2 <= shiftSpan && p > 0 && r == right, d+2 <= shiftSpan && p > 0 && r == left}
		for flag, ok := range hit {
			z := uint16(1)
			if ok {
				z = 1 + max(1, w.length[flag][d+(flag&2)])
				if flag < 2 {
					z = min(z, uint16(d))
				}
			}
			w.length[flag][d] = z
			if z <= 1 {
				continue
			}
			u := end[z]
			c, cost := shiftPriceOf(x, t, shiftMatch{uint16(p), uint16(u - t), byte(flag)}, true)
			if total := cost.plus(dp[u]); total.less(dp[t]) {
				dp[t] = total
				*choice = c
			}
		}
	}
}

func shiftParse(x []shiftMask, mode TranslateMode) ([]shiftMatch, shiftPrice) {
	m := len(x)
	choice := make([]shiftMatch, m)
	if mode == TranslatePrefix {
		return choice, shiftPrefixes(x, choice)
	}
	var whole, pair []shiftMatch
	if mode != TranslateLiteral && mode != TranslateWindow {
		whole = shiftMatches(x, 1, mode != TranslateForward)
	}
	if mode == TranslatePair || mode == TranslateBlend || mode == TranslateCount {
		pair = shiftMatches(x, 2, true)
	}
	if mode <= TranslateSigned {
		var total shiftPrice
		for t := 0; t < m; {
			c, cost := shiftMatch{length: 1}, shiftLiteralPrice(x[t])
			if whole != nil && whole[t].length > 1 {
				c, cost = shiftPriceOf(x, t, whole[t], true)
			}
			choice[t] = c
			total = total.plus(cost)
			t += int(c.length)
		}
		return choice, total
	}
	// For record count use (records, bytes - position) as the DP key.
	// Adding the position in shiftEndScore then cancels it exactly.
	dp := make([]shiftPrice, m+1)
	if mode == TranslateCount {
		dp[m].adds = -m
	}
	var deques [2]shiftDeque
	var win shiftWindow
	parents := [2][]shiftMatch{whole, pair}
	for i, v := range parents {
		if v != nil {
			deques[i].indices = make([]int, 0, m)
		}
	}
	for t := m - 1; t >= 0; t-- {
		dp[t] = shiftLiteralPrice(x[t]).plus(dp[t+1])
		if mode == TranslateCount {
			dp[t] = shiftPrice{1 + dp[t+1].size, dp[t+1].adds + 1 + shiftLiteralPrice(x[t]).size}
		}
		choice[t].length = 1
		for i, src := range parents {
			if src == nil {
				continue
			}
			c := src[t]
			u := deques[i].end(dp, t+i+2, t+int(c.length))
			if u == 0 {
				continue
			}
			c.length = uint16(u - t)
			if i == 1 {
				c.flags |= shiftTwo
			}
			c, cost := shiftPriceOf(x, t, c, mode != TranslateAnchor)
			if mode == TranslateCount {
				cost = shiftPrice{1, cost.size + u - t}
			}
			if total := cost.plus(dp[u]); total.less(dp[t]) {
				dp[t] = total
				choice[t] = c
			}
		}
		if mode == TranslateWindow || mode == TranslateBlend {
			win.choose(x, t, dp, &choice[t])
		}
	}
	if mode == TranslateCount {
		total := shiftPrice{size: dp[0].adds}
		for t := 0; t < m; {
			c := choice[t]
			if c.length == 1 {
				total.adds += shiftWeight(x[t])
			} else {
				_, cost := shiftPriceOf(x, t, c, true)
				total.adds += cost.adds
			}
			t += int(c.length)
		}
		return choice, total
	}
	return choice, dp[0]
}
