package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func binaryRows(k int, masks []int) []int8 {
	a := make([]int8, len(masks)*k)
	for i, x := range masks {
		for j := range k {
			a[i*k+j] = int8((x >> j) & 1)
		}
	}
	return a
}

// Direct enumeration does not construct a basis or perform elimination.
func verifyClasses(t *testing.T, k int, rows []int) {
	t.Helper()
	a := binaryRows(k, rows)
	g, rank, ok := recoverGroups(a, len(rows), k)
	same := make([]int, k)
	for j := range k {
		same[j] = (1 << k) - 1
	}
	count := 0
	all := make([]bool, 1<<k)
	for x := range 1 << k {
		n := bits.OnesCount(uint(x & rows[0]))
		parity := true
		all[x] = true
		for _, r := range rows {
			diff := bits.OnesCount(uint(x&r)) - n
			parity = parity && diff%2 == 0
			all[x] = all[x] && diff == 0
		}
		if !parity {
			continue
		}
		count++
		for j := range same {
			if (x>>j)&1 == 0 {
				same[j] &^= x
			} else {
				same[j] &= x
			}
		}
	}
	if count != 1<<(k-rank) {
		t.Fatalf("rank mismatch for %v", rows)
	}
	covered := 0
	valid := true
	for _, part := range g {
		mask := 0
		for _, j := range part.columns {
			mask |= 1 << j
		}
		if mask == 0 || covered&mask != 0 || bits.OnesCount(uint(mask)) != len(part.columns) {
			t.Fatalf("not a partition: %v", g)
		}
		for _, j := range part.columns {
			if same[j] != mask {
				t.Fatalf("rows %v, class %d: %b != %b", rows, j, mask, same[j])
			}
		}
		valid = valid && all[mask]
		covered |= mask
	}
	if valid != ok || covered != (1<<k)-1 {
		t.Fatal("incorrect integer test or uncovered column")
	}
	for x, equal := range all {
		union := true
		for j, mask := range same {
			if (x>>j)&1 != 0 && x&mask != mask {
				union = false
			}
		}
		if equal && !union || ok && equal != union {
			t.Fatalf("rows %v, subset %b", rows, x)
		}
	}
}

func TestGroupsAgainstEnumeration(t *testing.T) {
	// Every nonempty subset of rows with a common degree for k<=5.
	for k := 1; k <= 5; k++ {
		for d := 0; d <= k; d++ {
			var possible []int
			for v := range 1 << k {
				if bits.OnesCount(uint(v)) == d {
					possible = append(possible, v)
				}
			}
			for s := 1; s < 1<<len(possible); s++ {
				var rows []int
				for i, v := range possible {
					if (s>>i)&1 != 0 {
						rows = append(rows, v)
					}
				}
				verifyClasses(t, k, rows)
			}
		}
	}
	r := rand.New(rand.NewPCG(34128, 7299))
	for n := range 350 {
		k := 6 + n%5
		d := r.IntN(k + 1)
		rows := make([]int, 1+r.IntN(8*k))
		for i := range rows {
			for _, j := range r.Perm(k)[:d] {
				rows[i] |= 1 << j
			}
		}
		verifyClasses(t, k, rows)
	}
	// The first 2*k rows have rank zero. Their singleton classes fail the
	// final check, so the factorization must resume on the remaining rows.
	verifyClasses(t, 4, []int{3, 3, 3, 3, 3, 3, 3, 3, 5, 6, 9})
}

func TestIntegerCountsRequired(t *testing.T) {
	// Each of 00111 and 11000 has even parity in all four rows,
	// but their counts are (2,2,2,0) and (0,0,0,2).
	rows := []int{3, 5, 6, 24}
	r, err := CompareColumns(binaryRows(5, rows), len(rows), 5)
	if err != nil || r.Classes != 2 || r.Balanced || r.Changed || r.Group4 != r.Plain4 {
		t.Fatal("accepted parity without equal counts")
	}
}

func TestGroupProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(260017, 9821))
	for _, k := range []int{1, 14, 16, 17, 32, 63, 64, 65, 128, 129, 240, 255, 256} {
		for _, m := range []int{3, 32, 96, 543} {
			a := make([]int8, m*k)
			perm := r.Perm(k)
			for i := range m {
				for first := 0; first < k; first += 16 {
					width := min(16, k-first)
					for _, j := range r.Perm(width)[:min(width, 2)] {
						a[i*k+perm[first+j]] = 1
					}
				}
			}
			z, err := CompareColumns(a, m, k)
			if err != nil {
				t.Fatal(err)
			}
			control, err := Pack(a, m, k, Bytes)
			if err != nil || !slices.Equal(control.index, z.Plain8.index) || !slices.Equal(control.panels, z.Plain8.panels) {
				t.Fatal("changed original byte control")
			}
			if total(z.Smaller) != min(total(z.Group4), total(z.Direct)) || z.Changed != (total(z.Group4) < total(z.Plain4)) {
				t.Fatal("invalid choice")
			}
			if m == 543 && k%16 == 0 && k >= 32 {
				if !z.Changed || !z.Balanced || z.Classes != k/16 || z.Rank != k-k/16 || z.Largest != 16 {
					t.Fatalf("missing class recovery at k=%d", k)
				}
				if total(z.Group4) != int64(66*(k/16)+16*((m+31)/32)*(k/8)+5*k) {
					t.Fatal("wrong metadata or workspace charge")
				}
			}
			original := slices.Clone(a)
			clear(a)
			b := make([]int8, k*4)
			for run := range 3 {
				for j := range b {
					b[j] = int8(r.Uint32())
					if run == 0 {
						b[j] = -128
					}
				}
				want := reference(original, b, m, k)
				before := slices.Clone(b)
				for _, p := range []Product{z.Plain4, z.Plain8, z.Group4, z.Group8, z.Smaller, z.Direct} {
					check(t, p, b, want)
				}
				if !slices.Equal(b, before) {
					t.Fatal("B modified")
				}
			}
			if z.Changed {
				work := make([]uint32, z.Group4.WorkLen4())
				dst := make([]int32, 4*m)
				if testing.AllocsPerRun(10, func() {
					if err := z.Group4.Mul4(dst, b, work); err != nil {
						panic(err)
					}
				}) != 0 {
					t.Fatal("allocated")
				}
			}
		}
	}
}

func TestColumnLimits(t *testing.T) {
	for _, c := range []struct {
		a    []int8
		m, k int
	}{
		{nil, 0, 0}, {nil, 1, 0}, {[]int8{1}, 2, 1}, {[]int8{1, 0}, 2, 1}, {[]int8{2}, 1, 1},
		{[]int8{-1}, 1, 1}, {make([]int8, 257), 1, 257},
	} {
		if _, err := CompareColumns(c.a, c.m, c.k); err != ErrShape {
			t.Fatal("invalid input")
		}
	}
	for _, x := range []int8{0, 1} {
		a := make([]int8, 33*256)
		for i := range a {
			a[i] = x
		}
		z, err := CompareColumns(a, 33, 256)
		if err != nil || !z.Balanced || z.Rank != 0 || z.Classes != 256 || z.Changed {
			t.Fatal("constant columns")
		}
	}
}
