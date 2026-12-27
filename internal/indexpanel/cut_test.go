//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func expectCut(t *testing.T, p *CutPlan, a []int8) {
	t.Helper()
	expectColumnProduct(t, p, p.m, p.k, p.data, a)
}

func expectColumnProduct(t *testing.T, p Product, m, k int, data []byte, a []int8) {
	t.Helper()
	original := slices.Clone(data)
	dst := make([]int32, m*4+2)
	w := make([]uint32, p.WorkLen4()+2)
	b := make([]int8, 4*k+2)
	w[0], w[len(w)-1] = 41, 73
	dst[0], dst[len(dst)-1] = 18, 37
	for pass := 0; pass < 5; pass++ {
		for j := 1; j < len(b)-1; j++ {
			switch pass {
			case 0:
				b[j] = int8(73*j + 5)
			case 1:
				b[j] = -128
			case 2:
				b[j] = 127
			case 3:
				b[j] = int8(1 << (j & 3))
			default:
				b[j] = int8(128 - j%2)
			}
		}
		for i := 1; i < len(w)-1; i++ {
			w[i] = 0x0123badf
		}
		for i := 1; i < len(dst)-1; i++ {
			dst[i] = 0x23456789
		}
		run := func() {
			if e := p.Mul4(dst[1:len(dst)-1], b[1:len(b)-1], w[1:len(w)-1]); e != nil {
				t.Fatal(e)
			}
		}
		run()
		if pass == 0 && m < 5000 && testing.AllocsPerRun(2, run) != 0 {
			t.Fatal("allocation")
		}
		if !slices.Equal(original, data) || dst[0] != 18 || dst[len(dst)-1] != 37 || w[0] != 41 || w[len(w)-1] != 73 {
			t.Fatal("guard or data")
		}
		for i := range m {
			var sum [4]int32
			for j, x := range a[k*i : k*(i+1)] {
				if x != 0 {
					for c := range 4 {
						sum[c] += int32(b[1+4*j+c])
					}
				}
			}
			if got := *(*[4]int32)(dst[1+4*i:]); got != sum {
				t.Fatal("wrong product", data[:min(1,len(data))], m, k, i, "pass", pass, got, sum)
			}
		}
	}
	if p.Mul4(dst, b[1:len(b)-1], w) != ErrShape || p.Mul4(dst[1:len(dst)-1], nil, w) != ErrShape ||
		p.WorkLen4() > 0 && p.Mul4(dst[1:len(dst)-1], b[1:len(b)-1], w[:p.WorkLen4()-1]) != ErrShape {
		t.Fatal("guard")
	}
}

func checkCutPack(t *testing.T, a []int8, k int, opts CutOptions) *CutPlan {
	t.Helper()
	m := len(a) / k
	p, e := PackCut(a, m, k, opts)
	if e != nil {
		t.Fatal(e)
	}
	if p.Width() == 0 {
		if p.fallback == nil || p.Bytes() != 1+p.fallback.Bytes() {
			t.Fatal("fallback")
		}
	} else {
		header := 1 + 2*k
		if opts.Mode == CutUnion {
			header = 385
		}
		if opts.Mode == CutBlocks {
			header = 17
		}
		if p.Bytes() != header+m*opts.Width || p.WorkLen4() != 516 {
			t.Fatal("size")
		}
	}
	expectCut(t, p, a)
	return p
}

func TestCutPathAndMST(t *testing.T) {
	rng := rand.New(rand.NewPCG(442, 131))
	for _, k := range []int{1, 2, 4, 7, 16, 63, 64, 65, 127, 128} {
		for _, m := range []int{1, 31, 64, 65, 257} {
			for _, width := range []int{2, 3} {
				a := make([]int8, m*k)
				for i := range m {
					x := int8(rng.IntN(2))
					var changes [128]bool
					for range rng.IntN(width + 1) {
						changes[rng.IntN(k)] = true
					}
					for j := range k {
						if changes[j] {
							x ^= 1
						}
						a[i*k+j] = x
					}
				}
				if p := checkCutPack(t, a, k, CutOptions{Mode: CutPath, Width: width}); p.Width() != width {
					t.Fatal("given path")
				}
				// The consecutive cut family is destroyed by raw column flips.
				for j := range k {
					if rng.IntN(2) != 0 {
						for i := range m {
							a[i*k+j] ^= 1
						}
					}
				}
				for _, mode := range []CutMode{CutPlain, CutMean, CutBound, CutRescue} {
					checkCutPack(t, a, k, CutOptions{Mode: mode, Width: width, GoOnly: mode == CutMean})
				}
			}
		}
	}
}

