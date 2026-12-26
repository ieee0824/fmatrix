package rankpack

import (
	"math/bits"
	"testing"
)

func consecutive(points, limits []uint32) int {
	c := 0
	for len(points) > len(limits) {
		j := 0
		for j < len(limits) && points[j+1]-points[0] <= limits[j] {
			j++
		}
		points = points[1:]
		if j == len(limits) {
			points = points[j:]
			c++
		}
	}
	return c
}

// Look at every legal k-subset containing the smallest point, plus the
// option to skip that point. No exchange rule or one-gap lemma is used.
func TestGapSubsets(t *testing.T) {
	const n = 12
	var points [1 << n][]uint32
	for s := 1; s < len(points); s++ {
		points[s] = append([]uint32{uint32(bits.TrailingZeros(uint(s)))}, points[s&(s-1)]...)
	}
	cases, certified := 0, 0
	var machine GapMachine
	for k := 2; k <= 6; k++ {
		d := make([]uint32, k-1)
		var visit func(int, uint32)
		visit = func(i int, lower uint32) {
			if i < k-1 {
				for x := max(lower, uint32(i)+1); x <= 9; x++ {
					d[i] = x
					visit(i+1, x)
				}
				return
			}
			cases++
			cycle, proven := machine.Analyze(d, 256)
			if !proven {
				t.Fatalf("no periodic law for %v", d)
			}
			var legal [n][]int
			var optimum [1 << n]int
			var atWidth [n]int
			first := n
			bound, ok := ConsecutiveGapPeriods(d, n-1)
			ratio := int(RatioLimit(d))
			if ok {
				certified++
			}
			for mask := 1; mask < len(points); mask++ {
				p := points[mask]
				j := p[0]
				c := consecutive(p, d)
				if len(p) == k && c == 1 {
					legal[j] = append(legal[j], mask)
				}
				r := optimum[mask&(mask-1)]
				for _, group := range legal[j] {
					if mask&group == group {
						r = max(r, 1+optimum[mask^group])
					}
				}
				optimum[mask] = r
				w := int(p[len(p)-1] - p[0])
				atWidth[w] = max(atWidth[w], r-c)
				if r > c {
					first = min(first, w)
				}
				if r > ratio*c || ok && (r > 2*c || uint64(r-c) > bound) {
					t.Fatalf("d=%v p=%v R=%d C=%d bound=%v", d, p, r, c, bound)
				}
			}
			witness, exists := FirstGap(d)
			if (exists && witness.Width < n) != (first < n) || first < n && witness.Width != uint64(first) {
				t.Fatalf("d=%v witness=%v possible=%t first=%d", d, witness, exists, first)
			}
			if exists {
				checkWitness(t, d, witness, 3)
			}
			for w := range atWidth {
				if w > 0 {
					atWidth[w] = max(atWidth[w], atWidth[w-1])
				}
				b, ok := ConsecutiveGapPeriods(d, uint32(w))
				if got := cycle.At(uint64(w + 1)); got != uint64(atWidth[w]) {
					t.Fatalf("automaton d=%v w=%d got %v want %d", d, w, got, atWidth[w])
				}
				if ok && (b != uint64(atWidth[w])) {
					t.Fatalf("d=%v w=%d got %v want %d", d, w, b, atWidth[w])
				}
			}
		}
		visit(0, 1)
	}
	t.Logf("%d rank profiles, %d inputs, %d profiles with interval certificates", cases, cases*((1<<n)-1), certified)
}

func TestGapPowers(t *testing.T) {
	for k := 2; k <= 512; k *= 2 {
		for _, a := range []int{2, 3, 4, 5, 6, 11, 64, 257} {
			d := make([]uint32, k-1)
			for j := 1; j < k; j++ {
				d[j-1] = uint32((a << (bits.Len(uint(j)) - 1)) - 1)
			}
			b := a * k / 2
			gap, ok := ConsecutiveGap(d, 4095)
			if !ok {
				t.Fatalf("k=%d a=%d no exact bound", k, a)
			}
			if k == 2 || a == 2 || k == 4 && a <= 4 || k == 8 && a == 3 {
				if gap != 0 {
					t.Fatal(k, a, gap)
				}
				continue
			}
			if k == 8 && a == 64 && gap != 13 {
				t.Fatal(gap)
			}
			var row []uint32
			for g := 1; g <= 15; g++ {
				x := (g - 1) * (a + b + k)
				for i := 0; i < 2*k; i++ {
					v := x + i
					if i > k {
						v += a - 1
					}
					row = append(row, uint32(v))
				}
				w := row[len(row)-1]
				at, ok := ConsecutiveGap(d, w)
				before, prior := ConsecutiveGap(d, w-1)
				if !ok || !prior || at != uint64(g) || before != uint64(g-1) ||
					len(PackDistances(row, d)) != 2*g || consecutive(row, d) != g {
					t.Fatalf("k=%d a=%d g=%d w=%d before %v at %v", k, a, g, w, before, at)
				}
			}
		}
	}
}

