package cyclic

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkProduct(t *testing.T, k int, x, y []Pulse) {
	t.Helper()
	m, n := len(x), len(y)
	a, b := make([]int32, m*k), make([]int32, k*n)
	for i, f := range x {
		for h := range k {
			a[i*k+h] = value(f, h, k)
		}
	}
	for j, f := range y {
		for h := range k {
			b[h*n+j] = value(f, h, k)
		}
	}
	want := make([]int64, m*n)
	for i := range m {
		for h := range k {
			for j := range n {
				want[i*n+j] += int64(a[i*k+h]) * int64(b[h*n+j])
			}
		}
	}
	l, el := NewLeft(k, x)
	r, er := NewRight(k, y)
	u, eu := PackLeft(a, m, k)
	v, ev := PackRight(b, k, n)
	if el != nil || er != nil || eu != nil || ev != nil {
		t.Fatal(k, el, er, eu, ev)
	}
	for _, left := range []*Family{l, u} {
		for _, right := range []*Family{r, v} {
			p, err := Prepare(left, right)
			if err != nil {
				t.Fatal(k, err)
			}
			got := make([]int64, len(want)+1)
			for i := range got {
				got[i] = 12345
			}
			for _, c := range []counter{rectangle, byFloors} {
				err = p.multiply(got[:len(want)], c)
				if err != nil || !slices.Equal(got[:len(want)], want) || got[len(want)] != 12345 {
					t.Fatal(k, x, y, got, want, err)
				}
				clear(got[:len(want)])
			}
			i := 0
			err = p.Visit(got, func(j int, row []int64) error {
				if i != j || cap(row) != n || !slices.Equal(row, want[i*n:(i+1)*n]) {
					t.Fatal(k, i, j, row)
				}
				i++
				return nil
			})
			if err != nil || i != m {
				t.Fatal(i, m, err)
			}
		}
	}
}

func TestAllPulseProducts(t *testing.T) {
	total := 0
	for k := 1; k <= 10; k++ {
		var x, y []Pulse
		for a := range k {
			for b := range k {
				for w := 0; w <= k; w++ {
					x = append(x, Pulse{int32(a), int32(b), int32(w), -7, 5})
					y = append(y, Pulse{int32(a), int32(b), int32(w), 11, -8})
				}
			}
		}
		checkProduct(t, k, x, y)
		total += len(x) * len(y)
	}
	t.Log(total)
}

func TestCyclicProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(22748, 90911))
	total := 0
	for i := range 500 {
		k := []int{3, 18, 37, 105, 252, 1024, 1505, 1 + r.IntN(760)}[i%8]
		values := func() []Pulse {
			x := make([]Pulse, 1+r.IntN(12))
			for j := range x {
				x[j] = Pulse{int32(r.Uint32()), int32(r.Uint32()), int32(r.IntN(k + 1)), r.Int32N(65535) - 32767, r.Int32N(65535) - 32767}
			}
			return x
		}
		x, y := values(), values()
		checkProduct(t, k, x, y)
		total += len(x) * len(y)
	}
	checkProduct(t, 2, []Pulse{{1, 0, 1, math.MaxInt32, math.MinInt32}}, []Pulse{{1, 0, 1, -math.MaxInt32, math.MaxInt32}})
	t.Log(total)
}

func TestCyclicBuffers(t *testing.T) {
	x := []Pulse{{3, 1, 2, 1, -2}, {5, 7, 3, -7, 8}}
	l, _ := NewLeft(12, x)
	r, _ := NewRight(12, x)
	p, _ := Prepare(l, r)
	out := make([]int64, 4)
	var blank Plan
	emit := func(int, []int64) error { return nil }
	for _, err := range []error{blank.Mul(nil), blank.Visit(out, emit), p.Visit(out, nil), p.Mul(out[:3]), p.Visit(out[:1], emit)} {
		if err != ErrShape {
			t.Fatal(err)
		}
	}
	stop := errors.New("stop")
	rows := 0
	if err := p.Visit(out, func(int, []int64) error { rows++; return stop }); err != stop || rows != 1 {
		t.Fatal(rows, err)
	}
	alloc := testing.AllocsPerRun(100, func() {
		if p.Mul(out) != nil || p.Visit(out, emit) != nil {
			t.Fatal("failed")
		}
	})
	if alloc != 0 {
		t.Fatal(alloc)
	}
}