func TestCutRadius(t *testing.T) {
	rng := rand.New(rand.NewPCG(1431, 773))
	for k := 1; k <= 10; k++ {
		for j := 0; j < 100; j++ {
			width := 1 + j%3
			rows := make([]cutMask, 1+rng.IntN(18))
			for i := range rows {
				rows[i].lo = uint64(rng.IntN(1 << k))
			}
			possible := false
			for mask := 0; mask < 1<<k; mask++ {
				valid := true
				for _, r := range rows {
					if bits.OnesCount64(r.lo^uint64(mask)) > width {
						valid = false
						break
					}
				}
				if valid {
					possible = true
					break
				}
			}
			c, ok := cutRadius(rows, width)
			if possible != ok {
				t.Fatal(k, width, rows, c)
			}
			if ok {
				for _, r := range rows {
					if r.xor(c).count() > width {
						t.Fatal("bad centre")
					}
				}
			}
		}
	}
	rows := []cutMask{{}, {0, 1<<62 | 1<<61 | 1}, {3, 1 << 62}}
	z, ok := cutRadius(rows, 2)
	if !ok || z.hi&(1<<62) == 0 {
		t.Fatal(z)
	}
}

func TestCutStarRescue(t *testing.T) {
	// Centre 3, six nearby leaves, six additional leaves. The 42 distinct
	// small supports are repeated to force a path MST on the first seven.
	const k = 13
	var a []int8
	put := func(mask int, n int) {
		for range n {
			for j := range k {
				a = append(a, int8(mask>>j&1))
			}
		}
	}
	for z := 0; z < 128; z++ {
		if z&8 == 0 && bits.OnesCount(uint(z)) <= 3 {
			put(z, 1)
		}
	}
	for i := 1; i <= 3; i++ {
		put((1<<i)-1, 7)
		put(((1<<i)-1)<<(7-i), 7)
	}
	put(0, 42)
	for i := 7; i < 13; i++ {
		put(1<<i, 1)
	}
	if len(a) != 132*k {
		t.Fatal("rows")
	}
	p := checkCutPack(t, a, k, CutOptions{Mode: CutBound, Width: 3})
	q := checkCutPack(t, a, k, CutOptions{Mode: CutRescue, Width: 3})
	if p.Route() != 0 || q.Route() != cutStarred {
		t.Fatal(p.Route(), q.Route())
	}
	// Zero and all differences on four other coordinates form a full
	// four-dimensional cube of edge words, outside every radius 3 ball.
	a = nil
	for mask := range 16 {
		put(mask, 1)
	}
	if checkCutPack(t, a, k, CutOptions{Mode: CutRescue, Width: 3}).Width() != 0 {
		t.Fatal("cube")
	}
}

func TestCutBlocks(t *testing.T) {
	rng := rand.New(rand.NewPCG(133, 111))
	ordinary := make([]int8, 128)
	for j := range ordinary {
		ordinary[j] = int8(rng.IntN(2))
	}
	m := 2049
	a := make([]int8, m*128)
	var starts []int
	for j := 0; j < 128; j += cutStep(j) {
		starts = append(starts, j)
	}
	for i := range m {
		row := a[128*i : 128*(i+1)]
		copy(row, ordinary)
		n := i % 4
		if i == 0 {
			n = 3
		}
		for range n {
			j := starts[rng.IntN(len(starts))]
			mask := 1 + rng.IntN((1<<cutStep(j))-1)
			for q := range cutStep(j) {
				row[j+q] ^= int8(mask >> q & 1)
			}
		}
		if i%2 == 0 {
			for j := range row {
				row[j] ^= 1
			}
		}
	}
	for _, goOnly := range []bool{false, true} {
		p := checkCutPack(t, a, 128, CutOptions{Mode: CutBlocks, Width: 3, GoOnly: goOnly})
		if p.Route() != cutPartition {
			t.Fatal("lost block family")
		}
	}
	a = make([]int8, 256)
	for i := 128; i < 192; i++ {
		a[i] = 1
	}
	if checkCutPack(t, a, 128, CutOptions{Mode: CutBlocks, Width: 3}).Width() != 0 {
		t.Fatal("false block fit")
	}
}

