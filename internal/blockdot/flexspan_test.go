//go:build armprobe || chainbench

package blockdot

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent set-cover oracle. Remove any single or all still-needed
// positions in any legal window, including windows overlapping earlier ones.
// No assumption about the leftmost nonzero, order of windows or residues.
func flexOracle(k int, rule FlexSpanRule) []int {
	d := make([]int, 1<<k)
	for mask := 1; mask < len(d); mask++ {
		best := math.MaxInt
		for start := range k {
			if mask&(1<<start) != 0 {
				best = min(best, 3+d[mask&^(1<<start)])
			}
			if rule == FlexSingles || rule == FlexFixed4 && start%4 != 0 {
				continue
			}
			for width := 4; start+width <= k; width += 4 {
				rest := mask &^ (((1 << width) - 1) << start)
				if rest != mask {
					best = min(best, 4+width+d[rest])
				}
				if rule != FlexFreeRun {
					break
				}
			}
		}
		d[mask] = best
	}
	return d
}

func flexCheckStreams(t *testing.T, q *FlexSpan4, src []int8, rule FlexSpanRule) {
	t.Helper()
	g := (q.k + 65535) / 65536
	if len(q.desc) != q.m*g || len(q.cols) != len(q.vals) || q.WorkLen4() != 0 ||
		cap(q.desc) != len(q.desc) || cap(q.spans) != len(q.spans) || cap(q.quads) != len(q.quads) ||
		cap(q.cols) != len(q.cols) || cap(q.vals) != len(q.vals) ||
		q.Bytes() != 4*(q.m*g+q.Spans()+q.Quads())+3*q.Singles() {
		t.Fatal("incorrect storage accounting")
	}
	got := make([]int8, len(src))
	a, s, u := 0, 0, 0
	for i, d := range q.desc {
		base := i/g*q.k + (i%g)*65536
		n := min(65536, q.k-(i%g)*65536)
		for range d >> 17 {
			h := q.spans[s]
			s++
			start, count := int(h&65535), int(h>>16)
			if count == 0 || start+4*count > n || rule == FlexSingles ||
				rule != FlexFreeRun && count != 1 || rule == FlexFixed4 && start%4 != 0 {
				t.Fatalf("rule %d illegal span %d+%d in %d", rule, start, 4*count, n)
			}
			owned := 0
			for j := range 4 * count {
				v := int8(q.quads[u+j/4] >> (8 * (j % 4)))
				if v != 0 {
					if got[base+start+j] != 0 {
						t.Fatal("duplicate span coefficient")
					}
					got[base+start+j] = v
					owned++
				}
			}
			if owned < 3 {
				t.Fatal("unprofitable span", owned)
			}
			u += count
		}
		for range d & 0x1ffff {
			j := int(q.cols[a])
			if j >= n || q.vals[a] == 0 || got[base+j] != 0 {
				t.Fatal("invalid single", j)
			}
			got[base+j] = q.vals[a]
			a++
		}
	}
	if a != q.Singles() || s != q.Spans() || u != q.Quads() || !slices.Equal(src, got) {
		t.Fatalf("inconsistent streams rule=%d k=%d", rule, q.k)
	}
}

func TestFlexSpanOptimal(t *testing.T) {
	for k := 1; k <= 13; k++ {
		row := make([]int8, k)
		rhs := make([]int8, 4*k)
		for i := range rhs {
			rhs[i] = int8(71*i - 128)
		}
		for rule := FlexSingles; rule <= FlexFreeRun; rule++ {
			for mask, want := range flexOracle(k, rule) {
				var sum [4]int32
				for i := range row {
					row[i] = 0
					if mask&(1<<i) != 0 {
						row[i] = int8(i*17 - 128)
						for c := range sum {
							sum[c] += int32(row[i]) * int32(rhs[4*i+c])
						}
					}
				}
				q, err := PackFlexSpan4(row, 1, k, rule)
				if err != nil || q.Bytes() != want+4 {
					t.Fatalf("rule=%d k=%d mask=%b want=%d plan=%+v err=%v", rule, k, mask, want+4, q, err)
				}
				flexCheckStreams(t, q, row, rule)
				got := [4]int32{1, 2, 3, 4}
				if q.MulGo4(got[:], rhs, nil) != nil || got != sum {
					t.Fatalf("rule=%d k=%d mask=%b got=%v want=%v", rule, k, mask, got, sum)
				}
			}
		}
	}
}

