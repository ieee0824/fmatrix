//go:build chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func bagCases(visit func([]int8, []int8, int, int)) {
	rng := rand.New(rand.NewPCG(202612, 2504))
	for _, k := range []int{1, 2, 3, 4, 5, 6, 7, 8, 15, 16, 17, 255, 256, 257, 511, 512, 513, 1023, 65535, 65536} {
		m := max(8, min(105, 65536/k))
		a := make([]int8, m*k)
		b := make([]int8, k*4)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for i := range m {
			n := min(k, i/3+1)
			if i < 3 {
				n = k
			}
			x := a[i*k : (i+1)*k]
			for j := range n {
				switch {
				case i < 3:
					x[j] = -128
				case i%11 == 0:
				case i%3 == 2:
					x[j] = int8(rng.Uint32())
				default:
					x[j] = int8(j%3 - 1)
				}
			}
			if i%3 == 1 {
				slices.Reverse(x)
			}
		}
		visit(a, b, m, k)
	}
	for _, m := range []int{1, 65535, 65536} {
		a := make([]int8, m)
		b := []int8{-128, -127, 1, 127}
		visit(a, b, m, 1)
		for i := range a {
			a[i] = -128
		}
		visit(a, b, m, 1)
	}
	// All lengths and remainders, unaligned coefficient offsets and
	// unequal multiplicities. The final position is the end of B.
	const k = 520
	a := []int8{}
	for n := 1; n <= k; n++ {
		for r := 0; r < 1+n%3; r++ {
			row := make([]int8, k)
			for j := range n {
				c := int8(1 + j%255)
				row[k-1-(j+r)%n] = c
			}
			a = append(a, row...)
		}
	}
	b := make([]int8, k*4)
	for i := range b {
		b[i] = int8(19*i + 129)
	}
	visit(a, b, len(a)/k, k)
}

// Independently compute the classes with full strings and compare
// every encoded position and multiplicity, including empty rows.
func checkBag(t *testing.T, a []int8, m, k int, rule BagRule, p *Bag4) {
	t.Helper()
	if p == nil {
		t.Fatal("unexpected fallback", m, k, rule)
	}
	words := map[string]int{}
	blank, z := 0, 0
	for i := range m {
		var key []byte
		for _, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				key = append(key, byte(v))
			}
		}
		if rule >= BagSorted {
			slices.Sort(key)
		}
		if len(key) == 0 {
			blank++
		} else {
			words[string(key)]++
		}
		z += len(key)
	}
	d, terms := 0, 0
	for word, f := range words {
		n := len(word)
		if rule == BagRuns {
			n = 0
			for i := 0; i < len(word); {
				j := i + 1
				for j < len(word) && word[j] == word[i] {
					j++
				}
				n += 2 * ((j - i + 255) / 256)
				i = j
			}
		}
		if rule < BagSequence {
			d += f
			terms += n * f
		} else {
			d++
			terms += n
		}
	}
	if p.Bytes() != 2*(m+z)+4*d+terms || len(p.header) != d || p.blank != blank || p.WorkLen4() != 0 {
		t.Fatal("bill", m, k, rule, d, terms, p.Bytes())
	}
	data := make([]int8, len(a))
	seen := make([]bool, m)
	for _, r := range p.rows {
		if seen[r] {
			t.Fatal("duplicate")
		}
		seen[r] = true
	}
	row, at, q := p.blank, 0, 0
	for _, h := range p.header {
		n, f := int(uint16(h))+1, int(h>>16)+1
		var word []byte
		for j := at; j < at+n; j++ {
			if rule == BagRuns {
				v := p.runs[j]
				for range int(v>>8) + 1 {
					word = append(word, byte(v))
				}
			} else {
				word = append(word, byte(p.values[j]))
			}
		}
		if rule >= BagSequence && words[string(word)] != f {
			t.Fatal("not maximal")
		}
		for _, r := range p.rows[row : row+f] {
			for _, v := range word {
				i := int(r)*k + int(p.positions[q])
				if data[i] != 0 || v == 0 {
					t.Fatal("invalid position")
				}
				data[i] = int8(v)
				q++
			}
		}
		at += n
		row += f
	}
	if row != m || q != len(p.positions) || at != len(p.values)+len(p.runs) || !slices.Equal(a, data) {
		t.Fatal("decode", m, k, rule)
	}
}

func TestBagShapes(t *testing.T) {
	if TryBag4(nil, 0, 0, BagInput) != nil || TryBag4([]int8{0}, 1, 1, BagRuns+1) != nil ||
		TryBag4(make([]int8, 65537), 65537, 1, BagInput) != nil || TryBag4(make([]int8, 65537), 1, 65537, BagInput) != nil {
		t.Fatal("shape")
	}
	bagCases(func(a, b []int8, m, k int) {
		want := jointReference(a, b, m, k)
		for rule := BagInput; rule <= BagRuns; rule++ {
			p := TryBag4(a, m, k, rule)
			checkBag(t, a, m, k, rule, p)
			y := make([]int32, m*4)
			for i := range y {
				y[i] = ^want[i]
			}
			if p.MulGo4(y, b, nil) != nil || !slices.Equal(y, want) || p.MulGo4(y[:1], b, nil) != ErrShape || p.MulGo4(y, b[:1], nil) != ErrShape {
				t.Fatal(m, k, rule)
			}
		}
	})
}

func TestBagTernary(t *testing.T) {
	// 3^9 matrices, including signed permutations and cancellations.
	var a [9]int8
	changed := 0
	for i := 0; i < 19683; i++ {
		x := i
		for j := range a {
			a[j] = int8(x%3 - 1)
			x /= 3
		}
		q := TryBag4(a[:], 3, 3, BagSequence)
		r := TryBag4(a[:], 3, 3, BagSorted)
		if q.Bytes() < r.Bytes() {
			t.Fatal("coarsening")
		}
		if q.Bytes() > r.Bytes() {
			changed++
		}
		checkBag(t, a[:], 3, 3, BagSorted, r)
	}
	t.Log("strict", changed)
	if changed != 2208 {
		t.Fatal("changed ternary count")
	}
}
