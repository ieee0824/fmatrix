package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func bitCountFrontier(i int) int { return bits.OnesCount(uint(i)) }

func literalFrontier(data []byte, n int) []uint16 {
	rows := len(data) / n
	q := make([]uint16, 1<<n)
	for mask := range q {
		keys := map[[16]byte]struct{}{}
		for i := range rows {
			var row [16]byte
			for j := range n {
				if mask&(1<<j) != 0 {
					row[j] = data[i*n+j]
				}
			}
			keys[row] = struct{}{}
			if len(keys) == 257 {
				break
			}
		}
		q[mask] = uint16(len(keys))
	}
	return q
}

func checkFrontier(t *testing.T, rows []byte, n int, want []uint16) [2]FrontierStats {
	t.Helper()
	before := slices.Clone(rows)
	var stats [2]FrontierStats
	for method := range 2 {
		var s frontier
		if !s.start(rows, n, 16, Operations) {
			t.Fatal("shape")
		}
		s.explore(method == 1)
		if !slices.Equal(before, rows) {
			t.Fatal("input mutation")
		}
		accepted := 0
		for mask, x := range want {
			if x == 0 || x > 257 || x != s.cells[mask] {
				t.Fatalf("method %d n=%d mask=%#x got=%d want=%d", method, n, mask, s.cells[mask], x)
			}
			if x <= 256 && bitCountFrontier(mask) >= 3 {
				accepted++
			}
		}
		z := s.log
		if z.Derived+z.Accepted != accepted || z.Queries < z.Passes || z.Accepted > z.Queries ||
			z.RawRows > uint64(z.Passes*(len(rows)/n)) || z.SingleRows != uint64(len(rows)) ||
			method == 0 && (z.Queries != z.Passes || z.ExtensionChecks != 0) {
			t.Fatal("frontier counts", z)
		}
		stats[method] = z
	}
	for _, obj := range []Objective{Operations, Storage} {
		exact, _, ok := SolveWide(rows, n, 16, obj)
		if !ok {
			t.Fatal("wide rejected input")
		}
		for _, batched := range []bool{false, true} {
			p, z, ok := SolveFrontier(rows, n, obj, batched)
			if !ok || p != exact || z.States < 2 || z.Edges < 1 || !slices.Equal(before, rows) {
				t.Fatal("cover or input", batched, obj, p, exact)
			}
		}
	}
	return stats
}

func TestFrontierLiteral(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 25))
	for pass := range 42 {
		n := 1 + pass%10
		m := []int{1, 67, 256, 257, 332, 1475, 998}[pass%7]
		data := make([]byte, m*n)
		for j := range n {
			levels := []int{1, 2, 4, 5, 7, 14, 17, 40, 256}[rng.IntN(9)]
			offset := rng.IntN(256)
			for i := range m {
				val := rng.IntN(levels)
				if pass%3 == 1 {
					val = (i + j*(i/11)) % levels
				}
				data[i*n+j] = byte(val + offset)
			}
		}
		checkFrontier(t, data, n, literalFrontier(data, n))
	}
}

func TestFrontierCap(t *testing.T) {
	// The common axis has one class, hence room for 255 extra values.
	// A full parent has none, and a single exception rejects that child.
	for _, delta := range []bool{false, true} {
		data := make([]byte, 0, 512*6)
		for i := range 512 {
			x, y := byte(i), byte(i%16)
			z := byte(i / 16 % 16)
			if i == 511 && delta {
				x = 0
			}
			data = append(data, 0, 0, x, y, z, x)
		}
		checkFrontier(t, data, 6, literalFrontier(data, 6))
		var s frontier
		s.start(data, 6, 16, Operations)
		s.small()
		var store axisStore
		s.batch(&store, 3, []int{2, 3, 4})
		if store.child[2].extra != 255 || s.cells[7] != 256 {
			t.Fatal("255 slots")
		}
		s.batch(&store, 24, []int{2, 5})
		want := uint16(256)
		if delta {
			want++
		}
		if s.cells[28] != want || s.cells[56] != want {
			t.Fatal("zero slack", s.cells[28], s.cells[56])
		}
	}
}

func TestFrontierSixteen(t *testing.T) {
	var data []byte
	for x := range 11 {
		for y := range 11 {
			for z := range 11 {
				for u := range 4 {
					for i := range 8 {
						a, b := (x+i*z)%11, (y+i*z)%11
						if i == 7 {
							a += 11 * (u & 1)
							b += 11 * (u >> 1)
						}
						data = append(data, byte(a), byte(b))
					}
				}
			}
		}
	}
	q := make([]uint16, 1<<16)
	for i := range q {
		v := 1
		for range min(3, min(2, bitCountFrontier(i&0x5555))+min(2, bitCountFrontier(i&0xaaaa))) {
			v *= 11
		}
		q[i] = uint16(min(257, v<<bitCountFrontier(i>>14)))
	}
	z := checkFrontier(t, data, 16, q)
	for _, v := range z {
		if v.Derived == 0 || v.Passes == 0 || v.Reprojected == 0 || v.Queries == v.Accepted {
			t.Fatal(v)
		}
	}
}

func TestFrontierCompactRetainsAllParents(t *testing.T) {
	var s frontier
	for i := range s.reps {
		s.reps[i] = rowKey{uint32(i), uint32(i % 3), uint32(i % 7), uint32(i % 11)}
	}
	before := s.reps
	if q := s.compact(256, maskKey(0x110)); q != 21 {
		t.Fatal(q)
	}
	if q := s.compact(21, maskKey(0x100)); q != 7 {
		t.Fatal(q)
	}
	seen := map[rowKey]bool{}
	for _, x := range s.reps {
		seen[x] = true
	}
	for _, x := range before {
		if !seen[x] {
			t.Fatal("lost representative", x)
		}
	}
	for _, c := range []struct {
		rows []byte
		n    int
		obj  Objective
	}{
		{nil, 1, Operations}, {[]byte{1, 2}, 3, Storage}, {[]byte{1}, 0, Storage}, {[]byte{1}, 1, Lookups}, {make([]byte, 17), 17, Operations},
	} {
		if _, _, ok := SolveFrontier(c.rows, c.n, c.obj, true); ok {
			t.Fatal("bad input accepted")
		}
	}
}
