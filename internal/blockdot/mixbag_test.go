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
		lengths := []int{0, 1, 2, 3, 8, 9, 103, 247, 248, 249, 255, 256, 257, 512, 1279, 1280, 1281, 1535, 1536, 1537, k - 1, k}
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
		case c < 0xf700:
			v = slices.Repeat([]int8{int8(c)}, 1+c/256)
		case c < 0xfc00:
			n := c - 0xf700 + 1
			v = p.values[x : x+n]
			x += n
		default:
			r, l := c-0xfe00+1, 0
			if c < 0xfe00 {
				r = c - 0xfc00 + 1
				l = int(p.runs[y])
				y++
			}
			for _, w := range p.runs[y : y+r] {
				for range 1 + int(w>>8) {
					v = append(v, int8(w))
				}
			}
			y += r
			v = append(v, p.values[x:x+l]...)
			x += l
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
		inline := runs == 1 && n <= 247
		pure := rule != MixBagBytes && rule != MixBagSplit
		wantRun := n > 1280 || rule == MixBagRuns || rule == MixBagSteps && (grouped-flat)*f+2 <= 0
		if (c < 0xf700) != inline || pure && !inline && (c >= 0xfe00) != wantRun || n > 1280 && (grouped >= flat || 2*runs >= n) {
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
		for rule := MixBagBytes; rule <= MixBagSplit; rule++ {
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
	if TryMixBag4(nil, 1, 1, MixBagBytes) != nil || TryMixBag4([]int8{1}, 1, 1, MixBagSplit+1) != nil {
		t.Fatal("shape")
	}
}

// Consider every allocation of the occurrences of each coefficient to
// the two streams. Costs count the extra dispatches of the mixed kernel.
func TestMixBagOptimal(t *testing.T) {
	type score struct{ steps, bytes int }
	checks, assignments, partial, adjust := 0, 0, 0, 0
	for a := 1; a <= 14; a++ {
		for b := 1; b <= a; b++ {
			for c := 0; c <= b; c++ {
				h := []int{a, b, c}
				var word []int8
				for j, n := range h {
					word = append(word, slices.Repeat([]int8{int8(j + 1)}, n)...)
				}
				for _, f := range []int{1, 2, 5, 65536} {
					scoreFor := func(x [3]int) score {
						r, l, cost := 0, 0, 0
						for i, q := range x {
							l += h[i] - q
							if q > 0 {
								r++
								cost += 16 + 4*q + 2*(q/4+q%4)
							}
						}
						cost += 9*l + 2*(l/4+l%4)
						switch {
						case r == 0:
							return score{f * (16 + cost), l}
						case l == 0:
							return score{2 + f*(12+cost), 2 * r}
						default:
							return score{6 + f*(18+cost), 2 + 2*r + l}
						}
					}
					best := score{1 << 30, 1 << 30}
					small := 1 << 30
					for x := 0; x <= a; x++ {
						for y := 0; y <= b; y++ {
							for z := 0; z <= c; z++ {
								s := scoreFor([3]int{x, y, z})
								assignments++
								if s.steps < best.steps || s.steps == best.steps && s.bytes < best.bytes {
									best = s
								}
								small = min(small, s.bytes)
							}
						}
					}
					for _, rule := range []MixBagRule{MixBagBytes, MixBagSplit} {
						q := mixBagCode(word, f, rule)
						var used [3]int
						switch {
						case q.code >= 0xfe00:
							copy(used[:], h)
						case q.code >= 0xfc00:
							mixBagVisit(word, rule, q.drop, func(i, m, j int) { used[word[i]-1] = m - i })
							partial++
							if q.drop != 0 {
								adjust++
							}
						}
						got := scoreFor(used)
						if rule == MixBagBytes && got.bytes != small || rule == MixBagSplit && got != best {
							t.Fatalf("h=%v f=%d rule=%d result=%v want %v (min %d)", h, f, rule, got, best, small)
						}
						checks++
					}
				}
			}
		}
	}
	if adjust == 0 || partial == 0 {
		t.Fatal("missing path")
	}
	t.Log(checks, assignments, partial, adjust)
}
