//go:build ignore

// Independent checks for docs/TRIT_REVIEW_29.md.
// GOMAXPROCS=1 GOCACHE="$PWD/.local/cache-go" go run -p 1 tools/trit_review_29.go
package main

import (
	"fmt"
	"math/bits"

	"fmatrix/internal/tritcarry"
)

type costs [256][256]int
type five [5]int

func require(ok bool) {
	if !ok {
		panic("certificate mismatch")
	}
}

// A pair is a union of g copies of (z, az+b mod N), N=256/g.
// Count both simultaneous wraps literally, including repeated values.
func pairMin(g, a int) [128]int {
	n := 256 / g
	var out [128]int
	for r := range out {
		out[r] = 256
	}
	for b := 0; b < n; b++ {
		var cells [3][3]int
		var y [256]int
		for z := 0; z < n; z++ {
			y[z] = (a*z + b) & (n - 1)
			cells[z%3][y[z]%3] += g
		}
		admissible := true
		for i := range cells {
			for _, c := range cells[i] {
				if c < 27 {
					admissible = false
				}
			}
		}
		if !admissible {
			continue
		}
		for r := 1; r < n/2; r++ {
			s := (a * r) & (n - 1)
			if s >= n/2 {
				continue
			}
			both := 0
			for _, j := range y[n-r : n] {
				if j >= n-s {
					both++
				}
			}
			out[r] = min(out[r], g*both)
		}
	}
	return out
}

var relative [3][256][128]int

func overlap(i, j, t int) int {
	if (i*t)&255 == 0 || (j*t)&255 == 0 {
		return 0
	}
	if i&-i > j&-j {
		i, j = j, i
	}
	g := i & -i
	require(g < 8)
	a := 1
	for (i*a-j)&255 != 0 {
		a++
	}
	require(a < 256/g)
	return relative[bits.TrailingZeros(uint(g))][a][((i*t)&255)/g]
}

// Independent maximum spanning tree check via all 125 labelled trees.
type edge struct{ x, y int }

var allTrees [125][4]edge

func trees() {
	for code := range allTrees {
		p := [3]int{code % 5, code / 5 % 5, code / 25}
		var cnt five
		for _, v := range p {
			cnt[v]++
		}
		for k, v := range p {
			j := 0
			for cnt[j] != 0 {
				j++
			}
			allTrees[code][k] = edge{j, v}
			cnt[j] = -1
			cnt[v]--
		}
		i, j := 0, 4
		for cnt[i] != 0 {
			i++
		}
		for cnt[j] != 0 {
			j--
		}
		require(i < j)
		allTrees[code][3] = edge{i, j}
	}
}
func survives(v five, c *costs, budget int) bool {
	for _, tree := range allTrees {
		w := 0
		for _, e := range tree {
			w += c[v[e.x]][v[e.y]]
		}
		if w > budget {
			return false
		}
	}
	return true
}

func contraction(m five) int {
	hi := 0
	for t := 0; t < 256; t++ {
		num := 0
		for _, x := range m {
			u := x * t & 255
			u = min(u, 256-u)
			if u == 128 {
				num = 0
				break
			}
			k := min(81, (256-u)/2)
			num += 243*u + 2*k*(256-k-u)
		}
		hi = max(hi, num)
	}
	return hi
}

func halfDifferences() {
	trees()
	for i := range relative {
		for a := 1; a < 256>>i; a++ {
			relative[i][a] = pairMin(1<<i, a)
		}
	}
	low, high := 269, 0
	var cnt [7][2]int
	for h := range cnt {
		t := 1 << h
		var lifts [128][]int
		var c, lower costs
		for a := 1; a < 256; a++ {
			x := t * a % 256
			if a%8 == 0 || x >= 128 {
				continue
			}
			lifts[x] = append(lifts[x], a)
		}
		for x, l := range lifts {
			for y, r := range lifts {
				cost := 256
				for _, a := range l {
					for _, b := range r {
						c[a][b] = overlap(a, b, t)
						cost = min(cost, c[a][b])
					}
				}
				lower[x][y] = cost
			}
		}
		var v, m five
		// Enumerate all lifts of every viable increment. We keep permutations
		// and unit-related duplicates to check the absence without a quotient.
		var choose func(j, weight, total int)
		choose = func(j, weight, total int) {
			if j == 5 {
				if !survives(m, &c, total-230) {
					return
				}
				cnt[h][1]++
				low = min(low, total)
				high = max(high, contraction(m))
				return
			}
			for _, a := range lifts[v[j]] {
				cost := 0
				for i := 0; i < j; i++ {
					cost = max(cost, c[m[i]][a])
				}
				if weight+cost > total-230 {
					continue
				}
				m[j] = a
				choose(j+1, weight+cost, total)
			}
		}

		var search func(j, total, weight, maxval, evens int)
		search = func(j, total, weight, maxval, evens int) {
			if j == 5 {
				if survives(v, &lower, total-230) {
					cnt[h][0]++
					choose(0, 0, total)
				}
				return
			}
			for x := maxval; x >= 0; x-- {
				if total+(5-j)*x-weight < 230 {
					break
				}
				if len(lifts[x]) == 0 || total+x > 268 {
					continue
				}
				ne := evens
				if x&t == 0 {
					ne++
				}
				if ne > 2 {
					continue
				}
				cost := 0
				for i := 0; i < j; i++ {
					cost = max(cost, lower[v[i]][x])
				}
				if weight+cost > 38 {
					continue
				}
				v[j] = x
				search(j+1, total+x, weight+cost, x, ne)
			}
		}
		search(0, 0, 0, 127, 0)
	}
	require(cnt == [7][2]int{{8, 8}, {19, 26}, {87, 0}, {23, 0}, {3, 0}, {1, 0}, {1, 0}})
	fmt.Println("profiles and unrestricted lifts", cnt, "min norm", low, "max numerator", high)
	require(low == 264 && high == 191708 && high < 729*low)
}

