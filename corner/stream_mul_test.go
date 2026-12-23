package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestStreamTernary(t *testing.T) {
	var count int
	dst, work := []int64{-7}, make([]WordSlot, 4)
	for k, q := 1, 3; k <= 6; k, q = k+1, 3*q {
		x := make([][]int32, q)
		left, right := make([]*Stream, q), make([]*Stream, q)
		for i := range q {
			x[i] = make([]int32, k)
			for value, j := i, 0; j < k; j, value = j+1, value/3 {
				x[i][j] = int32(value%3) - 1
			}
			a, _ := Pack(x[i], 1, k)
			b, _ := Pack(x[i], k, 1)
			left[i], _ = PrepareLeftStream(a)
			right[i], _ = PrepareRightStream(b)
		}
		for i, l := range left {
			for j, r := range right {
				plan, err := JoinStreams(l, r)
				var want int64
				for t := range k {
					want += int64(x[i][t]) * int64(x[j][t])
				}
				if err != nil || plan.Mul(dst, work) != nil || dst[0] != want {
					t.Fatalf("k=%d x=%v y=%v want=%d have=%d err=%v", k, x[i], x[j], want, dst[0], err)
				}
				count++
			}
		}
	}
	if count != 597870 {
		t.Fatal(count)
	}
}

func TestStreamReuse(t *testing.T) {
	rng := rand.New(rand.NewPCG(389, 414))
	var work [32]WordSlot
	var out [242]int64
	for k := 1; k <= 65; k++ {
		random := func(n int) []int32 {
			v := make([]int32, n)
			for i := range v {
				if rng.IntN(4) == 0 {
					v[i] = int32(rng.IntN(2001)) - 1000
				}
			}
			return v
		}
		m := 1 + rng.IntN(16)
		x := random(m * k)
		a, _ := Pack(x, m, k)
		left, _ := PrepareLeftStream(a)
		untouched := slices.Clone(left.events)
		for range 32 {
			n := 1 + rng.IntN(12)
			y := random(k * n)
			b, _ := Pack(y, k, n)
			right, _ := PrepareRightStream(b)
			p, err := JoinStreams(left, right)
			if err != nil {
				t.Fatal(err)
			}
			if h, inner, w := p.Dims(); h != m || inner != k || w != n || p.Bytes() != left.Bytes()+right.Bytes() {
				t.Fatal("plan metadata")
			}
			guard := p.WorkLen() + 1
			work[0], work[guard] = WordSlot{at: -471}, WordSlot{at: -989}
			out[0], out[m*n+1] = -7, -9
			dst, buf := out[1:1+m*n], work[1:guard]
			want := direct(x, y, m, k, n)
			if err := p.Mul(dst, buf); err != nil || !slices.Equal(dst, want) || !slices.Equal(left.events, untouched) ||
				out[0] != -7 || out[m*n+1] != -9 || work[0].at != -471 || work[guard].at != -989 {
				t.Fatal(k, m, n, err, dst, want)
			}
			if p.Mul(dst[:len(dst)-1], buf) != ErrShape || len(buf) > 0 && p.Mul(dst, buf[:len(buf)-1]) != ErrShape {
				t.Fatal("short buffers")
			}
		}
	}
	if (StreamPlan{}).Mul(nil, nil) != ErrShape {
		t.Fatal("zero plan")
	}
}

func TestStreamHighTime(t *testing.T) {
	const k = math.MaxInt32
	a, _ := New(2, k, []Entry{{0, 2, 131071}, {0, 6, -131071}, {1, k - 2, 3}, {1, k - 1, -1}})
	b, _ := New(k, 2, []Entry{{0, 0, 7}, {4, 0, -16}, {k - 1, 1, 4}})
	left, _ := PrepareLeftStream(a)
	right, _ := PrepareRightStream(b)
	const x = -524284
	want := []int64{x, x, x - 45, x - 45 + 8}
	out := make([]int64, 4)
	work := make([]WordSlot, 6)
	if n := testing.AllocsPerRun(25, func() {
		p, err := JoinStreams(left, right)
		if err != nil || p.Mul(out, work) != nil || !slices.Equal(out, want) {
			t.Fatal(err, out, want)
		}
	}); n != 0 {
		t.Fatal("heap allocations", n)
	}
}
