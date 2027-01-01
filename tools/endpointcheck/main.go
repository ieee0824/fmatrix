// Command endpointcheck constructs ternary collisions below a candidate
// coefficient bound for two rows and a chain of adjacent column pairs.
// No floating-point arithmetic or hardware-specific library is needed.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

var lengths = [...]int64{512, 768, 1024, 1152, 1536, 2048, 4096}

const (
	maxEdges  = 8
	searchCap = 256 // failure to find a witness is fatal
)

type shape struct {
	k int64
	m int
}
type rule struct {
	shape
	a, b int64
}
type cell struct{ x, y int64 }
type tile [maxEdges + 1]cell

func pow(x int64, m int) int64 {
	p := int64(1)
	for range m {
		p *= x
	}
	return p
}
func mag(x int64) int64 { return max(x, -x) }
func (s shape) upper() rule {
	a := 2*s.k + 1
	b := int64(1)
	for pow(b, s.m) < a*a {
		b++
	}
	return rule{s, a, b}
}
func (r rule) cost() int64 { return (r.a + 1) * (r.b + 1) }

// Divide with nearest rounding and ties toward positive infinity.
func nearest(x, d int64) int64 {
	if x < 0 {
		return -((-x + (d-1)/2) / d)
	}
	return (x + d/2) / d
}

func (r rule) encode(t tile) (z [maxEdges]int64) {
	last := t[r.m].x + r.a*t[r.m].y
	for i := r.m - 1; i >= 0; i-- {
		v := t[i].x + r.a*t[i].y
		z[i] = v + r.b*last
		last = v
	}
	return
}

// The upper construction works for the entire box [-K,K]^(2m+2).
// Eliminate intermediate T's, round the last T, and work backwards.
func (r rule) decode(z [maxEdges]int64) (t tile) {
	num := int64(0)
	for i := r.m - 1; i >= 0; i-- {
		num = z[i] - r.b*num
	}
	if r.m%2 == 0 {
		num = -num
	}
	u := nearest(num, pow(r.b, r.m))
	for i := r.m; i >= 0; i-- {
		y := nearest(u, r.a)
		t[i] = cell{u - r.a*y, y}
		if i > 0 {
			u = z[i-1] - r.b*u
		}
	}
	return
}

// Repeat (AX,AY) for Size columns of the left matrix. Each B sum
// in [-Size,Size] can be realized independently in its right column.
type block struct {
	Size   int64
	AX, AY int64
	B      [maxEdges + 1]int64
}
type input [3]block
type pair [2]input

func (r rule) check(w *pair) bool {
	var answers [2]tile
	for side := range w {
		used := int64(0)
		for j := range w[side] {
			h := &w[side][j]
			if h.Size < 0 || mag(h.AX) > 1 || mag(h.AY) > 1 {
				return false
			}
			used += h.Size
			for i := 0; i <= r.m; i++ {
				if mag(h.B[i]) > h.Size {
					return false
				}
				answers[side][i].x += h.AX * h.B[i]
				answers[side][i].y += h.AY * h.B[i]
			}
		}
		if used > r.k {
			return false
		}
	}
	return answers[0] != answers[1] && r.encode(answers[0]) == r.encode(answers[1])
}

// Choose two admissible sums of difference d. Unused coordinates of
// the left and both right matrices may be padded with zeros.
func give(w *pair, j, i int, d int64) {
	h := w[0][j].Size
	w[0][j].B[i] = min(h, max(-h, d))
	w[1][j].B[i] = w[0][j].B[i] - d
}

func (r rule) single() (w pair) {
	if r.a <= 2*r.k {
		// The two products may have different left matrices.
		w[0][0] = block{Size: r.k, AX: 1}
		w[0][0].B[0] = r.k
		// In the other product, realize (K-a,1) with one exception.
		t := r.k - r.a
		first := min(int64(1), max(int64(-1), t))
		w[1][0] = block{Size: 1, AX: first, AY: 1}
		w[1][0].B[0] = 1
		w[1][1] = block{Size: r.k - 1, AX: 1}
		w[1][1].B[0] = t - first
	} else {
		// With b^m <= 2K only the x row is needed.
		for i := range w {
			w[i][0] = block{Size: r.k, AX: 1}
		}
		for i := 0; i <= r.m; i++ {
			give(&w, 0, i, pow(-r.b, r.m-i))
		}
	}
	return
}

// A certificate with a common left matrix uses three directions:
// (1,1), (1,-1) and a single (0,1). For differences (x,y) and s in
// the last direction, the first two group sums must differ by
// (x+y-s)/2 and (x-y+s)/2 respectively.
type offsets struct{ p, q, s int64 }
type path [maxEdges + 1]offsets

func (r rule) construct(d *path, h, l int64, w *pair) {
	for side := range w {
		w[side][0] = block{Size: h, AX: 1, AY: 1}
		w[side][1] = block{Size: l, AX: 1, AY: -1}
		w[side][2] = block{Size: 1, AY: 1}
	}
	for i := 0; i <= r.m; i++ {
		give(w, 0, i, d[i].p)
		give(w, 1, i, d[i].q)
		give(w, 2, i, d[i].s)
	}
}

