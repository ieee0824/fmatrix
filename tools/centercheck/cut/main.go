// go run ./tools/centercheck/cut [-check] [-order 128_hex_digits]
// go run ./tools/centercheck -json | go run ./tools/centercheck/cut -stdin
//
// Standalone arithmetic oracle. A fixed order is applied to the original
// coordinates. Coalesce equal (remaining common mask, original bias) keys
// after every projection. Arithmetic counts exclude copies, sign changes
// and preparation of finite differences. No sharing between siblings.
// Plan cost is exact in its grammar; this program is not a speed benchmark.
package main

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/bits"
	"math/rand"
	"os"
)

type Example struct {
	Name       string
	Rows, Cols []uint64 // actual X,Y (not the residuals)
	P, Q       uint64
	F, Input   []int64
}

type Order [64]uint8 // first to last, original bit numbers

func pop(x uint64) int { return bits.OnesCount64(x) }

func natural() (o Order) {
	for i := range o {
		o[i] = uint8(i)
	}
	return
}

func permute(x uint64, o Order) (z uint64) {
	for i, b := range o {
		if x&(uint64(1)<<b) != 0 {
			z |= uint64(1) << i
		}
	}
	return
}

// tab[s][64+z] = Delta^s F(z). Actual queries have -64 <= z <= 64-s.
// Prepare once for all orders. Sign changes are free throughout.
type Table [65][129]int64

func Prepare(e Example) (*Table, int) {
	tab := new(Table)
	copy(tab[0][64:], e.F)
	a, b := 0, 0
	for _, x := range e.Rows {
		if v := pop(x ^ e.P); v > a {
			a = v
		}
	}
	for _, y := range e.Cols {
		if v := pop(y ^ e.Q); v > b {
			b = v
		}
	}
	n := 0
	for s := 1; s <= a && s <= b; s++ {
		for j := 0; j < 129-s; j++ {
			tab[s][j] = tab[s-1][j+1] - tab[s-1][j]
			n++
		}
	}
	return tab, n
}

type key struct {
	mask uint64
	r    int
}

func labels(x []uint64, p, q uint64, order Order) []key {
	z := make([]key, len(x))
	for i, v := range x {
		z[i] = key{permute(v^p, order), pop(v & q)}
	}
	return z
}

func union(x []key) (z uint64) {
	for _, k := range x {
		z |= k.mask
	}
	return
}

func types(x []key) int {
	var seen [65]bool
	n := 0
	for _, k := range x {
		if !seen[k.r] {
			seen[k.r] = true
			n++
		}
	}
	return n
}

type groups struct {
	keys []key
	to   []int
}

// Small cases use a bounded scan. Others use stable radix passes.
func fold(x []key, keep uint64) groups {
	g := groups{make([]key, 0, len(x)), make([]int, len(x))}
	if len(x) <= 16 {
		for i, k := range x {
			k.mask &= keep
			j := 0
			for j < len(g.keys) && g.keys[j] != k {
				j++
			}
			if j == len(g.keys) {
				g.keys = append(g.keys, k)
			}
			g.to[i] = j
		}
		return g
	}
	ord, tmp := make([]int, len(x)), make([]int, len(x))
	for i := range ord {
		ord[i] = i
	}
	for pass := 0; pass < 9; pass++ {
		if pass < 8 && byte(keep>>(8*pass)) == 0 {
			continue
		}
		digit := func(i int) byte {
			if pass == 8 {
				return byte(x[i].r)
			}
			return byte((x[i].mask & keep) >> (8 * pass))
		}
		var off [256]int
		for _, i := range ord {
			off[digit(i)]++
		}
		next := 0
		for j, v := range off {
			off[j], next = next, next+v
		}
		for _, i := range ord {
			d := digit(i)
			tmp[off[d]] = i
			off[d]++
		}
		ord, tmp = tmp, ord
	}
	for _, i := range ord {
		k := key{x[i].mask & keep, x[i].r}
		if len(g.keys) == 0 || g.keys[len(g.keys)-1] != k {
			g.keys = append(g.keys, k)
		}
		g.to[i] = len(g.keys) - 1
	}
	return g
}

