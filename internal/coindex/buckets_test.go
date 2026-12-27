package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Count frequencies independently, including the number of rows in
// classes of size >=2 and >=4. Never use the tested partition routine.
func bucketWork(t *testing.T, rows []byte, n int, want []uint16) ([2]uint64, uint64) {
	t.Helper()
	var scans [2]uint64
	var adds uint64
	ids := make([]rowKey, len(rows)/n)
	for i := range ids {
		for j, v := range rows[i*n : (i+1)*n] {
			ids[i][j/4] |= uint32(v) << (8 * (j % 4))
		}
	}
	for mask, q := range want {
		if q == 257 || mask&1 != 0 {
			continue
		}
		u := min(n, bits.TrailingZeros(uint(mask)))
		adds += (1 << u) - 1
		freq := make(map[rowKey]int, q)
		key := maskKey(mask)
		for _, r := range ids {
			freq[r.project(key)]++
		}
		if len(freq) != int(q) {
			t.Fatal("reference", mask, len(freq), q)
		}
		for _, v := range freq {
			if v >= 2 {
				scans[0] += uint64(v * u)
			}
			if v >= 4 {
				scans[1] += uint64(v * u)
			}
		}
	}
	return scans, adds
}

func checkBuckets(t *testing.T, rows []byte, n int, want []uint16) [5]BucketStats {
	t.Helper()
	original := slices.Clone(rows)
	scans, adds := bucketWork(t, rows, n, want)
	var result [5]BucketStats
	for mode := BucketOne; mode <= BucketOrdered; mode++ {
		var s bucketSearch
		if !s.initCells(rows, n, 16, Operations) {
			t.Fatal("init")
		}
		s.exploreBuckets(mode)
		z := s.log
		if mode <= BucketThree && (z.Transforms != adds || z.Split != scans[mode]) {
			t.Fatal("work", mode, z, scans, adds)
		}
		for mask, q := range want {
			if s.cells[mask] != q {
				t.Fatalf("n=%d m=%d mode=%d mask=%x got=%d want=%d", n, s.m, mode, mask, s.cells[mask], q)
			}
		}
		if !slices.Equal(original, rows) || z.Moved > z.Split || z.BySubset > z.Rejected ||
			z.Rejected+z.ByEquality > len(want) || z.Transforms > uint64(n*(1<<(n-1))) {
			t.Fatal("stats", s.log)
		}
		// No permutation can lose a row, including rejected branches.
		seen := make([]bool, s.m)
		for _, x := range s.ids {
			if seen[x] {
				t.Fatal("row repeated")
			}
			seen[x] = true
		}
		result[mode] = z
	}
	return result
}

func TestBucketsExhaustive(t *testing.T) {
	total := 0
	// Multisets of one to five ternary pairs, with repetitions.
	var visit func([]byte, int)
	visit = func(rows []byte, lo int) {
		if len(rows) > 0 {
			checkBuckets(t, rows, 2, literalFrontier(rows, 2))
			total++
		}
		if len(rows) == 10 {
			return
		}
		for x := lo; x < 9; x++ {
			visit(append(rows, byte(x/3), byte(x%3)), x)
		}
	}
	visit(nil, 0)
	if total != 2001 {
		t.Fatal(total)
	}
}

func TestBucketsRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(1893, 8135))
	for pass := range 40 {
		n := 1 + pass%10
		m := []int{1, 2, 3, 8, 97, 256, 257, 513, 1354}[pass%9]
		rows := make([]byte, n*m)
		for j := range n {
			l := []int{1, 2, 3, 7, 11, 36, 256}[rng.IntN(7)]
			for i := range m {
				v := rng.IntN(l)
				if i >= 8 && pass%3 == 1 {
					v = int(rows[(i-8)*n+j])
				}
				rows[i*n+j] = byte(v + 211)
			}
		}
		checkBuckets(t, rows, n, literalFrontier(rows, n))
		for _, obj := range []Objective{Storage, Operations} {
			ref, _, _ := SolveWide(rows, n, 16, obj)
			for mode := BucketOne; mode <= BucketOrdered; mode++ {
				p, z, ok := SolveBuckets(rows, n, obj, mode)
				if !ok || p != ref || z.States < 2 || z.Edges < 1 {
					t.Fatal("objective", n, m, mode, p, ref)
				}
			}
		}
	}
}

func TestBucketsLimits(t *testing.T) {
	for _, m := range []int{256, 257, 258, 65535} {
		a := make([]byte, 0, 4*m)
		for i := range m {
			a = append(a, byte(i), byte(i>>8), byte(i), 0)
		}
		z := checkBuckets(t, a, 4, literalFrontier(a, 4))
		if m > 256 && z[BucketCutThree].ByEquality == 0 {
			t.Fatal(z)
		}
	}
	for _, r := range []struct {
		x    []byte
		n    int
		mode BucketRule
	}{{nil, 1, 0}, {[]byte{1}, 0, 1}, {[]byte{1, 2}, 3, 0}, {make([]byte, 17), 17, 0}, {make([]byte, 65536), 1, 1}, {[]byte{1}, 1, BucketOrdered + 1}} {
		if _, _, ok := SolveBuckets(r.x, r.n, Operations, r.mode); ok {
			t.Fatal("invalid input", r.n, len(r.x))
		}
	}
}
