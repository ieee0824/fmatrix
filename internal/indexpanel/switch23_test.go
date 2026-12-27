//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe)

package indexpanel

import (
	"encoding/binary"
	"math/rand"
	"slices"
	"testing"
)

// Independent quadratic segmentation, with no transition states.
func switch23Oracle(bits []byte, fee int) int {
	dp := make([]int, len(bits)+1)
	for end := 1; end <= len(bits); end++ {
		best, t := 1<<29, 0
		for start := end - 1; start >= 0; start-- {
			t += int(bits[start] >> 7)
			n := end - start
			body := min(90*n, 76*n+23*t)
			if t == 0 {
				body = 74 * n
			}
			best = min(best, dp[start]+fee+body)
		}
		dp[end] = best
	}
	return dp[len(bits)]
}

func verifySwitch23(t *testing.T, bits []byte) {
	t.Helper()
	for j, fee := range []int{32, 128, 512} {
		got := slices.Clone(bits)
		switch23Path(got, Switch23Mode(j+1))
		score := 0
		for i, x := range got {
			if x&128 != bits[i] || x&127 > runB || x == 128 {
				t.Fatalf("illegal path %v -> %v", bits, got)
			}
			if i == 0 || got[i-1]&3 != x&3 {
				score += fee
			}
			score += [...]int{74, 90, 76 + 23*int(bits[i]>>7)}[x&3]
		}
		if want := switch23Oracle(bits, fee); score != want {
			t.Fatalf("cost %d want %d for %v -> %v fee=%d", score, want, bits, got, fee)
		}
	}
}

func TestSwitch23Orders(t *testing.T) {
	for n := 0; n <= 13; n++ {
		for mask := 0; mask < 1<<n; mask++ {
			x := make([]byte, n)
			for i := range x {
				x[i] = byte((mask>>i)&1) << 7
			}
			verifySwitch23(t, x)
		}
	}
	rng := rand.New(rand.NewSource(288))
	for trial := range 120 {
		x := make([]byte, 40+trial)
		for i := range x {
			if i > 0 && rng.Intn(16) > 0 {
				x[i] = x[i-1]
			} else {
				x[i] = byte(128 * rng.Intn(2))
			}
		}
		verifySwitch23(t, x)
	}
	for n := 1; n <= 128; n++ {
		for k := 0; k <= n; k++ {
			path := make([]byte, n)
			for i := range k {
				path[i] = 128
			}
			switch23Path(path, Switch23One)
			want := byte(runE)
			if k > 0 {
				want = runB
				if k*16 > 9*n {
					want = runP
				}
			}
			for i, v := range path {
				if v&127 != want || (v >= 128) != (i < k) {
					t.Fatal(n, k, i, v, want)
				}
			}
		}
	}
}

func TestSwitch23Products(t *testing.T) {
	b := make([]int8, 513)
	for i := range b {
		b[i] = int8(i*97 + 128)
	}
	rng := rand.New(rand.NewSource(23))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 127, 513, 1024, 1027, 4093} {
		for kind := range 5 {
			a := make([]int8, 128*m)
			for i := range m {
				start := 128 * i
				x := rng.Intn(128)
				a[start+x], a[start+(x+17)%128] = 1, 1
				if kind == 1 || kind == 2 && i%7 == 0 || kind == 3 && i > m/2 || kind == 4 && (i/160)%3 == 0 {
					a[start+(x+31)%128] = 1
				}
			}
			ref, err := PackRows23(a, m, 128, Rows23Raw)
			if err != nil {
				t.Fatal(err)
			}
			for mode := Switch23One; mode <= Switch23DP512; mode++ {
				p, err := PackSwitch23(a, m, 128, mode)
				if err != nil || p.WorkLen4() != 0 {
					t.Fatal(err)
				}
				if p.Bytes() < m*2 || p.Bytes() > 3*m+4*(m/4) {
					t.Fatal(p.Bytes(), m)
				}
				dst := make([]int32, 4*m+1)
				dst[4*m] = 333
				want := make([]int32, m*4)
				for off := 0; off <= 1; off++ {
					rhs := b[off : off+512]
					if ref.Mul4(want, rhs, nil) != nil || p.Mul4(dst[:4*m], rhs, nil) != nil ||
						!slices.Equal(dst[:4*m], want) || dst[4*m] != 333 {
						t.Fatal("product", kind, m, mode, off)
					}
				}
				if p.Mul4(dst, b[:512], nil) != ErrShape || p.Mul4(dst[:4*m], b, nil) != ErrShape {
					t.Fatal("shape")
				}
				if m == 4093 && testing.AllocsPerRun(5, func() { _ = p.Mul4(dst[:4*m], b[:512], nil) }) != 0 {
					t.Fatal("allocations")
				}
			}
		}
	}
}

func TestSwitch23LargeRuns(t *testing.T) {
	for _, fill := range []byte{runE, 128 | runP, 128 | runB} {
		path := make([]byte, runLimit+1)
		for j := range path {
			path[j] = fill
		}
		n := len(path) * 4
		raw := make([][3]byte, n)
		for j := range raw {
			raw[j] = [3]byte{0, 18, 0}
			if fill != runE {
				raw[j][2] = 125
			}
		}
		p := Switch23Plan{m: n, code: encodeSwitch23(raw, path)}
		word := 4 * 2
		if fill != runE {
			word += 4
		}
		if p.Bytes() != 8+len(path)*word || int(binary.LittleEndian.Uint32(p.code)>>2&runLimit) != runLimit ||
			int(binary.LittleEndian.Uint32(p.code[4+word*runLimit:])>>2&runLimit) != 1 {
			t.Fatal("long header")
		}
		b := make([]int8, 512)
		for j := range b {
			b[j] = 1
		}
		out := make([]int32, 4*n)
		if err := p.Mul4(out, b, nil); err != nil {
			t.Fatal(err)
		}
		for _, y := range out {
			if y != int32(word/4) {
				t.Fatal("bad split product", fill, y)
			}
		}
	}
}

func TestSwitch23Rejects(t *testing.T) {
	a := make([]int8, 128)
	for _, d := range []int{0, 1, 4} {
		for i := range d {
			a[i] = 1
		}
		if _, e := PackSwitch23(a, 1, 128, Switch23One); e != ErrShape {
			t.Fatal(d)
		}
	}
	a[1], a[2], a[3] = -1, 0, 0
	if _, e := PackSwitch23(a, 1, 128, Switch23One); e != ErrShape {
		t.Fatal("signed")
	}
	a[1] = 1
	for _, shape := range [][3]int{{1, 128, 4}, {2, 128, 0}, {0, 128, 0}, {1, 127, 0}, {-1, 128, 0}} {
		if _, e := PackSwitch23(a, shape[0], shape[1], Switch23Mode(shape[2])); e != ErrShape {
			t.Fatal(shape)
		}
	}
	if (*Switch23Plan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}
