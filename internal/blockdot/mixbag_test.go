//go:build chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func mixBagCases(visit func([]int8, []int8, int, int)) {
	bagCases(visit)
	rng := rand.New(rand.NewPCG(257, 20261225))
	for _, k := range []int{260, 1540, 65536} {
		a := []int8{}
		b := make([]int8, k*4)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		lengths := []int{0, 1, 2, 3, 8, 9, 103, 247, 248, 249, 255, 256, 257, 512, 1535, 1536, 1537, k - 1, k}
		if k == 260 {
			lengths = nil
			for n := 0; n <= k; n++ {
				lengths = append(lengths, n)
			}
		}
		for i, n := range lengths {
			if n > k {
				continue
			}
			for _, alphabet := range []int{1, 2, 5, 23, 255} {
				for h := 0; h < 1+i%2; h++ {
					row := make([]int8, k)
					for j := 0; j < n; j++ {
						row[k-1-(j+h)%n] = int8(1 + (i*79+j%alphabet)%255)
					}
					a = append(a, row...)
				}
			}
		}
		visit(a, b, len(a)/k, k)
	}
	// Alternating inline, literal and run records, with arbitrary row order.
	const m, k = 201, 768
	a, b := make([]int8, m*k), make([]int8, k*4)
	for i := range m {
		for _, j := range rng.Perm(k)[:i*77%769] {
			v := 1 + rng.IntN([]int{1, 2, 3, 129, 255}[i%5])
			a[k*i+j] = int8(256 - v)
		}
	}
	for j := range b {
		b[j] = -128
	}
	visit(a, b, m, k)
}

func verifyMixBag(t *testing.T, src []int8, p *MixBag4, rule MixBagRule) {
	t.Helper()
	// Restore A without using either product routine. Check the selected
	// streams independently using the cost of individual loop executions.
	seen := make([]bool, len(p.rows))
	for _, x := range p.rows {
		if seen[x] {
			t.Fatal("duplicate row")
		}
		seen[x] = true
	}
	copyA := make([]int8, len(src))
	i, x, y, pos := p.blank, 0, 0, 0
	for _, h := range p.header {
		f, c := int(h>>16)+1, int(uint16(h))
		var v []int8
		switch {
		case c < 0xf800:
			v = slices.Repeat([]int8{int8(c)}, 1+c/256)
		case c < 0xfe00:
			n := c - 0xf800 + 1
			v = p.values[x : x+n]
			x += n
		default:
			r := c - 0xfe00 + 1
			for _, w := range p.runs[y : y+r] {
				for range 1 + int(w>>8) {
					v = append(v, int8(w))
				}
			}
			y += r
		}
		var count [256]int
		for _, b := range v {
			count[uint8(b)]++
		}
		if count[0] != 0 {
			t.Fatal("zero coefficient")
		}
		n := len(v)
		flat := 16 + 9*n + 2*(n/4+n%4)
		runs, grouped := 0, 12
		for _, freq := range count {
			for freq > 0 {
				m := min(freq, 256)
				freq -= m
				grouped += 16 + 4*m + 2*(m/4+m%4)
				runs++
			}
		}
		inline := runs == 1 && n <= 248
		wantRun := n > 1536 || rule == MixBagRuns || rule == MixBagBytes && 2*runs < n || rule == MixBagSteps && grouped <= flat
		if (c < 0xf800) != inline || !inline && (c >= 0xfe00) != wantRun || n > 1536 && (grouped >= flat || 2*runs >= n) {
			t.Fatalf("bad encoding rule=%d count=%d symbols=%d code=%04x", rule, n, runs, c)
		}
		for _, r := range p.rows[i : i+f] {
			for j, k := range p.positions[pos : pos+n] {
				at := int(r)*p.k + int(k)
				if copyA[at] != 0 {
					t.Fatal("reused position")
				}
				copyA[at] = v[j]
			}
			pos += n
		}
		i += f
	}
	if !slices.Equal(src, copyA) || i != len(p.rows) || pos != len(p.positions) || x != len(p.values) || y != len(p.runs) || p.WorkLen4() != 0 || p.Bytes() != 2*(i+pos+y)+x+4*len(p.header) {
		t.Fatal("stream consumption")
	}
}

func TestMixBag(t *testing.T) {
	mixBagCases(func(a, b []int8, m, k int) {
		want := jointReference(a, b, m, k)
		best := 0
		for rule := MixBagBytes; rule <= MixBagRuns; rule++ {
			p := TryMixBag4(a, m, k, rule)
			if p == nil {
				t.Fatal("fallback", m, k, rule)
			}
			verifyMixBag(t, a, p, rule)
			if rule == MixBagBytes {
				best = p.Bytes()
				for _, r := range []BagRule{BagSorted, BagRuns} {
					if best > TryBag4(a, m, k, r).Bytes() {
						t.Fatal("failed to dominate fixed representation")
					}
				}
			}
			if best > p.Bytes() {
				t.Fatal("not smallest")
			}
			got := make([]int32, m*4)
			for i := range got {
				got[i] = ^want[i]
			}
			if p.MulGo4(got, b, nil) != nil || !slices.Equal(got, want) || p.MulGo4(got[1:], b, nil) != ErrShape || p.MulGo4(got, b[:1], nil) != ErrShape {
				t.Fatal("Go reference", m, k, rule)
			}
		}
	})
	for _, x := range [][2]int{{1, 65537}, {65537, 1}, {0, 1}, {1, 0}} {
		if TryMixBag4(make([]int8, x[0]*x[1]), x[0], x[1], MixBagBytes) != nil {
			t.Fatal("dimensions")
		}
	}
	if TryMixBag4(nil, 1, 1, MixBagBytes) != nil || TryMixBag4([]int8{1}, 1, 1, MixBagRuns+1) != nil {
		t.Fatal("shape")
	}
}
