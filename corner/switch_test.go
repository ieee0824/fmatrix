package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func verifySwitches(t *testing.T, a, b *Matrix, m, k, n int, want []int64) {
	t.Helper()
	p, err := PrepareSwitches(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if u, v, w := p.Dims(); u != m || v != k || w != n {
		t.Fatal("wrong shape")
	}
	size := p.WorkLen()
	empty := a.Count() == 0 || b.Count() == 0
	if (p.Bytes() == 0) != empty || (p.WorkBytes() == 0) != empty ||
		!empty && size != m+n+2 || len(p.events) > 2*(a.Count()+b.Count()) {
		t.Fatal("wrong size")
	}
	got := make([]int64, m*n+2)
	work := make([]SwitchSlot, size+2)
	dirty := SwitchSlot{at: -2, offset: -7, next: [2]int{-1, -1}}
	for i := range work {
		work[i] = dirty
	}
	for i := range got {
		got[i] = -17
	}
	for range 2 {
		if err := p.Mul(got[1:1+m*n], work[1:1+size]); err != nil ||
			!slices.Equal(got[1:1+m*n], want) || got[0] != -17 || got[1+m*n] != -17 ||
			work[0] != dirty || work[size+1] != dirty {
			t.Fatal("switches", err, m, k, n, got, want)
		}
	}
	if p.Mul(nil, nil) != ErrShape || size > 0 && p.Mul(got[1:1+m*n], work[:size-1]) != ErrShape {
		t.Fatal("missing length check")
	}
}

func TestSwitchBounds(t *testing.T) {
	v := []int32{math.MinInt32, math.MaxInt32}
	a, _ := Pack(v, 2, 1)
	b, _ := Pack(v, 1, 2)
	verifySwitches(t, a, b, 2, 1, 2, direct(v, v, 2, 1, 2))
	if _, err := PrepareSwitches(b, a); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := PrepareSwitches(nil, b); err != ErrShape {
		t.Fatal(err)
	}
	var nilPlan *SwitchPlan
	if nilPlan.Mul(nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
	const k = math.MaxInt32
	e := []Entry{{0, k - 1, 2}, {1, 0, -2}, {1, 1, 3}, {2, 65536, 4}, {3, 255, -7}}
	f := []Entry{{0, 0, 1}, {65536, 1, -4}, {k - 2, 0, 2}}
	a, _ = New(4, k, e)
	b, _ = New(k, 2, f)
	want := make([]int64, 8)
	for _, x := range e {
		for _, y := range f {
			value := x.Value * y.Value * int64(k-max(x.Col, y.Row))
			for i := x.Row; i < 4; i++ {
				for j := y.Col; j < 2; j++ {
					want[2*i+j] += value
				}
			}
		}
	}
	verifySwitches(t, a, b, 4, k, 2, want)
	verifyStars(t, a, b, 4, k, 2, want)
	p, _ := PrepareSwitches(a, b)
	work := make([]SwitchSlot, p.WorkLen())
	out := make([]int64, 8)
	if p.Bytes()+p.WorkBytes() > 2048 || testing.AllocsPerRun(50, func() {
		if p.Mul(out, work) != nil {
			panic("Mul")
		}
	}) != 0 {
		t.Fatal("unexpected allocation")
	}
}

func TestTimeOrderWide(t *testing.T) {
	r := rand.New(rand.NewPCG(476, 410))
	for _, k := range []int{1, 5, 255, 256, 257, 65536, 65537, 1<<24 + 1, math.MaxInt32} {
		src := make([]Entry, 241)
		for i := range src {
			src[i] = Entry{int32(i), int32(r.IntN(k)), int64(i + 1)}
		}
		src[0].Col = int32(k - 1)
		want := transpose(src, k)
		if !slices.Equal(timeOrder(src, k), want) {
			t.Fatal("unstable time order", k)
		}
	}
}

// Compare the two shared recency lists with an independent merge of
// the two event sequences of each output cell. The sentinel at k is
// included. A zero value and a zero moment can suppress a boundary.
func switchOracle(x, y []int32) (uint64, uint64) {
	var prev [2]int32
	var moment [2]int64
	var structural, used uint64
	last := -1
	for i := 0; i <= len(x); i++ {
		var next [2]int32
		if i < len(x) {
			next = [2]int32{x[i], y[i]}
		}
		for phase := 0; phase < 3; phase++ {
			for side := range 2 {
				a, b := prev[side], next[side]
				if a == b {
					continue
				}
				if phase == 0 && b != 0 || phase == 1 && (a == 0 || b == 0) || phase == 2 && a != 0 {
					continue
				}
				if last != -1 && last != side && prev != [2]int32{} {
					structural++
					if (prev[0] != 0 || moment[0] != 0) && (prev[1] != 0 || moment[1] != 0) {
						used++
					}
				}
				moment[side] += int64(len(x)-i) * (int64(b) - int64(a))
				prev[side] = b
				last = side
			}
		}
	}
	return structural, used
}

func TestSwitchCancellations(t *testing.T) {
	// 243 rows and columns cover every pair of signed ternary series
	// of length five, including equal times, zeros and cancellations.
	const k, q = 5, 243
	a, b := make([]int32, q*k), make([]int32, q*k)
	x := make([]int32, q*k)
	for i := range q {
		for j, v := 0, i; j < k; j, v = j+1, v/3 {
			change := int32(v%3 - 1)
			x[i*k+j] = change
			if i > 0 {
				change += a[(i-1)*k+j]
			}
			a[i*k+j], b[j*q+i] = change, change
		}
	}
	left, _ := Pack(a, q, k)
	right, _ := Pack(b, k, q)
	verifySwitches(t, left, right, q, k, q, direct(a, b, q, k, q))
	p, err := PrepareSwitches(left, right)
	if err != nil {
		t.Fatal(err)
	}
	var want, structural uint64
	for i := range q {
		for j := range q {
			u, used := switchOracle(x[i*k:(i+1)*k], x[j*k:(j+1)*k])
			want += used
			structural += u
		}
	}
	if stats := p.Traffic(); stats != (Traffic{structural, want}) {
		t.Fatal(stats, structural, want)
	}
	if got := p.Visits(); got != want {
		t.Fatal("switch visits", got, want)
	}
}