// Independent two-byte check. A prefix of large coefficients contributes
// a bin of multiplicity w. Its w*3^r descendants must fit in the remaining
// centered interval, each bin having at most 256*g preimages.
type pattern [10]uint8

func rows10(g int) []pattern {
	const n = 59049
	bound := int((int64(n)*n - 65536*int64(g*g) + 8*65536 - 1) / (8 * 65536))
	var hist [11][255]int
	hist[0][0] = 1
	var p pattern
	var keep []pattern
	var visit func(j, last, sum, sq, remain int)
	visit = func(j, last, sum, sq, remain int) {
		if j == 10 {
			keep = append(keep, p)
			return
		}
		budget := 127 - sum
		for x := min(last, budget/g*g); x >= 0; x -= g {
			if sq+budget*x < bound {
				break
			}
			end := min(budget-x, x*(9-j))
			cap := (2*(end/g) + 1) * (256 * g) / (remain / 3)
			if cap == 0 {
				continue
			}
			d := &hist[j+1]
			clear(d[:2*(sum+x)+1])
			bad := false
			for k := 0; k <= 2*sum; k += g {
				v := hist[j][k]
				if v == 0 {
					continue
				}
				d[k] += v
				d[k+x] += v
				d[k+2*x] += v
				if d[k] > cap || d[k+x] > cap || d[k+2*x] > cap {
					bad = true
					break
				}
			}
			if !bad {
				p[j] = uint8(x)
				visit(j+1, x, sum+x, sq+x*x, remain/3)
			}
		}
	}
	visit(0, 127, 0, 0, n)
	return keep
}

type mask struct{ lo, hi uint64 }

func (s mask) and(t mask) mask { return mask{s.lo & t.lo, s.hi & t.hi} }
func (s mask) any() bool       { return s.lo|s.hi != 0 }

type choice struct {
	value   int
	allowed mask
}
type direction struct {
	allowed mask
	m, n    int8
	digits  pattern
}