func tau(p, q int) int64 { return 2*int64(p)*int64(q) - int64(p+q) }

// Skipping one point is injective separately on bit-zero and bit-one
// keys, and preserves the set of biases.
func remaining(size, ones, scores int) int {
	n := size - ones
	if ones > n {
		n = ones
	}
	if scores > n {
		n = scores
	}
	return n
}

const (
	closeAll = iota
	star
	binary
)

type edge struct {
	bit  uint64
	x, y []int
	sub  *node
}

type node struct {
	x, y       groups
	op         int
	extra, mul int64
	skip       *node
	take       []edge
}

type builder struct {
	mode      int
	prune     bool
	calls     int64
	incidence int64
}

var limit = flag.Int64("max", 8<<20, "safety limit on input groups visited per plan")

func selected(x []key, bit uint64) (k []key, ids []int) {
	for i, t := range x {
		if t.mask&bit != 0 {
			k = append(k, t)
			ids = append(ids, i)
		}
	}
	return
}

// Exact cost = number of incoming columns + E. Each nonempty child
// has E >= tau(number of row biases, number of column biases).
// Pruning returns nil iff no choice has E < cap. Ties favor closing.
func (b *builder) plan(x, y []key, tail uint64, cap int64) *node {
	b.calls++
	b.incidence += int64(len(x) + len(y))
	if b.incidence > *limit {
		panic("plan exceeds -max")
	}
	keep := union(x) & union(y) & tail
	gx, gy := fold(x, keep), fold(y, keep)
	u, v := gx.keys, gy.keys
	p, q := len(u), len(v)
	d := tau(p, q)
	direct := &node{x: gx, y: gy, extra: d, mul: int64(p) * int64(q)}
	best := d
	if b.prune && cap <= d {
		best, direct = cap, nil
	}
	a, h := types(u), types(v)
	start := tau(a, h)
	// E >= tau(a,h) + p-a + q-h, exact if either side is a singleton.
	if keep == 0 || (b.prune && start+int64(p+q-a-h) >= best) {
		return direct
	}
	var left, right [][]key
	var weights []int64
	open := &node{x: gx, y: gy, op: b.mode}
	lower := start
	for w := keep; w != 0; w &= w - 1 {
		e := w & -w
		r, ix := selected(u, e)
		s, iy := selected(v, e)
		if b.mode == binary {
			start += int64(remaining(p, len(r), a) + remaining(q, len(s), h) - a - h)
			lower = start
		}
		z := tau(types(r), types(s))
		lower += int64(len(r)+len(s)) + z
		if b.prune && lower >= best {
			return direct
		}
		open.take = append(open.take, edge{bit: e, x: ix, y: iy})
		left, right = append(left, r), append(right, s)
		weights = append(weights, z)
		if b.mode == binary {
			break
		}
	}
	if b.mode == binary {
		open.skip = b.plan(u, v, keep&^open.take[0].bit, best-(lower-start))
		if open.skip == nil {
			return direct
		}
		lower += open.skip.extra - start
		open.mul = open.skip.mul
	} else {
		open.mul = int64(a) * int64(h)
	}
	for j := range open.take {
		f := &open.take[j]
		after := ^(f.bit | (f.bit - 1))
		f.sub = b.plan(left[j], right[j], after, best-(lower-weights[j]))
		if f.sub == nil {
			return direct
		}
		lower += f.sub.extra - weights[j]
		open.mul += f.sub.mul
	}
	if lower >= best {
		return direct
	}
	open.extra = lower
	return open
}

type execution struct {
	tab        *Table
	diff       uint64
	c          int
	adds, muls int64
	nodes      int64
}

func (f *execution) add(x, y int64) int64 {
	f.adds++
	return x + y
}

