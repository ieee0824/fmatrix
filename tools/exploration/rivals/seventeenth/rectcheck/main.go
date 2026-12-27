// Independent certificates for falling back from both signed predictors.
// Reads the uncompressed test panels. This program is not in the timer.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
)

func ceil(x, y int) int {
	if x <= 0 {
		return 0
	}
	return (x + y - 1) / y
}

// Two bits per complement class, saturating at three. A window gives
// two units to its own class and one unit to each one-bit neighbor.
func bump(v []uint8, index, n int) int {
	cell, shift := index/4, uint(index&3)*2
	next := int(v[cell]>>shift&3) + n
	overflow := max(0, next-3)
	v[cell] += uint8(n-overflow) << shift
	return overflow
}

func excess(x []byte, k, j, b int, slots []byte) int {
	clear(slots)
	mask := (1 << (b - 1)) - 1
	excess, cur := 0, 0
	for i := j; i < len(x); i += k {
		cur = (cur<<1 | int(x[i])) & (2*mask + 1)
		if i < (b-1)*k {
			continue
		}
		u := cur & mask
		if cur > mask {
			u ^= mask
		}
		excess += bump(slots, u, 2) + bump(slots, u^mask, 1)
		for bit := 1; bit <= mask; bit <<= 1 {
			excess += bump(slots, u^bit, 1)
		}
	}
	return excess
}

func windowStats(x []byte, m, k int) (z, perColumn, aggregate, pairs int) {
	v := make([]byte, 1<<15)
	dev := make([]int, m)
	for j := range k {
		z += excess(x, k, j, 18, v)
		large, n, diff := 0, 0, 0
		for i := range m {
			n += int(x[i*k+j])
			b := (i + 1) - 2*min(n, 2+i-n)
			large = max(large, b)
			dev[i] += b
			if i&1 != 0 && x[i*k+j] != x[(i-1)*k+j] {
				diff++
			}
		}
		perColumn += large
		pairs += min(diff, m/2-diff)
	}
	for _, v := range dev {
		aggregate = max(aggregate, v)
	}
	return
}

func bound(m, k, z, d, e, unit int) int {
	fixed := func(q int) int { return 4 + unit*(q+ceil(m, q)) }
	h := 1
	for h*h < 4*m {
		h++
	}
	a := k*(2*m-85) - z
	gap := a - 3*d
	long := 4 + unit*h + ceil(gap, 8)
	if k >= 2*unit {
		// Intersection of the two affine bounds, evaluated in int64.
		num := int64(3*k)*int64(gap) + int64(2*unit)*int64(a+9*d)
		if num > 0 {
			long = max(long, 4+2*unit+int((num+int64(24*k-1))/int64(24*k)))
		}
	}
	low := min(17, m-1)
	small := fixed(low)
	for q := 3; q < low; q++ {
		small = min(small, fixed(q))
	}
	small += ceil(k*(2*m-514)-z, 6)
	return min(long, small, fixed(2)+3*e)
}

type masks struct{ a, b uint64 }

func (a masks) dist(b masks) int { return bits.OnesCount64(a.a^b.a) + bits.OnesCount64(a.b^b.b) }

type delta struct{ p, n, x masks }

func deltas(x []byte, m, k int) []delta {
	v := make([]delta, m-1)
	for i := range v {
		for j := range k {
			lo, hi := x[i*k+j], x[(i+1)*k+j]
			if lo == hi {
				continue
			}
			dst := &v[i].p
			if lo == 0 {
				dst = &v[i].n
			}
			if j < 64 {
				dst.a |= 1 << j
				v[i].x.a |= 1 << j
			} else {
				dst.b |= 1 << (j - 64)
				v[i].x.b |= 1 << (j - 64)
			}
		}
	}
	return v
}

func rectangles(v []delta, q, target int) (odd, whole, scanned int) {
	m := len(v) + 1
	for i := 0; i+q < m; i += 2 * q {
		for j := i; j+1 < min(i+q, m-q); j += 2 {
			a, b := v[j], v[j+q]
			if odd < target {
				scanned++
			}
			odd += a.x.dist(b.x)
			whole += a.p.dist(b.p) + a.n.dist(b.n)
		}
	}
	return
}

func certificates(x []byte, m, k, limit, unit int) (prefix, odd, whole, scanned, badOdd, badWhole int) {
	mid := (m + 1) / 2
	prefix = 4 + unit*(mid+2)
	for j := range k {
		w := 0
		for i := range mid {
			w += int(x[i*k+j])
		}
		prefix += min(w, 1+mid-w)
	}
	odd, whole = prefix, prefix
	v := deltas(x, m, k)
	for q := 2; q < mid; q++ {
		fixed := 4 + unit*(q+ceil(m, q))
		req := ceil(limit-fixed, 3)
		e, f, n := rectangles(v, q, req)
		if f < e {
			panic("signed floor lower than parity")
		}
		if e < req {
			badOdd++
		}
		if f < req {
			badWhole++
		}
		odd = min(odd, fixed+3*e)
		whole = min(whole, fixed+3*f)
		scanned += n
	}
	return
}

func run(root string) {
	path := filepath.Join(root, "results/row-order/categorical/cartesian/dual/profiles.csv")
	in, e := os.Open(path)
	if e != nil {
		panic(e)
	}
	defer in.Close()
	rows, e := csv.NewReader(in).ReadAll()
	if e != nil || len(rows) != 61 {
		panic("missing profiles")
	}
	index := map[string]int{}
	for i, c := range rows[0] {
		index[c] = i
	}
	fmt.Println("case,m,k,limit,z3,dev,aggregate,pairs,window,window_sum,prefix,parity,signed,visits,odd_fail,signed_fail,flags,threshold")
	for _, record := range rows[1:] {
		name := record[index["case"]]
		number := func(key string) int {
			v, e := strconv.Atoi(record[index[key]])
			if e != nil {
				panic(e)
			}
			return v
		}
		m, k := number("m"), number("k")
		d := number("degree")
		limit := (m + 2048) * ceil(k, 8)
		if d == number("minimum") {
			limit = d * m
		}
		data, e := os.ReadFile(filepath.Join(root, "build/row-groups-inputs", name+".pmm1"))
		if e != nil {
			panic(e)
		}
		x := data[64 : 64+m*k]
		z, d1, d2, p := windowStats(x, m, k)
		a, b := bound(m, k, z, d1, p, 9), bound(m, k, z, d2, p, 9)
		prefix, odd, whole, visits, xmiss, ymiss := certificates(x, m, k, limit, 9)
		actual := number("dual_left") + number("dual_work")
		if number("dual_encoded") == 0 {
			actual = limit
		}
		flags := number("guards")
		if a > b || b >= limit && actual < limit || whole >= limit && actual < limit ||
			(flags&2 != 0) != (m >= 256 && m <= 8192 && odd >= limit) {
			panic(fmt.Sprintln(name, "certificate", a, b, prefix, odd, whole, actual, limit, flags))
		}
		fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			name, m, k, limit, z, d1, d2, p, a, b, prefix, odd, whole, visits, xmiss, ymiss, flags, actual)
	}
}

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()
	run(*root)
}
