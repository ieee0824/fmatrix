//go:build !armprobe

package indexpanel

import "testing"

func smallSetSpace(n int, rows [][]byte) *sampleSpace {
	s := &sampleSpace{n: n}
	for _, row := range rows {
		var v sampleRow
		v[n] = 1
		for _, j := range row {
			v[j] = 1
		}
		s.add(&v)
	}
	return s
}

func TestRepairIntersections(t *testing.T) {
	// Choose one column in each of three pairs. Both samples contain
	// an extra row. One violates the first two pair counts, the other
	// the last two. Their extra directions have zero intersection.
	regular := [][]byte{{0, 2, 4}, {0, 3, 4}, {0, 2, 5}, {1, 2, 4}}
	x, y := []byte{0, 1, 4}, []byte{0, 2, 3}
	a := smallSetSpace(6, append(regular, x))
	b := smallSetSpace(6, append(regular, y))
	var idx [256]byte
	active := []byte{0, 1, 2, 3, 4, 5}
	for j := range active {
		idx[j] = byte(j)
	}
	if a.rank != 5 || b.rank != 5 {
		t.Fatal(a.rank, b.rank)
	}
	for _, reverse := range []bool{false, true} {
		if reverse {
			a, b = b, a
		}
		s := sampleSpace{n: 6}
		s.constrain(a)
		s.constrain(a)
		if s.rank != 2 {
			t.Fatal("a repeated dirty direction should survive")
		}
		s.constrain(b)
		if s.rank != 3 || s.anchor(x, &idx) || s.anchor(y, &idx) {
			t.Fatal("intersection", s.rank)
		}
		c, ok := s.propose(active, regular[0])
		if !ok || c.q != 3 {
			t.Fatal("wrong dimension")
		}
		p, check := c.certificate(1, 6, 3)
		if p == nil {
			t.Fatal("no certificate")
		}
		for mask := 0; mask < 64; mask++ {
			sum := check.seed
			var row []byte
			for j := range 6 {
				if mask&(1<<j) != 0 {
					row = append(row, byte(j))
					sum += check.weight[j]
				}
			}
			ok := ((mask ^ (mask >> 1)) & 0x15) == 0x15
			if (sum == 0) != ok || s.anchor(row, &idx) != ok {
				t.Fatalf("mask %06b", mask)
			}
		}
	}
}

func TestRepairEmptyIntersection(t *testing.T) {
	a := smallSetSpace(2, [][]byte{{0}})
	b := smallSetSpace(2, [][]byte{{1}})
	s := sampleSpace{n: 2}
	s.constrain(a)
	s.constrain(b)
	if _, ok := s.propose([]byte{0, 1}, []byte{0}); ok {
		t.Fatal("disjoint samples have no possible anchor")
	}
}
