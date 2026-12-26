package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkPositions(t *testing.T, cols []byte, m, k, d int) Preparation {
	t.Helper()
	a := make([]int8, m*k)
	for i := range m {
		for _, j := range cols[i*d : (i+1)*d] {
			a[i*k+int(j)] = 1
		}
	}
	src := slices.Clone(cols)
	p, stats, err := PackPositions(src, m, k, d)
	if err != nil {
		t.Fatalf("shape %d %d %d: %v", m, k, d, err)
	}
	q, other, err := PackSpread(src, m, k, d)
	if err != nil || other.Sample != stats.Sample || other.Added >= k || other.Added+other.Sample > m || total(q) > int64(m*d) {
		t.Fatalf("spread %+v %v", other, err)
	}
	control, err := DirectPositions(src, m, k, d)
	if err != nil || !slices.Equal(src, cols) {
		t.Fatal("invalid direct or changed input")
	}
	clear(src)
	if total(p) > total(control) || stats.Added > k-1 || stats.Sample+stats.Added > m || stats.Sample > 2*k {
		t.Fatalf("bad cost or witnesses %+v", stats)
	}
	if stats.Kind != "direct" {
		order := 0
		if stats.Kind == "reordered" {
			order = k
		}
		if int(total(p)) != 16*((m+31)/32)*d+66*stats.Panels+order || p.WorkLen4() != 16*stats.Panels {
			t.Fatal("wrong cost or scratch")
		}
	}
	if stats.Attempts != 0 && stats.Attempts != stats.Added+1 {
		t.Fatal("incorrect retries")
	}
	b := make([]int8, k*4)
	for run := range 3 {
		for j := range b {
			b[j] = int8(j*157 + run)
			if run == 0 {
				b[j] = -128
			} else if run == 1 {
				b[j] = 127
			}
		}
		original := slices.Clone(b)
		want := reference(a, b, m, k)
		check(t, p, b, want)
		check(t, q, b, want)
		check(t, control, b, want)
		if !slices.Equal(b, original) {
			t.Fatal("changed B")
		}
	}
	dst, work := make([]int32, m*4), make([]uint32, p.WorkLen4())
	if testing.AllocsPerRun(3, func() {
		if err := p.Mul4(dst, b, work); err != nil {
			panic(err)
		}
	}) != 0 {
		t.Fatal("allocation")
	}
	return stats
}

func TestPositions(t *testing.T) {
	r := rand.New(rand.NewPCG(88142, 443))
	for _, k := range []int{1, 16, 17, 28, 32, 64, 65, 128, 129, 255, 256} {
		for _, m := range []int{1, 15, 31, 32, 33, 64, 127, 513} {
			for mode := range 4 {
				perm := r.Perm(k)
				var cols []byte
				for range m {
					base := len(cols)
					switch mode {
					case 0:
					case 1:
						for j := range k {
							cols = append(cols, byte(j))
						}
					case 2:
						for _, j := range r.Perm(k)[:(k+5)/6] {
							cols = append(cols, byte(j))
						}
					case 3:
						for j := 0; j < k; j += 16 {
							for _, v := range r.Perm(min(k-j, 16))[:min(k-j, 3)] {
								cols = append(cols, byte(perm[j+v]))
							}
						}
					}
					slices.Sort(cols[base:])
				}
				stats := checkPositions(t, cols, m, k, len(cols)/m)
				if mode == 3 && k%16 == 0 && k > 16 && m == 513 && stats.Kind != "reordered" {
					t.Fatal(stats)
				}
			}
		}
	}
}

func TestLateWitnesses(t *testing.T) {
	// The entire prefix and all but the last few rows are identical.
	// Swapping column zero for column 16 defeats every prefix partition.
	// Further swaps force a class that is wider than the hardware table.
	const m, k, d = 1025, 32, 16
	for _, n := range []int{0, 1, 2, 7, 15, 16} {
		cols := make([]byte, 0, m*d)
		for i := range m {
			skip := -1
			if i >= m-n {
				skip = (16 - (i - (m - n))) % 16
			}
			for j := range d {
				if j != skip {
					cols = append(cols, byte(j))
				}
			}
			if skip >= 0 {
				cols = append(cols, 16)
			}
		}
		stats := checkPositions(t, cols, m, k, d)
		kind := "reordered"
		if n == 0 {
			kind = "natural"
		} else if n == 16 {
			kind = "direct"
		}
		if stats.Kind != kind || stats.Added != n {
			t.Fatalf("late swaps=%d got %+v", n, stats)
		}
	}
}

func TestPositionValidation(t *testing.T) {
	for _, x := range []struct {
		a       []byte
		m, k, d int
	}{
		{nil, 0, 1, 0}, {nil, 1, 0, 0}, {nil, 1, 257, 0}, {nil, 1, 2, 3}, {nil, 1, 1, -1},
		{[]byte{1}, 1, 1, 1}, {[]byte{2, 1}, 1, 4, 2}, {[]byte{1, 1}, 1, 3, 2},
		{[]byte{0, 1, 2}, 2, 3, 2}, {[]byte{0, 1}, 1, 3, 1}, {[]byte{1}, 1, 2, 0},
	} {
		if _, _, err := PackPositions(x.a, x.m, x.k, x.d); err != ErrShape {
			t.Fatal("invalid input", x)
		}
		if _, err := DirectPositions(x.a, x.m, x.k, x.d); err != ErrShape {
			t.Fatal("invalid direct", x)
		}
	}
}