func TestGapLimits(t *testing.T) {
	// The factor of two needs a density restriction.
	d := []uint32{1, 255, 255, 255, 255}
	p := []uint32{0, 1, 2, 3, 4, 5, 6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28}
	if _, ok := ConsecutiveGap(d, 28); ok || consecutive(p, d) != 1 || len(PackDistances(p, d)) != 3 {
		t.Fatal("unexpected result for sparse pairs")
	}
	for _, v := range [][]uint32{nil, {0}, {0, 1, 1}, {5, 5}, {7, 7, 7}} {
		if b, ok := ConsecutiveGap(v, ^uint32(0)); !ok || b != 0 {
			t.Fatal(v, b, ok)
		}
	}
	maxVal := ^uint32(0)
	big := []uint32{1<<30 - 1, 1<<31 - 1, 1<<31 - 1, maxVal, maxVal, maxVal, maxVal}
	if b, ok := ConsecutiveGap(big, maxVal); !ok || b != 1 {
		t.Fatal(b, ok)
	}
}

func TestGapSingleHoles(t *testing.T) {
	profiles, possible, tight, stronger, spaced, double := 0, 0, 0, 0, 0, 0
	for k := 2; k <= 7; k++ {
		d := make([]uint32, k-1)
		var visit func(int, uint32)
		visit = func(i int, lower uint32) {
			if i < len(d) {
				for x := max(lower, uint32(i)+1); x <= 15; x++ {
					d[i] = x
					visit(i+1, x)
				}
				return
			}
			profiles++
			first := uint64(0)
			for j, limit := range d {
				p := make([]uint32, 2*k)
				for u := range p {
					p[u] = uint32(u)
					if u >= k+j+1 {
						p[u] += limit - uint32(j)
					}
				}
				if len(PackDistances(p, d)) == 2 {
					if w := uint64(p[len(p)-1]); first == 0 || w < first {
						first = w
					}
				}
			}
			w, ok := FirstGap(d)
			if ok != (first > 0) || w.Width != first {
				t.Fatalf("d=%v, got %+v, expected width %d", d, w, first)
			}
			if ok {
				possible++
				if RatioLimit(d) == 2 {
					double++
				}
				checkWitness(t, d, w, 3)
				period := uint64(k) + w.Skip + 2 + uint64(d[k-2])
				if _, certified := ConsecutiveGap(d, 1000); certified {
					tight++
					if !residueCertificate(d, w.Skip) {
						t.Fatalf("residue test weaker than density for %v", d)
					}
				}
				if _, certified := ConsecutiveGapResidues(d, 1000); certified {
					stronger++
					for g := uint64(1); g <= 3; g++ {
						width := uint32(w.Width + (g-1)*period)
						before, _ := ConsecutiveGapResidues(d, width-1)
						at, _ := ConsecutiveGapResidues(d, width)
						if before != g-1 || at != g {
							t.Fatalf("d=%v w=%d before=%d at=%d", d, width, before, at)
						}
					}
				} else if _, certified := ConsecutiveGapPeriods(d, 1000); certified {
					spaced++
					checkSpaced(t, d, w, 3)
				}
			}
		}
		visit(0, 1)
	}
	t.Logf("%d profiles, %d gaps, %d density, %d residue certificates", profiles, possible, tight, stronger)
	t.Logf("%d additional spaced periods, %d positive profiles with R<=2C", spaced, double)
}

func checkWitness(t *testing.T, d []uint32, w GapWitness, repeat int) {
	t.Helper()
	k := len(d) + 1
	period := uint64(k) + w.Skip + 2 + uint64(d[k-2])
	var row []uint32
	for r := 0; r < repeat; r++ {
		var a, b []uint32
		for i := 0; i < 2*k; i++ {
			x := uint64(i) + uint64(r)*period
			if i >= k+w.Rank {
				x += w.Skip
			}
			row = append(row, uint32(x))
			if i < k-1 || i == k+w.Take {
				a = append(a, uint32(x))
			} else {
				b = append(b, uint32(x))
			}
		}
		if consecutive(a, d) != 1 || consecutive(b, d) != 1 || consecutive(row, d) != r+1 ||
			uint64(row[len(row)-1]) != uint64(r)*period+w.Width {
			t.Fatalf("d=%v witness=%+v a=%v b=%v row=%v", d, w, a, b, row)
		}
	}
}
