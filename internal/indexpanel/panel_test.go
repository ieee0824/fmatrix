package indexpanel

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func reference(a, b []int8, m, k int) []int32 {
	want := make([]int32, m*4)
	for i := range m {
		for j, x := range a[i*k : (i+1)*k] {
			for d := 0; d < 4; d++ {
				want[i*4+d] += int32(x) * int32(b[j*4+d])
			}
		}
	}
	return want
}

type product interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

func check(t *testing.T, p product, b []int8, want []int32) {
	t.Helper()
	space := make([]uint32, p.WorkLen4()+2)
	for i := range space {
		space[i] = 0xef330681
	}
	work := space[1 : len(space)-1 : len(space)-1]
	buf := make([]int32, len(want)+2)
	dst := buf[1 : len(buf)-1 : len(buf)-1]
	for i, v := range want {
		dst[i] = ^v
	}
	if err := p.Mul4(dst, b, work); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dst, want) {
		for i, v := range dst {
			if v != want[i] {
				t.Fatalf("%T output %d = %d, want %d (m=%d k=%d)", p, i, v, want[i], len(want)/4, len(b)/4)
			}
		}
	}
	if space[0] != 0xef330681 || space[len(space)-1] != space[0] || buf[0] != 0 || buf[len(buf)-1] != 0 {
		t.Fatal("overrun")
	}
	if p.Mul4(dst[1:], b, work) != ErrShape || p.Mul4(dst, b[1:], work) != ErrShape || len(work) > 0 && p.Mul4(dst, b, work[1:]) != ErrShape {
		t.Fatal("accepted incorrect size")
	}
}

func TestMatrixProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(2209, 3200))
	for _, m := range []int{1, 2, 15, 16, 31, 32, 33, 63, 64, 65, 127} {
		for _, k := range []int{1, 2, 3, 4, 8, 15, 16, 17, 30, 31, 32, 33, 76, 128, 255, 256, 257, 513} {
			for kind := range 5 {
				a := make([]int8, m*k)
				for i := range m {
					row := a[i*k : (i+1)*k]
					switch kind {
					case 0:
					case 1:
						for j := range row {
							row[j] = 1
						}
					case 2:
						for _, j := range r.Perm(k)[:(k+2)/3] {
							row[j] = 1
						}
					case 3:
						for j := range row {
							if r.IntN(7) == 0 {
								row[j] = 1
							}
						}
					case 4:
						row[i%k] = 1
					}
				}
				b := make([]int8, 4*k+1)[1:]
				for j := range b {
					switch j % 4 {
					case 0:
						b[j] = -128
					case 1:
						b[j] = 127
					default:
						b[j] = int8(r.Uint32())
					}
				}
				want := reference(a, b, m, k)
				var dp *Plan
				for s := Minimum; s <= Bytes; s++ {
					p, err := Pack(a, m, k, s)
					if err != nil {
						t.Fatal(err)
					}
					switch s {
					case Minimum:
						dp = p
					case Longest:
						if p.Panels() > dp.Panels() || p.Bytes()+4*p.WorkLen4() < dp.Bytes()+4*dp.WorkLen4() {
							t.Fatal("suboptimal DP")
						}
					case Bytes:
						if !slices.Equal(dp.panels, p.panels) || len(p.index) != 2*len(dp.index) {
							t.Fatal("different cuts")
						}
					}
					check(t, p, b, want)
				}
				if kind != 3 && k <= 256 {
					p, err := PackDirect(a, m, k)
					if err != nil {
						t.Fatal(err)
					}
					check(t, p, b, want)
				}
			}
		}
	}
}

