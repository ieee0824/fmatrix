//go:build !armprobe

package indexpanel

import (
	"cmp"
	"math/bits"
	"slices"
)

// RunTables preserves all subset sums and the scan width. The left
// matrix stores a low-index permutation and a short list of consecutive
// vector additions in place of one pair of indices per sum.
type RunTables struct {
	base          SubsetTables
	parts         [3]sumRuns
	start         [3]int
	entries, work int
}

type sumRuns struct {
	low []byte
	// Low start, count and high index occupy the low three bytes.
	cmd []uint32
}

// Each bit names a high mask accepting this particular low mask.
// Local subsets have at most 14 bits, hence at most 128 masks per half.
type neighbors [2]uint64

func (a neighbors) accepts(i int) bool { return a[i/64]>>(i%64)&1 != 0 }

func (a neighbors) distance(b neighbors) int {
	return bits.OnesCount64(a[0]^b[0]) + bits.OnesCount64(a[1]^b[1])
}

// Pad the order with zero at both ends. The Hamming-length of the
// tour counts every run twice. Merge equal neighborhoods and solve the
// resulting very small TSP exactly. For larger alphabets use lexical order.
func orderNeighbors(types []neighbors) []int {
	n := len(types)
	path := make([]int, n)
	if n > 8 || n <= 1 {
		for i := range path {
			path[i] = i
		}
		return path
	}
	type cell struct{ cost, prev int16 }
	dp := make([]cell, n<<n)
	for set := 1; set < 1<<n; set++ {
		for j, t := range types {
			if set>>j&1 == 0 {
				continue
			}
			prior := set ^ (1 << j)
			item := cell{32767, -1}
			if prior == 0 {
				item.cost = int16(t.distance(neighbors{}))
			}
			for k, p := range types {
				if prior>>k&1 == 0 {
					continue
				}
				v := dp[n*prior+k].cost + int16(t.distance(p))
				if v < item.cost {
					item = cell{v, int16(k)}
				}
			}
			dp[n*set+j] = item
		}
	}
	set := 1<<n - 1
	end, best := 0, int16(32767)
	for j, t := range types {
		v := dp[n*set+j].cost + int16(t.distance(neighbors{}))
		if v < best {
			end, best = j, v
		}
	}
	for k := n - 1; k >= 0; k-- {
		path[k] = end
		cell := dp[n*set+end]
		set ^= 1 << end
		end = int(cell.prev)
	}
	return path
}