func (f *execution) eval(n *node, input []int64, s, neg int) []int64 {
	f.nodes++
	x, y := n.x.keys, n.y.keys
	v := make([]int64, len(y))
	live := make([]bool, len(y))
	for i, j := range n.y.to {
		if live[j] {
			v[j] = f.add(v[j], input[i])
		} else {
			v[j], live[j] = input[i], true
		}
	}
	prod := func(k int, z int64) int64 {
		u := k - f.c - neg
		if u < -64 || u+s > 64 {
			panic("difference domain")
		}
		w := f.tab[s][u+64]
		if neg&1 != 0 {
			w = -w
		}
		f.muls++
		return w * z
	}
	var val []int64
	switch n.op {
	case closeAll:
		val = make([]int64, len(x))
		for i, a := range x {
			for j, b := range y {
				r := a.mask & b.mask
				t := prod(a.r+b.r+pop(r)-2*pop(r&f.diff), v[j])
				if j == 0 {
					val[i] = t
				} else {
					val[i] = f.add(val[i], t)
				}
			}
		}
	case star:
		var total, row [65]int64
		var used, done [65]bool
		var active []int
		for j, b := range y {
			if used[b.r] {
				total[b.r] = f.add(total[b.r], v[j])
			} else {
				used[b.r] = true
				active = append(active, b.r)
				total[b.r] = v[j]
			}
		}
		val = make([]int64, len(x))
		for i, a := range x {
			if !done[a.r] {
				for j, r := range active {
					t := prod(a.r+r, total[r])
					if j == 0 {
						row[a.r] = t
					} else {
						row[a.r] = f.add(row[a.r], t)
					}
				}
				done[a.r] = true
			}
			val[i] = row[a.r]
		}
	case binary:
		val = f.eval(n.skip, v, s, neg)
	}
	for _, e := range n.take {
		w := make([]int64, len(e.y))
		for j, i := range e.y {
			w[j] = v[i]
		}
		child := f.eval(e.sub, w, s+1, neg+pop(f.diff&e.bit))
		for j, i := range e.x {
			val[i] = f.add(val[i], child[j])
		}
	}
	out := make([]int64, len(n.x.to))
	for j, i := range n.x.to {
		out[j] = val[i]
	}
	return out
}

func Dense(e Example) []int64 {
	if len(e.Input) != len(e.Cols) {
		panic("input length")
	}
	out := make([]int64, len(e.Rows))
	for i, x := range e.Rows {
		for j, y := range e.Cols {
			out[i] += e.F[pop(x&y)] * e.Input[j]
		}
	}
	return out
}

func samples() []Example {
	ex := func(name string, u, v []uint64, p, q uint64) Example {
		e := Example{Name: name, P: p, Q: q, F: make([]int64, 65)}
		r := rand.New(rand.NewSource(995))
		for i := range e.F {
			e.F[i] = int64(r.Uint64())
		}
		for _, x := range u {
			e.Rows = append(e.Rows, x^p)
		}
		for _, y := range v {
			e.Cols = append(e.Cols, y^q)
			e.Input = append(e.Input, int64(r.Uint64()))
		}
		return e
	}
	u := []uint64{4095, 4094, 4093, 1331}
	v := []uint64{3071, 2047, 1535, 3003}
	var singles []uint64
	for i := 0; i < 64; i++ {
		singles = append(singles, uint64(1)<<i)
	}
	for i := 0; i < 52; i++ {
		b := singles[12+i]
		u = append(u, b, b|singles[12+(i+1)%52])
		v = append(v, b, b|singles[12+(i+3)%52])
	}
	return []Example{
		ex("one-step-trap", []uint64{0, 3, 4}, []uint64{0, 3, 4}, 0, 0),
		ex("binary-win", []uint64{0, 2, 3}, []uint64{2, 3}, 0, 0),
		ex("order-trap", []uint64{0, 1, 3}, []uint64{1, 3}, 0, 0),
		ex("mixed64", u, v, 0xa55, 0x98e),
		ex("small-pair", []uint64{16383, 16382, 16381}, []uint64{16380, 16379}, 0x345, 0x2af),
		ex("smaller-phi-higher-cost", []uint64{16383, 16382, 16381}, []uint64{7, 15, 31, 39, 40}, 0x1234, 0x765),
		ex("full-vs-singletons", []uint64{^uint64(0)}, singles, 3, 9),
		ex("duplicates", []uint64{1 << 63, 7, 7, 0}, []uint64{7, 7, 0, 1 << 63}, 7, 7),
		ex("no-columns", []uint64{3, 9}, nil, 1, 5),
	}
}