// Force the difference of each pair of packed answers to be
// (-b)^(m-i)*n. These differences cancel on every adjacent edge.
// Try small central representatives first.
func (r rule) center(n int64, w *pair) bool {
	var d path
	t := n
	var p, q int64
	for i := r.m; i > 0; i-- {
		y := nearest(t, r.a)
		x := t - r.a*y
		s := (x + y) & 1
		d[i] = offsets{(x + y - s) / 2, (x - y + s) / 2, s}
		p, q = max(p, mag(d[i].p)), max(q, mag(d[i].q))
		t *= -r.b
	}
	y := nearest(t, r.a)
	x := t - r.a*y
	for s := ((x + y) & 1) - 2; s <= 2; s += 2 {
		d[0] = offsets{(x + y - s) / 2, (x - y + s) / 2, s}
		h, l := (max(p, mag(d[0].p))+1)/2, (max(q, mag(d[0].q))+1)/2
		if h+l+1 <= r.k {
			r.construct(&d, h, l, w)
			return true
		}
	}
	return false
}

// Some witnesses require noncentral representatives. With group
// sizes h and K-h-1 fixed, each column can be handled independently.
func (r rule) wider(n int64, w *pair) bool {
	var d path
	for h := int64(0); h < r.k; h++ {
		l := r.k - h - 1
		t := n
		ok := true
		for i := r.m; i >= 0; i-- {
			mid := nearest(t, r.a)
			found := false
			for y := mid - 1; y <= mid+1 && !found; y++ {
				x := t - r.a*y
				if max(mag(x), mag(y)) > 2*r.k {
					continue
				}
				for s := ((x + y) & 1) - 2; s <= 2; s += 2 {
					p, q := (x+y-s)/2, (x-y+s)/2
					if mag(p) <= 2*h && mag(q) <= 2*l {
						d[i] = offsets{p, q, s}
						found = true
						break
					}
				}
			}
			if !found {
				ok = false
				break
			}
			if i > 0 {
				t *= -r.b
			}
		}
		if ok {
			r.construct(&d, h, l, w)
			return true
		}
	}
	return false
}

func (r rule) find(bm int64, w *pair) (n int64, wide bool) {
	limit := min(int64(searchCap), 2*r.k*(1+r.a)/bm)
	for n = 1; n <= limit; n++ {
		if r.center(n, w) {
			return n, false
		}
	}
	for n = 1; n <= limit; n++ {
		if r.wider(n, w) {
			return n, true
		}
	}
	return 0, false
}

type counts struct{ tested, short, wide, maxStep int64 }

func (s shape) audit() (c counts) {
	u := s.upper()
	price := u.cost()
	for b := int64(1); b < u.b; b++ {
		last := (price-1)/(b+1) - 1
		bm := pow(b, s.m)
		c.tested += last - u.a + 1
		if bm <= 2*s.k {
			// One witness is independent of a: y and y' vanish.
			r := rule{s, u.a, b}
			w := r.single()
			if !r.check(&w) {
				panic(r)
			}
			c.short += last - u.a + 1
			continue
		}
		for a := u.a; a <= last; a++ {
			var w pair
			r := rule{s, a, b}
			n, wide := r.find(bm, &w)
			if n == 0 || !r.check(&w) {
				panic(fmt.Sprintf("missing or invalid witness for %+v", r))
			}
			if wide {
				c.wide++
			}
			c.maxStep = max(c.maxStep, n)
		}
	}
	return
}

// The domain is finite and checked before arithmetic, including on
// 32-bit hosts. Positional arguments print a reproducible witness.
func example(args []string) (pair, error) {
	invalid := fmt.Errorf("supply K, m, a, b from a tested shape with positive integer coefficients below the bound")
	if len(args) != 4 {
		return pair{}, invalid
	}
	var x [4]int64
	for i, arg := range args {
		n, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || n < 1 {
			return pair{}, invalid
		}
		x[i] = n
	}
	allowed := false
	for _, k := range lengths {
		allowed = allowed || x[0] == k
	}
	if !allowed || x[1] < 3 || x[1] > maxEdges {
		return pair{}, invalid
	}
	s := shape{x[0], int(x[1])}
	u := s.upper()
	if x[2] >= u.cost() || x[3] >= u.cost() {
		return pair{}, invalid
	}
	r := rule{s, x[2], x[3]}
	if r.cost() >= u.cost() {
		return pair{}, invalid
	}
	var w pair
	if r.a <= 2*r.k || pow(r.b, r.m) <= 2*r.k {
		w = r.single()
	} else {
		r.find(pow(r.b, r.m), &w)
	}
	if !r.check(&w) {
		return pair{}, fmt.Errorf("invalid witness for %+v", r)
	}
	return w, nil
}

func main() {
	if len(os.Args) > 1 {
		w, err := example(os.Args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		writer := json.NewEncoder(os.Stdout)
		writer.SetIndent("", "  ")
		if err := writer.Encode(w); err != nil {
			panic(err)
		}
		return
	}
	fmt.Println("edges,k,a,b,bound,pairs,one_row,noncentral,max_step")
	for m := 3; m <= maxEdges; m++ {
		for _, k := range lengths {
			s := shape{k, m}
			r := s.upper()
			c := s.audit()
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d\n", m, k, r.a, r.b, r.cost(), c.tested, c.short, c.wide, c.maxStep)
		}
	}
}
