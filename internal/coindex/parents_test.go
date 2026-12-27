package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func testCoverage(x, y uint16, n int) int {
	var count int
	for t := 0; t < 1<<n; t++ {
		if uint16(t)&x == 0 || uint16(t)&y == 0 {
			count++
		}
	}
	return count
}

func TestParentTwoCoverage(t *testing.T) {
	// All 65,535 nonempty families on four columns, including a full
	// duplicate (zero difference) and families with only one parent.
	for family := 1; family < 1<<16; family++ {
		var list []uint16
		for j := range 16 {
			if family&(1<<j) != 0 {
				list = append(list, uint16(j))
			}
		}
		a, b := witnessPair(list, true)
		got := testCoverage(a, b, 4)
		if !slices.Contains(list, a) || !slices.Contains(list, b) {
			t.Fatal(family, a, b)
		}
		for i, x := range list {
			for _, y := range list[:i+1] {
				if testCoverage(x, y, 4) > got {
					t.Fatal("coverage", list, a, b, x, y)
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(7, 19))
	for pass := range 20000 {
		vals := make([]uint16, 1+rng.IntN(17))
		for i := range vals {
			vals[i] = uint16(rng.Uint32())
			if i > 0 && pass%4 == 0 && rng.IntN(2) == 1 {
				vals[i] = vals[0]
			}
		}
		x, y := witnessPair(vals, true)
		value := func(i, j uint16) int {
			return (1 << (16 - bits.OnesCount16(i))) + (1 << (16 - bits.OnesCount16(j))) - (1 << (16 - bits.OnesCount16(i|j)))
		}
		for _, i := range vals {
			for _, j := range vals {
				if value(i, j) > value(x, y) {
					t.Fatal("random set", vals, x, y, i, j)
				}
			}
		}
		rng.Shuffle(len(vals), func(i, j int) { vals[i], vals[j] = vals[j], vals[i] })
		if a, b := witnessPair(vals, true); x != a || y != b {
			t.Fatal("unstable tie", vals, a, b, x, y)
		}
	}
}

func TestParentByteDifferences(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 23))
	for i := range 65536 {
		a, b := rowKey{}, rowKey{}
		for j := range 16 {
			r := byte(rng.Uint32())
			v := r
			if i&(1<<j) != 0 {
				v ^= byte(1 + rng.IntN(255))
			}
			a[j>>2] |= uint32(r) << ((j & 3) * 8)
			b[j>>2] |= uint32(v) << ((j & 3) * 8)
		}
		if got := differences(&a, &b); int(got) != i {
			t.Fatal(i, got, a, b)
		}
	}
}

func TestParentOrderCanMissEverySkip(t *testing.T) {
	// The first direct query is the only one with a repeated key.
	// Rows 1 and 2 agree with row 3 on more columns, but neither on
	// the particular set {4,5,6} (one-based) picked by the frontier.
	rows := []byte{
		1, 1, 1, 0, 0, 0,
		0, 0, 0, 0, 1, 1,
		0, 0, 0, 1, 0, 1,
		0, 0, 0, 0, 0, 0,
	}
	run := func(useOldest bool) *witnessSearch {
		s := new(witnessSearch)
		if !s.start(rows, 6, 16, Operations) {
			t.Fatal("setup")
		}
		s.small()
		s.buildParents(ParentTwo)
		if s.candidates != 6 || s.parents[3] != 48<<16|40 {
			t.Fatal("candidate set", s.candidates, s.parents)
		}
		if useOldest {
			s.parents[3] = 48<<16 | 7
		}
		var queries []int
		s.walk(nil, func(part int) {
			queries = append(queries, part)
			s.directWords(part)
		})
		if !slices.Equal(queries, []int{56, 57, 59, 63}) {
			t.Fatal(queries)
		}
		return s
	}
	a, b := run(false), run(true)
	if a.hashed != 16 || b.hashed != 15 || a.log != b.log || !slices.Equal(a.cells, b.cells) {
		t.Fatal(a.hashed, b.hashed, a.log, b.log)
	}
}

func TestParentEverySupport(t *testing.T) {
	rng := rand.New(rand.NewPCG(16, 5))
	for pass := range 45 {
		n := 1 + pass%11
		m := []int{1, 65, 255, 256, 257, 523, 1441}[pass%7]
		a := make([]byte, n*m)
		for i := range m {
			for j := range n {
				d := byte(rng.IntN(1 + (j*pass+3)%29))
				if i > 2 && pass%2 == 0 && rng.IntN(4) != 0 {
					d = a[(i-2)*n+j]
				}
				if i > 0 && pass%3 == 1 && i%5 == 0 {
					d = a[(i-1)*n+j]
				}
				a[i*n+j] = d + 231
			}
		}
		before := slices.Clone(a)
		var ref frontier
		ref.start(a, n, 16, Operations)
		ref.explore(false)
		for r := ParentPlain; r <= ParentTwo; r++ {
			var s witnessSearch
			s.start(a, n, 16, Operations)
			s.exploreWitnesses(r)
			if ref.log != s.log || !slices.Equal(ref.cells, s.cells) || !slices.Equal(before, a) {
				t.Fatal("different projection", n, m, r, ref.log, s.log)
			}
			if s.hashed > s.log.RawRows || r == ParentPlain && s.hashed != s.log.RawRows {
				t.Fatal("hash count")
			}
			if len(s.parents) == 0 {
				continue
			}
			last := make([][256]int, n)
			for i := range m {
				ids := map[int]bool{}
				if i > 0 {
					ids[i-1] = true
				}
				for j, v := range a[i*n : (i+1)*n] {
					if last[j][v] != 0 && r != ParentPrevious {
						ids[last[j][v]-1] = true
					}
					last[j][v] = i + 1
				}
				var opts []uint16
				for y := range ids {
					var mask uint16
					for j := range n {
						if a[y*n+j] != a[i*n+j] {
							mask |= 1 << j
						}
					}
					opts = append(opts, mask)
				}
				if i == 0 {
					opts = []uint16{(1 << n) - 1}
				}
				p, q := witnessPair(opts, r == ParentTwo)
				if s.parents[i] != uint32(p)|uint32(q)<<16 {
					t.Fatal(i, n, m, r, s.parents[i], opts)
				}
			}
		}
	}
	if _, _, ok := SolveParents([]byte{1}, 1, Operations, ParentRule(4)); ok {
		t.Fatal("rule")
	}
	if _, _, ok := SolveParents(nil, 1, Operations, ParentOne); ok {
		t.Fatal("empty input")
	}
}