// Check the residue minima against enumerating every length directly,
// including at non-multiple-of-four segment lengths with a dense tail.
func TestFlexSpanAllLengths(t *testing.T) {
	r := rand.New(rand.NewPCG(240, 29))
	for k := 14; k <= 260; k++ {
		row := make([]int8, k)
		d := make([]int, k+1)
		for _, density := range []int{15, 55, 90, 100} {
			for i := k - 1; i >= 0; i-- {
				row[i] = 0
				d[i] = d[i+1]
				if r.IntN(100) < density || i >= k-3 {
					row[i] = -1
					d[i] += 3
					for width := 4; width <= k; width += 4 {
						d[i] = min(d[i], 4+width+d[min(k, i+width)])
					}
				}
			}
			q, err := PackFlexSpan4(row, 1, k, FlexFreeRun)
			if err != nil || q.Bytes() != 4+d[0] {
				t.Fatalf("k=%d density=%d want=%d plan=%+v err=%v", k, density, 4+d[0], q, err)
			}
			flexCheckStreams(t, q, row, FlexFreeRun)
		}
	}
}

func TestFlexSpanExamples(t *testing.T) {
	for _, tc := range []struct {
		row   []int8
		bytes [4]int
	}{
		{[]int8{0, 0}, [4]int{4, 4, 4, 4}},
		{[]int8{1, 0, 0, 1, 1, 1, 1, 0}, [4]int{19, 18, 15, 15}},
		{[]int8{1, -1, 2, -2, 3, -3, 4}, [4]int{25, 21, 20, 20}},
		{[]int8{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, [4]int{40, 28, 28, 20}},
	} {
		for rule := FlexSingles; rule <= FlexFreeRun; rule++ {
			q, err := PackFlexSpan4(tc.row, 1, len(tc.row), rule)
			if err != nil || q.Bytes() != tc.bytes[rule] {
				t.Fatalf("rule=%d row=%v plan=%+v err=%v", rule, tc.row, q, err)
			}
		}
	}
	row := []int8{1, -1, 2, -2, 3, -3, 4}
	q, err := PackFlexSpan4(row, 1, 7, FlexFreeRun)
	if err != nil || !slices.Equal(q.spans, []uint32{0x10000, 0x10003}) ||
		!slices.Equal(q.quads, []uint32{0xfe02ff01, 0x04fd0300}) {
		t.Fatal("overlap", err, q)
	}
	b := make([]int8, 4*len(row))
	for i := range row {
		k := int8(i)
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = k, 1, 2*k+1, -k
	}
	out := make([]int32, 4)
	if q.MulGo4(out, b, nil) != nil || !slices.Equal(out, []int32{18, 4, 40, -18}) {
		t.Fatal("overlap result", out)
	}
}

func TestFlexSpanProducts(t *testing.T) {
	const m = 6
	r := rand.New(rand.NewPCG(973, 884))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 11, 16, 31, 96, 125, 257, 4095, 65533, 65534, 65535, 65536, 65537, 65539, 65540, 131071} {
		src := make([]int8, m*k+1)[1:]
		b := make([]int8, 4*k+3)[3:]
		for j := range b {
			b[j] = int8(r.Uint32())
		}
		expected := make([]int32, m*4)
		for i := range m {
			var row [4]int64
			for j := range k {
				var v int8
				switch i {
				case 1:
					v = -128
				case 2:
					if j%7 != 2 && j%7 != 6 {
						v = 127
					}
				case 3:
					if j < 4 || j >= k-4 || (j >= 65533 && j <= 65538) {
						v = -7
					}
				case 4, 5:
					if r.IntN(100) < 12+68*(i-4) {
						v = int8(r.Uint32())
					}
				}
				src[i*k+j] = v
				for c := range 4 {
					row[c] += int64(v) * int64(b[4*j+c])
				}
			}
			for c, x := range row {
				expected[4*i+c] = int32(x)
			}
		}
		for rule := FlexSingles; rule <= FlexFreeRun; rule++ {
			input := slices.Clone(src)
			q, err := PackFlexSpan4(input, m, k, rule)
			if err != nil {
				t.Fatal(err)
			}
			clear(input)
			flexCheckStreams(t, q, src, rule)
			got := make([]int32, 4*m+2)
			for j := range got {
				got[j] = 11
			}
			w := []uint32{5}
			if q.MulGo4(got[1:4*m+1], b, w) != nil || !slices.Equal(got[1:4*m+1], expected) ||
				w[0] != 5 || got[0] != 11 || got[4*m+1] != 11 {
				t.Fatalf("k=%d rule=%d got=%v want=%v", k, rule, got, expected)
			}
			if k == 125 && testing.AllocsPerRun(10, func() {
				q.MulGo4(got[1:4*m+1], b, nil)
			}) != 0 {
				t.Fatal("unexpected allocation")
			}
		}
	}
}

