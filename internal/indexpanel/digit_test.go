//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Decode the wire format by following actual parent links. No two-table
// expansion, no interval formula. Count the descendants of every patch.
func digitAudit(t *testing.T, p *DigitPlan, a []int8) digitCost {
	t.Helper()
	m, k := p.m, p.k
	data := p.data
	type node struct {
		parent, class, count int
	}
	nodes := make([]node, m)
	vector := make([]int16, m*k)
	apply := func(row int, ids []byte) {
		for _, id := range ids {
			j := int(id & 127)
			if j >= k {
				t.Fatal("invalid column", j, k)
			}
			vector[row*k+j] += 1 - 2*int16(id>>7)
		}
	}
	apply(0, data[4:4+int(data[3])])
	at := 4 + int(data[3])
	u, class := 1, 0
	split := false
	for u < m {
		r, mask := int(data[at]), data[at+1]
		if r < 2 || r > 9 || m%(u*r) != 0 || mask&1 == 0 || mask>>(r-1) != 0 {
			t.Fatal("bad stage", r, mask)
		}
		at += 2
		for j := 1; j < r; j++ {
			length := int(data[at])
			at++
			lag := u
			if (mask>>(j-1))&1 == 1 {
				lag = u * j
			}
			for i := u * j; i < m; i += u * r {
				nodes[i] = node{i - lag, class, 0}
				apply(i, data[at:at+length])
			}
			at += length
			class++
		}
		u *= r
		split = split || u == p.Span() && u < m
	}
	if !split {
		t.Fatal("missing interior split")
	}
	for i := m - 1; i > 0; i-- {
		nodes[i].count++
		nodes[nodes[i].parent].count += nodes[i].count
	}
	c := digitCost{bytes: len(data) + 4*p.WorkLen4()}
	for at < len(data) {
		row := int(data[at]) + 256*int(data[at+1])
		n := int(data[at+3]) + 1
		if row <= 0 || row >= m || nodes[row].class != int(data[at+2]) {
			t.Fatal("bad patch", row)
		}
		apply(row, data[at+4:at+4+n])
		c.touched += nodes[row].count
		c.patches++
		at += 4 + n
	}
	for i := range m {
		for j := range k {
			at := i*k + j
			if i > 0 {
				vector[at] += vector[nodes[i].parent*k+j]
			}
			if vector[at] != int16(a[at]) {
				t.Fatal("bad digit reconstruction", m, k, i, j)
			}
		}
	}
	return c
}

func forcedDigit(t *testing.T, a []int8, m, k int, mode DigitMode) (*DigitPlan, digitCost) {
	t.Helper()
	b, _, err := digitInput(a, m, k, mode)
	if err != nil {
		t.Fatal(err)
	}
	c := b.solve(digitNodes(m), mode)
	p := &DigitPlan{m: m, k: k, data: b.encode(c, mode)}
	if got := digitAudit(t, p, a); got != c.cost {
		t.Fatal("incorrect predicted cost", c.cost, got)
	}
	return p, c.cost
}

func TestDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(761381, 156368))
	cases := 0
	for n := range 100 {
		m := []int{4, 6, 8, 9, 10, 12, 14, 15, 16, 18, 24, 27, 32, 36, 45, 64, 72, 105, 144, 256}[n%20]
		k := []int{1, 3, 8, 17, 28, 64, 65, 127, 128}[n%9]
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(2+n%9) == 0 {
				a[i] = 1
			}
		}
		var prev [6]digitCost
		for mode := DigitReset; mode <= DigitWorkGo; mode++ {
			p, c := forcedDigit(t, a, m, k, mode)
			expectColumnProduct(t, p, m, k, p.data, a)
			prev[mode] = c
			cases++
		}
		if prev[DigitMix].bytes > min(prev[DigitReset].bytes, prev[DigitStep].bytes) ||
			prev[DigitWork].better(prev[DigitMix], 0) || prev[DigitMix].better(prev[DigitWork], 8) ||
			prev[DigitWork] != prev[DigitWorkGo] {
			t.Fatal("mixed dominance", m, k, prev)
		}
	}
	t.Log("forced matrices across modes", cases)
}

func TestDigitExamples(t *testing.T) {
	for mode := DigitReset; mode <= DigitWorkGo; mode++ {
		p, c := forcedDigit(t, []int8{0, 1, 1, 0, 0, 1, 1, 0}, 8, 1, mode)
		want := 62
		if mode >= DigitMix {
			want--
		}
		if c.bytes != want || c.patches != 0 || p.WorkLen4() != 12 {
			t.Fatal(mode, c)
		}
	}
	rng := rand.New(rand.NewPCG(9, 111))
	for _, r := range [][]int{{3, 3, 2, 3, 4, 4, 5, 3}, {2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}, {8, 7, 9}, {4, 4, 4, 4, 4, 4, 4, 2}} {
		k := 128
		a, m := cartData(r, 4, k, rng)
		for _, edits := range []int{0, 1, 12} {
			for range edits {
				a[rng.IntN(len(a))] ^= 1
			}
			for _, mode := range []DigitMode{DigitMix, DigitWork, DigitWorkGo} {
				p, e := PackDigits(a, m, k, mode)
				if e != nil || !p.Encoded() {
					t.Fatal("expected code", m, k, mode, e)
				}
				c := digitAudit(t, p, a)
				expectColumnProduct(t, p, m, k, p.data, a)
				if edits == 0 && c.patches != 0 {
					t.Fatal("unexpected patches", m, c)
				}
			}
		}
	}
}