func TestCutUnion(t *testing.T) {
	rng := rand.New(rand.NewPCG(123, 454))
	for _, style := range []string{"path", "star", "binary", "deep", "random"} {
		tr := cutPath(128)
		for i := 1; i < 128; i++ {
			switch style {
			case "star":
				tr.parent[i] = 0
			case "binary":
				tr.parent[i] = byte((i - 1) / 2)
			case "deep":
				if i >= 96 {
					tr.parent[i] = 92
				}
			case "random":
				tr.parent[i] = byte(rng.IntN(i))
			}
			if rng.IntN(2) == 1 || style == "path" && i >= 64 {
				tr.col[i] |= 128
			}
		}
		a := make([]int8, 128*2048)
		for i := 0; i < 2048; i++ {
			row := a[128*i : 128*(i+1)]
			x := int8(i & 1)
			var changed [128]int8
			n := (i / 2) % 4
			for range n {
				changed[rng.IntN(128)] ^= 1
			}
			for j := range row {
				raw := x ^ changed[j]
				if j > 0 && i%16 < 8 {
					parent := tr.parent[j]
					raw = row[parent] ^ int8(tr.col[parent]>>7) ^ changed[j]
				}
				row[j] = raw ^ int8(tr.col[j]>>7)
			}
		}
		data := tr.unionData(a, 2048)
		if data == nil {
			t.Fatal(style)
		}
		p := &CutPlan{m: 2048, k: 128, data: data}
		expectCut(t, p, a)
		p.data[0] |= cutGo
		expectCut(t, p, a)
	}
	for i := range 256 {
		if i > 0 && cutTag(byte(i)) <= cutTag(byte(i-1)) {
			t.Fatal("tag order")
		}
		raw := quad{-8192, 8191, 127, -128}.lanes()
		if cutUntag(raw&^cutTagMask|cutTag(byte(i))) != raw {
			t.Fatal("tag", i)
		}
	}
}

func TestCutInputs(t *testing.T) {
	for _, opt := range []CutOptions{{Width: 0}, {Width: 4}, {Mode: CutMode(19), Width: 3}, {Mode: CutUnion, Width: 3}, {Mode: CutBlocks, Width: 2}} {
		if _, e := PackCut([]int8{1}, 1, 1, opt); e != ErrShape {
			t.Fatal(opt)
		}
	}
	for _, a := range [][]int8{nil, {1}, {-1, 0}, {0, 2}} {
		if _, e := PackCut(a, 1, 2, CutOptions{Width: 3}); e != ErrShape {
			t.Fatal(a)
		}
	}
	if (*CutPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestCutPackedLUT(t *testing.T) {
	rng := rand.New(rand.NewPCG(854, 5))
	for _, k := range []int{1, 2, 4, 7, 8, 9, 16, 31, 33, 67, 127, 128} {
		for _, m := range []int{1, 2, 9, 59, 256} {
			a := make([]int8, k*m)
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			for _, width := range []int{4, 8} {
				lut, e := PackBinaryLUT(a, m, k, width)
				if e != nil || lut.Bytes() != m*((k+7)/8) {
					t.Fatal(k, m, width, e)
				}
				p := &CutPlan{m: m, k: k, data: []byte{0}, fallback: lut}
				expectCut(t, p, a)
			}
			if k == 128 {
				checkCutPack(t, a, k, CutOptions{Mode: CutUnion, Width: 3})
				checkCutPack(t, a, k, CutOptions{Mode: CutBlocks, Width: 3})
			}
		}
	}
	if _, e := PackBinaryLUT([]int8{1}, 1, 1, 5); e != ErrShape {
		t.Fatal("width")
	}
}