func main() {
	stdin := flag.Bool("stdin", false, "read JSON lines from centercheck -json")
	orderHex := flag.String("order", "", "64 original bit numbers in hex; default identity")
	check := flag.Bool("check", false, "also solve the full unpruned DP")
	flag.Parse()
	if *limit < 1 || *limit > 1<<28 {
		panic("expect 1 <= max <= 2^28")
	}
	o := natural()
	if *orderHex != "" {
		raw, err := hex.DecodeString(*orderHex)
		if err != nil || len(raw) != 64 {
			panic("expected 64 hex bytes")
		}
		copy(o[:], raw)
		var used uint64
		for _, j := range o {
			used |= uint64(1) << j
		}
		if pop(used) != 64 {
			panic("invalid order")
		}
	}
	csvout := csv.NewWriter(os.Stdout)
	line := func(fields ...interface{}) {
		row := make([]string, len(fields))
		for i, x := range fields {
			row[i] = fmt.Sprint(x)
		}
		if err := csvout.Write(row); err != nil {
			panic(err)
		}
	}
	line("name", "rows", "cols", "mode", "adds", "muls", "total", "direct_total",
		"prep_subs", "plan_nodes", "plan_incidence", "kept_nodes", "full_plan_nodes", "order_hex")
	verify := func(e Example) {
		want := Dense(e)
		tab, prep := Prepare(e)
		x := labels(e.Rows, e.P, e.Q, o)
		y := labels(e.Cols, e.Q, e.P, o)
		var dense int64
		if len(y) != 0 {
			dense = int64(len(x)) * (2*int64(len(y)) - 1)
		}
		run := func(mode int, name string) int64 {
			b := builder{mode: mode, prune: true}
			f := execution{tab: tab, diff: permute(e.P^e.Q, o), c: pop(e.P & e.Q)}
			var full int64 = -1
			if len(x) != 0 && len(y) != 0 {
				root := b.plan(x, y, ^uint64(0), 1<<62)
				if *check {
					un := builder{mode: mode}
					z := un.plan(x, y, ^uint64(0), 1<<62)
					full = un.calls
					if z.extra != root.extra || z.mul != root.mul || un.calls < b.calls {
						panic(e.Name + ": pruning")
					}
				}
				got := f.eval(root, e.Input, 0, 0)
				for i := range want {
					if want[i] != got[i] {
						panic(fmt.Sprintf("%s %s row %d: got %d want %d", e.Name, name, i, got[i], want[i]))
					}
				}
				if f.muls != root.mul || f.adds+f.muls != int64(len(y))+root.extra {
					panic(e.Name + ": operation accounting")
				}
			}
			line(e.Name, len(x), len(y), name, f.adds, f.muls, f.adds+f.muls, dense,
				prep, b.calls, b.incidence, f.nodes, full, fmt.Sprintf("%x", o[:]))
			return f.adds + f.muls
		}
		a, d := run(star, "star"), run(binary, "binary")
		if d > a || a > dense {
			panic(e.Name + ": dominance")
		}
		if !*stdin && o == natural() && e.Name == "mixed64" && (a != 626 || d != 507) {
			panic("mixed64 subset oracle")
		}
	}
	if *stdin {
		dec := json.NewDecoder(os.Stdin)
		for {
			var e Example
			if err := dec.Decode(&e); err == io.EOF {
				break
			} else if err != nil {
				panic(err)
			}
			verify(e)
		}
	} else {
		for _, e := range samples() {
			verify(e)
		}
	}
	csvout.Flush()
	if err := csvout.Error(); err != nil {
		panic(err)
	}
}