func TestTightGreedy(t *testing.T) {
	for g := 2; g <= 35; g++ {
		for _, m := range []int{2, 32, 127} {
			k := 15*(g-1) + 8 - g%2
			a := make([]int8, m*k)
			for i := range m {
				for j := 7; j < k; j++ {
					if j/15%2 == i%2 {
						a[i*k+j] = 1
					}
				}
			}
			p, _ := Pack(a, m, k, Minimum)
			q, _ := Pack(a, m, k, Longest)
			d := 15*g/2 - 7
			if p.Panels() != g || q.Panels() != g || p.Slots() != d || q.Slots() != 2*d {
				t.Fatalf("G=%d m=%d: metadata %d/%d, slots %d/%d", g, m, p.Panels(), q.Panels(), p.Slots(), q.Slots())
			}
			b := make([]int8, 4*k)
			for j := range b {
				b[j] = int8(131*j + 31)
			}
			want := reference(a, b, m, k)
			check(t, p, b, want)
			check(t, q, b, want)
		}
	}
}

// Enumerate every sequence of cuts, recursively evaluating all legal
// intervals without using the planner or its incremental row counters.
func brute(a []int8, m, k int) int {
	best := math.MaxInt
	var search func(int, int)
	search = func(left, cost int) {
		if left == k {
			best = min(best, cost)
			return
		}
		for end := left + 1; end <= min(k, left+16); end++ {
			lo, hi := k, 0
			for i := range m {
				count := 0
				for _, v := range a[i*k+left : i*k+end] {
					if v > 0 {
						count++
					}
				}
				lo, hi = min(lo, count), max(hi, count)
			}
			if end-left == 16 && lo != hi {
				continue
			}
			search(end, cost+66+((m+31)/32)*16*hi)
		}
	}
	search(0, 0)
	return best
}

func TestAllCuts(t *testing.T) {
	for k := 1; k <= 6; k++ {
		for mask := 0; mask < 1<<(2*k); mask++ {
			a := make([]int8, 2*k)
			for i := range a {
				a[i] = int8(mask >> i & 1)
			}
			p, _ := Pack(a, 2, k, Minimum)
			if got, want := p.Bytes()+4*p.WorkLen4(), brute(a, 2, k); got != want {
				t.Fatalf("k=%d mask=%x: %d != %d", k, mask, got, want)
			}
		}
	}
	for _, same := range []bool{false, true} {
		a := make([]int8, 34)
		a[0], a[16], a[17+15] = 1, 1, 1
		if same {
			a[17+16] = 1
		}
		p, _ := Pack(a, 2, 17, Minimum)
		if p.Bytes()+4*p.WorkLen4() != brute(a, 2, 17) {
			t.Fatal("width 16")
		}
	}
}

func TestRejectAndReuse(t *testing.T) {
	for _, a := range [][]int8{nil, {-1}, {2}, {1, 2}} {
		if _, err := Pack(a, 1, len(a), Minimum); err != ErrShape {
			t.Fatal("binary")
		}
		if _, err := PackDirect(a, 1, len(a)); err != ErrShape {
			t.Fatal("direct binary")
		}
	}
	if _, err := PackDirect([]int8{1, 0}, 2, 1); err != ErrShape {
		t.Fatal("irregular")
	}
	if _, err := Pack([]int8{1}, 1, 1, 3); err != ErrShape {
		t.Fatal("strategy")
	}
	if _, err := Pack([]int8{1}, math.MaxInt, 2, Minimum); err != ErrShape {
		t.Fatal("shape")
	}
	a := make([]int8, 65*17)
	for i := range a {
		if i%17 == 16 {
			a[i] = 1
		}
	}
	one, _ := PackDirect(a, 65, 17)
	p, _ := Pack(a, 65, 17, Minimum)
	clear(a)
	for _, v := range []product{p, one} {
		w := make([]uint32, v.WorkLen4())
		b, d := make([]int8, 17*4), make([]int32, 65*4)
		if testing.AllocsPerRun(5, func() {
			if v.Mul4(d, b, w) != nil {
				panic("product")
			}
		}) != 0 {
			t.Fatal("allocated")
		}
		b[16*4+2] = -114
		if v.Mul4(d, b, w) != nil || d[2] != -114 || d[len(d)-2] != -114 {
			t.Fatal("operands not independent")
		}
	}
}