func TestDigitRanges(t *testing.T) {
	for _, m := range []int{1, 2, 3, 5, 7, 17, 34, 4099, 65535} {
		if digitNodes(m) != nil {
			t.Fatal("unexpected path", m)
		}
		for _, v := range []int8{0, 1} {
			a := make([]int8, m)
			a[m-1] = v
			p, err := PackDigits(a, m, 1, DigitMix)
			if err != nil || p.Encoded() || p.Span() != 0 {
				t.Fatal("fallback", m, err)
			}
			expectColumnProduct(t, p, m, 1, nil, a)
		}
	}
	for _, bad := range [][]int8{nil, {-1}, {2}, {0, 1}} {
		if _, e := PackDigits(bad, 1, 1, DigitMix); e != ErrShape {
			t.Fatal("invalid matrix")
		}
	}
	for _, mode := range []DigitMode{0, DigitWorkGo + 1} {
		if _, e := PackDigits([]int8{1}, 1, 1, mode); e != ErrShape {
			t.Fatal("mode")
		}
	}
	if _, e := PackDigits(make([]int8, 65536), 65536, 1, DigitMix); e != ErrShape {
		t.Fatal("row overflow")
	}
	if _, e := PackDigits(make([]int8, 129), 1, 129, DigitStep); e != ErrShape {
		t.Fatal("column overflow")
	}
	var empty DigitPlan
	if empty.Mul4(nil, nil, nil) != ErrShape || (*DigitPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty plan")
	}
}

func TestDigitSignedRepairs(t *testing.T) {
	// Every column flips in the opposite direction: 256 signed codes.
	a := make([]int8, 8*128)
	for _, i := range []int{0, 3, 5, 7} {
		for j := range 128 {
			a[i*128+j] = 1
		}
	}
	b, _, _ := digitInput(a, 8, 128, DigitReset)
	var candidate [digitRadix]digitOption
	b.fit(1, 2, 1, 1, 1, &candidate)
	opt := candidate[1]
	if opt.cost != (digitCost{389, 1, 1}) {
		t.Fatal("largest residual", opt)
	}
	base, g1 := b.edge(1, 2, DigitReset)
	high, g2 := b.edge(2, 4, DigitReset)
	c := digitChoice{count: 2, q: 2, cost: base.add(high).add(digitCost{bytes: 4 + 128 + 48})}
	c.stages[0], c.stages[1] = g1, g2
	p := &DigitPlan{m: 8, k: 128, data: b.encode(c, DigitReset)}
	if digitAudit(t, p, a) != c.cost {
		t.Fatal("largest patch")
	}
	expectColumnProduct(t, p, 8, 128, p.data, a)
	// Both input sums are legal int16 residues. A widening-only ADD
	// produces 65534 instead of -2 before accounting for other terms.
	for n := 1; n <= 20; n++ {
		left, right := make([]uint32, 10), make([]uint32, 2*n)
		for i := range left {
			left[i] = 0x7fff8000
		}
		for i := range right {
			right[i] = 0x7fff8000
		}
		goOut := make([]int32, 20*n)
		asmOut := make([]int32, len(goOut))
		cartCrossGo(goOut, left, right)
		if goOut[0] != 0 || goOut[1] != -2 {
			t.Fatal("wrap control")
		}
		if digitNativeCross(asmOut, left, right, false) && !slices.Equal(asmOut, goOut) {
			t.Fatal("widen before wrap", n)
		}
		copy(asmOut, goOut)
		x := uint64(0xffff7fff80000123)
		digitPatchGo(goOut[:4*n], x)
		if digitNativePatch(asmOut[:4*n], x) && !slices.Equal(asmOut, goOut) {
			t.Fatal("patch tail", n)
		}
	}
}

func TestDigitOracle(t *testing.T) {
	path := os.Getenv("FMATRIX_DIGIT_ORACLE")
	if path == "" {
		t.Skip("optional independent Python comparison")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := csv.NewReader(f).ReadAll()
	if e != nil || len(rows) < 2 {
		t.Fatal("empty oracle", e)
	}
	for _, r := range rows[1:] {
		v := func(i int) int {
			n, e := strconv.Atoi(r[i])
			if e != nil {
				t.Fatal(e)
			}
			return n
		}
		raw, e := os.ReadFile(filepath.Join(os.Getenv("FMATRIX_DIGIT_INPUTS"), r[0]+".pmm1"))
		if e != nil {
			t.Fatal(e)
		}
		m, k, mode := v(1), v(2), DigitMode(v(3))
		a := make([]int8, m*k)
		for j := range a {
			a[j] = int8(raw[64+j])
		}
		p, e := PackDigits(a, m, k, mode)
		if e != nil || p.Encoded() != (v(4) == 1) || p.Bytes() != v(5) || 4*p.WorkLen4() != v(6) {
			t.Fatal(r, p.Bytes(), 4*p.WorkLen4(), e)
		}
		if p.Encoded() {
			c := digitAudit(t, p, a)
			if c.touched != v(7) || c.patches != v(8) {
				t.Fatal("independent patch cost", r, c)
			}
		}
		expectColumnProduct(t, p, m, k, p.data, a)
	}
	t.Log("verified independent digit profiles", len(rows)-1)
}