func ten() {
	var support [11]int
	var avail [129][11]mask
	var all mask
	for g := 1; g <= 128; g *= 2 {
		rows := rows10(g)
		if g > 1 {
			require(len(rows) == 0)
			continue
		}
		require(len(rows) == 118)
		for i, p := range rows {
			require(p[2] >= 9 && p[3] <= 7)
			bit := mask{uint64(1) << i, (uint64(i/64) << uint(i%64))}
			all.lo |= bit.lo
			all.hi |= bit.hi
			var mult [128]int
			for _, x := range p {
				mult[x]++
				t := &avail[x][mult[x]]
				t.lo |= bit.lo
				t.hi |= bit.hi
			}
			support[10-mult[0]]++
		}
	}
	fmt.Println("primitive coefficient rows by support", support)
	// Each of 118 possible primitive magnitudes has one bit. Adding x
	// intersects with rows containing at least count(x)+1 copies.
	var directions [11][]direction
	for y := -127; y <= 128; y++ {
		for x := 0; x <= 128; x++ {
			if (x|y)&1 == 0 || ((x == 0 || x == 128) && y < 0) {
				continue
			}
			directions[0] = append(directions[0], direction{allowed: all, m: int8(x), n: int8(y)})
		}
	}
	require(len(directions[0]) == 24576)

	for i := 1; i <= 10; i++ {
		directions[i] = make([]direction, 0, 24576)
	}
	var p, q [10]int
	var count, six [11]int
	var pp, qq [128]int
	var seen [57][57]int
	iter := 0
	unique := func() bool {
		iter++
		for code := 0; code < 81; code++ {
			a, b, num := 28, 28, code
			for j := 0; j < 4; j++ {
				a += p[j] * (num%3 - 1)
				b += q[j] * (num%3 - 1)
				num /= 3
			}
			if seen[a][b] == iter {
				return false
			}
			seen[a][b] = iter
		}
		return true
	}
	options := func(j int, slots *[128]int, state mask, first bool, buf []choice) []choice {
		low, hi := 0, 7
		if j >= 4 {
			hi = 127
			if first && j < 7 {
				low = 9
			}
			if first && j >= 7 {
				hi = 7
			}
		}
		for x := low; x <= hi; x++ {
			if ok := state.and(avail[x][slots[x]+1]); ok.any() {
				buf = append(buf, choice{x, ok})
			}
		}
		return buf
	}
	var visit func(j int, pset, qset mask)
	visit = func(j int, pset, qset mask) {
		six[j]++
		if len(directions[j]) >= 7 {
			count[j]++
		}
		if j == 10 {
			require(len(directions[j]) == 6)
			nz := 0
			for i, x := range p {
				require(x*q[i] == 0)
				if x != 0 {
					nz++
				}
			}
			require(nz == 5)
			for _, d := range directions[j] {
				require(d.m == 0 || d.n == 0)
			}
			return
		}
		var l, r [128]choice
		left := options(j, &pp, pset, true, l[:0])
		right := options(j, &qq, qset, false, r[:0])
		for _, u := range left {
			for _, v := range right {
				x := u.value
				if x == 0 && v.value == 0 {
					continue
				}

				for sign := 1; sign >= -1; sign -= 2 {
					if sign < 0 && (x == 0 || v.value == 0) {
						continue
					}
					y := sign * v.value
					if j != 0 && j != 4 {
						if (j < 4 && p[j-1] > x) || (j > 4 && p[j-1] < x) || (p[j-1] == x && q[j-1] >= y) {
							continue
						}
					}
					p[j], q[j] = x, y
					if j == 3 && !unique() {
						continue
					}
					live := directions[j+1][:0]
					for _, d := range directions[j] {
						w := int(d.m*int8(x) + d.n*int8(y))
						mag := uint8(max(w, -w))
						times := 1
						for _, a := range d.digits[:j] {
							if a == mag {
								times++
							}
						}
						d.allowed = d.allowed.and(avail[mag][times])
						if !d.allowed.any() {
							continue
						}
						d.digits[j] = mag
						live = append(live, d)
					}
					if len(live) < 6 {
						continue
					}
					directions[j+1] = live
					pp[x]++
					qq[v.value]++
					visit(j+1, u.allowed, v.allowed)
					pp[x]--
					qq[v.value]--
				}
			}
		}
	}
	visit(0, all, all)
	fmt.Println("seven surviving directions", count)
	fmt.Println("six surviving directions", six)
	require(count[4] == 10477 && count[8] == 262 && count[9] == 0 && six[10] == 81)
}

// Exercise the public internal API with an independent scalar oracle. In
// particular, the last row of a complete-group-plus-one panel is a new
// depth-sliced computation, not part of the nine-trit accumulator.
func nine() {
	shapes := [][2]int{{1, 128}, {17, 256}, {18, 128}, {19, 65408}, {35, 384},
		{36, 128}, {37, 512}, {53, 256}, {719, 256}, {720, 128}, {721, 256}}
	answers := 0
	for _, mk := range shapes {
		m, k := mk[0], mk[1]
		a := make([]int8, m*k)
		for row := 0; row < m; row++ {
			for j := 0; j < k; j++ {
				word := (2*(row/18)+row%2)*k + j
				for t := 0; t < row%18/2; t++ {
					word /= 3
				}
				v := int8(word%3) - 1
				if k == 65408 {
					v = [...]int8{-1, 1, 1, 1, -1, 1, -1, 1, -1}[row%18/2]
					if row%2 == 1 || row == 18 {
						v = -v
					}
				}
				a[row*k+j] = v
			}
		}
		p, err := tritcarry.PackNine(a, m, k)
		left := (m/18)*4*k + (m%18)*(k/4)
		require(err == nil && p.Bytes() == left && p.BackingBytes() == left)
		for _, width := range []int{4, 1, 2} {
			b := make([]int8, k*width)
			for j := range b {
				b[j] = int8(113*j + 51*(j/width) + 137*(j/5) + 2)
				if k == 65408 {
					b[j] = []int8{-128, 127, 0, -1}[j%width]
				}
			}

			want := make([]int64, width*m)
			for row := 0; row < m; row++ {
				for j := 0; j < k; j++ {
					for n := 0; n < width; n++ {
						want[width*row+n] += int64(a[row*k+j]) * int64(b[j*width+n])
					}
				}
			}
			size := 0
			if width == 4 && m >= 18 {
				size = 4 * k
			}
			require(p.WorkLen(width) == size)
			work := make([]int8, size+2)
			got := make([]int32, len(want)+2)
			for _, height := range []int{36, 18} {
				if width == 4 && height == 36 {
					continue
				}
				for j := range got {
					got[j] = 1 << 30
				}
				work[0], work[size+1] = 10, 15
				err = p.Mul(got[1:len(got)-1], b, width, height, work[1:size+1])
				require(err == nil && work[0] == 10 && work[size+1] == 15 && got[0] == 1<<30 && got[len(got)-1] == 1<<30)
				for j, v := range want {
					require(int64(got[1+j]) == v)
				}
				answers += len(want)
			}
		}
	}
	fmt.Println("independent dense results", answers)
}

func main() {
	halfDifferences()
	ten()
	nine()
}