func compileRuns(part subsetPart) sumRuns {
	n := len(part.cols)
	hi := 1 << ((n + 1) / 2)
	var inc [128]neighbors
	var low []byte
	for _, r := range part.recipes {
		i, j := byte(r), r>>8
		if inc[i] == (neighbors{}) {
			low = append(low, i)
		}
		inc[i][j/64] |= 1 << (j % 64)
	}
	slices.SortFunc(low, func(x, y byte) int {
		if c := cmp.Compare(inc[x][1], inc[y][1]); c != 0 {
			return c
		}
		if c := cmp.Compare(inc[x][0], inc[y][0]); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	var types []neighbors
	var starts []int
	for i, x := range low {
		if i == 0 || inc[low[i-1]] != inc[x] {
			types = append(types, inc[x])
			starts = append(starts, i)
		}
	}
	starts = append(starts, len(low))
	order := orderNeighbors(types)
	var program sumRuns
	for _, k := range order {
		program.low = append(program.low, low[starts[k]:starts[k+1]]...)
	}
	for h := range hi {
		for i := 0; i < len(low); {
			if !inc[program.low[i]].accepts(h) {
				i++
				continue
			}
			from := i
			for i < len(low) && inc[program.low[i]].accepts(h) {
				i++
			}
			program.cmd = append(program.cmd, uint32(from|(i-from)<<8|h<<16))
		}
	}
	// A minimum average span of four sums. Compare initialized
	// bytes, including the gathered low table, with the old format.
	if 4*len(program.cmd) > len(part.recipes) || 4*len(program.cmd)+9*len(low) >= 2*len(part.recipes) {
		return sumRuns{}
	}
	return program
}

func (a sumRuns) enumerate(yield func(int, uint16)) {
	at := 0
	for _, c := range a.cmd {
		first, count := int(byte(c)), int(byte(c>>8))
		for _, x := range a.low[first : first+count] {
			yield(at, uint16(x)|uint16(c>>16)<<8)
			at++
		}
	}
}

// Runs(false) uses the compact runs. Runs(true) gives a control with
// byte-identical scan indices and the ordinary two-load builder.
// Both return independent plans and leave the original usable.
func (p *SubsetTables) Runs(expanded bool) *RunTables {
	q := &RunTables{base: *p}
	var maps [3][]uint16
	peak := 0
	for j, part := range p.parts {
		k := len(part.cols)
		count := len(part.recipes)
		q.start[j] = q.entries
		q.entries += count
		temp := 1<<(k/2) + 1<<((k+1)/2)
		v := compileRuns(part)
		if len(v.cmd) != 0 {
			back := make([]uint16, 1<<k)
			recipes := make([]uint16, 0)
			if expanded {
				recipes = make([]uint16, count)
			}
			x := k / 2
			v.enumerate(func(at int, r uint16) {
				back[int(byte(r))|int(r>>8)<<x] = uint16(at)
				if expanded {
					recipes[at] = r
				}
			})
			q.base.parts[j].recipes = recipes
			maps[j] = make([]uint16, count)
			for i, r := range part.recipes {
				maps[j][i] = back[int(byte(r))|int(r>>8)<<x]
			}
			if !expanded {
				q.parts[j] = v
				temp += len(v.low)
			}
		}
		peak = max(peak, temp)
	}
	q.work = 2 * (q.entries + peak)
	q.base.data = make([]byte, len(p.data))
	for i := range p.m {
		var word uint64
		bit := i * p.width
		for k := (bit + p.width - 1) / 8; k >= bit/8; k-- {
			word = word<<8 | uint64(p.data[k])
		}
		word >>= bit % 8
		var order [3]uint16
		for j, table := range maps {
			w := (p.width + j) / 3
			order[j] = uint16(word & (1<<w - 1))
			if table != nil {
				order[j] = table[order[j]]
			}
			word >>= w
		}
		q.base.set(i, order)
	}
	return q
}

func (q *RunTables) WorkLen4() int { return q.work }
func (q *RunTables) Bytes() int {
	n := q.base.Bytes()
	for _, part := range q.parts {
		n += 4*len(part.cmd) + len(part.low)
	}
	return n
}

func (q *RunTables) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.base.m <= 0 || len(dst) != 4*q.base.m || len(b) != 4*q.base.k || len(w) < q.work {
		return ErrShape
	}
	p := &q.base
	tmp := w[2*q.entries:]
	for j, part := range p.parts {
		v := q.parts[j]
		out := w[2*q.start[j]:]
		if len(v.cmd) == 0 {
			p.preparePiece(out, tmp, b, part, j)
			continue
		}
		x := p.halves(tmp, b, part, j)
		hi := tmp[2*x:]
		ordered := hi[2<<((len(part.cols)+1)/2):]
		if runFillNative(out, tmp, hi, ordered, v.low, v.cmd) {
			continue
		}
		for i, l := range v.low {
			putRoundEntry(ordered, i, roundEntry(tmp, int(l)))
		}
		at := 0
		for _, c := range v.cmd {
			a := roundEntry(hi, int(c>>16))
			for i := range int(byte(c >> 8)) {
				putRoundEntry(out, at, roundAdd(a, roundEntry(ordered, int(byte(c))+i), false))
				at++
			}
		}
	}
	return p.scan(dst, b, w, q.start)
}