func TestFlexSpanLimits(t *testing.T) {
	const k = 131071
	src, b := make([]int8, k), make([]int8, 4*k)
	for i := range src {
		src[i] = -128
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = -128, 127, -1, 1
	}
	for rule := FlexSingles; rule <= FlexFreeRun; rule++ {
		q, err := PackFlexSpan4(src, 1, k, rule)
		dst := make([]int32, 4)
		if err != nil || q.MulGo4(dst, b, nil) != nil ||
			!slices.Equal(dst, []int32{16384 * k, -16256 * k, 128 * k, -128 * k}) {
			t.Fatal("extreme product", rule, dst, err)
		}
		if rule == FlexSingles && (q.desc[0] != 65536 || q.cols[65535] != 65535 || q.cols[65536] != 0) {
			t.Fatal("full 17-bit count and 16-bit columns")
		}
		if rule == FlexFreeRun && q.spans[0] != 16384<<16 {
			t.Fatal("maximum span")
		}
	}
	for _, tc := range []struct {
		n, m, k int
		rule    FlexSpanRule
	}{
		{0, 0, 1, 0}, {0, 1, 0, 0}, {0, -1, 1, 0}, {0, 1, -1, 0},
		{3, 1, 2, 0}, {3, 2, 2, 0}, {1, 1, 1, FlexFreeRun + 1},
		{131072, 1, 131072, 0}, {3, math.MaxInt, 2, 0}, {3, 1, math.MaxInt, 0},
	} {
		if _, err := PackFlexSpan4(make([]int8, tc.n), tc.m, tc.k, tc.rule); err != ErrShape {
			t.Fatal("shape", tc)
		}
	}
	q, err := PackFlexSpan4([]int8{1}, 1, 1, FlexFreeRun)
	x, dst := make([]int8, 5), make([]int32, 5)
	if err != nil || (*FlexSpan4)(nil).MulGo4(nil, nil, nil) != ErrShape ||
		new(FlexSpan4).MulGo4(nil, nil, nil) != ErrShape ||
		q.MulGo4(dst[:4], x, nil) != ErrShape || q.MulGo4(dst, x[:4], nil) != ErrShape ||
		q.MulGo4(dst[:4], x[:3], nil) != ErrShape || q.MulGo4(dst[:3], x[:4], nil) != ErrShape {
		t.Fatal("buffer validation")
	}
}
