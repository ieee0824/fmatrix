package lowbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFrequencyOptimum(t *testing.T) {
	// Maximizing the product of f_i^n_i is equivalent to minimizing
	// cross entropy. These exact small products fit in uint64.
	for n0 := uint32(1); n0 <= 4; n0++ {
		for n1 := uint32(1); n1 <= 4; n1++ {
			for n2 := uint32(1); n2 <= 4; n2++ {
				count := frequencies{0: n0, 38: n1, 255: n2}
				score := func(a, b, c uint32) uint64 {
					v := uint64(1)
					for range n0 {
						v *= uint64(a)
					}
					for range n1 {
						v *= uint64(b)
					}
					for range n2 {
						v *= uint64(c)
					}
					return v
				}
				for slots := uint32(3); slots <= 15; slots++ {
					f := normalize(&count, int(slots))
					if f[0]+f[38]+f[255] != slots {
						t.Fatal("slot count")
					}
					got := score(f[0], f[38], f[255])
					for i := uint32(1); i < slots-1; i++ {
						for j := uint32(1); j < slots-i; j++ {
							if got < score(i, j, slots-i-j) {
								t.Fatal("nonoptimal", n0, n1, n2, slots)
							}
						}
					}
				}
			}
		}
	}
}

func checkStream(t *testing.T, l *Left, e *EntropyLeft) {
	t.Helper()
	if m, k, w := e.Dims(); m != l.m || k != l.k || w != l.width {
		t.Fatal("dimensions")
	}
	if !slices.Equal(l.sum, e.sum) || &l.sum[0] == &e.sum[0] {
		t.Fatal("row sums")
	}
	if e.Bytes() != int64(4*(4096+len(e.state)+l.m)+2*cap(e.words)) || e.WorkBytes() != l.width*l.pitch {
		t.Fatal("byte count")
	}
	var slots, count frequencies
	for _, v := range e.table {
		slots[v>>24]++
	}
	for _, v := range l.data {
		count[uint8(v)]++
	}
	// Include the remaining information held by all four lane states.
	actual := 16 * float64(len(e.words)-1)
	for _, x := range e.state {
		if x < ansBase {
			t.Fatal("state below the normalization limit")
		}
		actual += math.Log2(float64(x) / ansBase)
	}
	var ideal float64
	for i, n := range count {
		if n != 0 {
			ideal += float64(n) * math.Log2(ansSlots/float64(slots[i]))
		}
	}
	if math.Abs(ideal-actual) >= float64(len(l.data))*math.Log2(17.0/16) {
		t.Fatal("coding bound", actual, ideal)
	}
	for _, step := range []int{len(e.state), 16, e.WorkBytes(), len(l.data)} {
		d := e.cursor()
		fast := d
		out := make([]int8, len(l.data))
		other := make([]int8, len(out))
		for i := 0; i < len(out); i += step {
			d.decodeGo(out[i:i+step], &e.table)
			fast.decode(other[i:i+step], &e.table)
			if d.state != fast.state || len(d.words) != len(fast.words) {
				t.Fatal("decoder state", i, step)
			}
		}
		if !slices.Equal(l.data, out) || !slices.Equal(l.data, other) {
			t.Fatal("round trip", l.m, l.k, l.width, step)
		}
		var empty ansState
		for j := range e.state {
			empty[j] = ansBase
		}
		if len(d.words) != 1 || d.words[0] != 0 || d.state != empty {
			t.Fatal("terminal state", d.state, len(d.words))
		}
	}
}

func TestEntropyExtremes(t *testing.T) {
	rng := rand.New(rand.NewPCG(295, 142))
	for mode := range 6 {
		const k = 3072
		data := make([]int8, 32*k)
		for i := range data {
			switch mode {
			case 0:
				data[i] = -128
			case 1:
				data[i] = 127
			case 2:
				data[i] = int8(i)
			case 3:
				data[i] = int8(rng.Uint32())
			case 4:
				if i < 256 {
					data[i] = int8(i)
				}
			case 5:
				if rng.IntN(19) == 0 {
					data[i] = int8(rng.Uint32())
				}
			}
		}
		l, _ := PackLeft(data, 32, k, 8)
		e, err := l.Compress()
		if err != nil {
			t.Fatal(err)
		}
		checkStream(t, l, e)
		for _, lanes := range []int{4, 8, 16} {
			more, err := l.compress(lanes)
			if err != nil {
				t.Fatal(err)
			}
			checkStream(t, l, more)
		}
		if mode <= 1 && len(e.words) != 1 {
			t.Fatal("constant stream")
		}
		if mode == 2 && e.Bytes() <= l.Bytes() {
			t.Fatal("uniform stream must include overhead")
		}
	}
}

func TestEntropyProduct(t *testing.T) {
	rng := rand.New(rand.NewPCG(1681, 236))
	draw := func(size, w int) []int8 {
		x := make([]int8, size)
		for i := range x {
			x[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
		}
		return x
	}
	for _, w := range []int{1, 2, 4, 8} {
		for _, k := range []int{1, 15, 16, 17, 31, 64, 193, 1280, 4097} {
			m := 1 + rng.IntN(47)
			l, err := PackLeft(draw(m*k, w), m, k, w)
			if err != nil {
				t.Fatal(err)
			}
			e, err := l.Compress()
			if err != nil {
				t.Fatal(err)
			}
			checkStream(t, l, e)
			for _, v := range []int{1, 2, 4, 8} {
				n := 1 + rng.IntN(6)
				if v == 8 {
					n = 1
				}
				x := draw(k*n, v)
				b, _ := PackRight(x, k, n, v)
				dst := make([]int32, m*n+2)
				dst[0], dst[len(dst)-1] = 465, 788
				got := dst[1 : len(dst)-1]
				want := make([]int32, m*n)
				l.portable(want, b, 0)
				for _, length := range []int{e.WorkBytes(), 2*e.WorkBytes() + 3, len(l.data) + 5} {
					buf := make([]int8, length+2)
					buf[0], buf[len(buf)-1] = 39, -57
					work := buf[1 : 1+length]
					clear(got)
					if err := e.Mul(got, b, work); err != nil || !slices.Equal(got, want) {
						t.Fatal("product", w, k, v, m, n, err)
					}
					if n == 1 {
						clear(got)
						if err := e.MulVec(got, x, work); err != nil || !slices.Equal(got, want) {
							t.Fatal("vector", w, k, v, m, n, err)
						}
					}
					if buf[0] != 39 || buf[len(buf)-1] != -57 || dst[0] != 465 || dst[len(dst)-1] != 788 {
						t.Fatal("guard")
					}
				}
			}
		}
	}
}

func TestEntropyGuard(t *testing.T) {
	var e0 EntropyLeft
	var l0 Left
	if _, err := l0.Compress(); err != ErrShape || e0.Mul(nil, &Right{}, nil) != ErrShape || e0.MulVec(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	const m, k = 27, 129
	x := make([]int8, k)
	l, _ := PackLeft(make([]int8, m*k), m, k, 4)
	e, _ := l.Compress()
	b, _ := PackRight(x, k, 1, 8)
	c := make([]int32, m)
	c[0] = 455
	short := make([]int8, e.WorkBytes()-1)
	if e.Mul(c, b, short) != ErrWorkspace || e.MulVec(c, x, short) != ErrWorkspace || e.Mul(c[:m-1], b, nil) != ErrShape || e.MulVec(c, x[1:], nil) != ErrShape || c[0] != 455 {
		t.Fatal("guard")
	}
	work := make([]int8, e.WorkBytes())
	if testing.AllocsPerRun(8, func() { e.Mul(c, b, work); e.MulVec(c, x, work) }) != 0 {
		t.Fatal("allocation")
	}
}
