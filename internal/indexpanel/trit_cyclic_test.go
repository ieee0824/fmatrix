//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
)

func TestWalkRanks(t *testing.T) {
	var seen [81]bool
	var trits [81][4]int8
	for i := range 81 {
		x, k := [4]int8{}, i
		for j := range 4 {
			x[j] = int8(k%3) - 1
			k /= 3
		}
		v, ok := tritWalkID(&x)
		if !ok || seen[v] {
			t.Fatal(i, v)
		}
		seen[v] = true
		trits[v] = x
	}
	if trits[0] != [4]int8{} {
		t.Fatal("start")
	}
	for i := 1; i < 81; i++ {
		step := 0
		for j, v := range trits[i] {
			d := int(v - trits[i-1][j])
			step += d * d
		}
		if step != 1 {
			t.Fatal(i, "not adjacent")
		}
	}
	// Every possible source/destination entry for each allowed edge gap.
	for _, gap := range []int{1, 2} {
		for u := range 81 {
			for v := range 81 {
				d := 81*gap + v - u
				if d < 1 || int(byte(d)) != d || d > 242 {
					t.Fatal(gap, u, v)
				}
			}
		}
	}
}

func TestWalkMul(t *testing.T) {
	rng := rand.New(rand.NewPCG(1093, 781))
	for _, m := range []int{1, 2, 3, 16, 31, 509, 4096} {
		a, b := make([]int8, 128*m), make([]int8, 513)
		for i := range a {
			a[i] = int8(rng.IntN(3)) - 1
			switch (i / 128) % 23 {
			case 0:
				a[i] = 1
			case 1:
				a[i] = -1
			case 2:
				a[i] = 0
			}
		}
		for _, g := range []int{3, 6, 32} {
			p, e := PackTritWalk(a, m, 128, g)
			if e != nil || p.Bytes() != 32*m || p.BackingBytes() != 32*m || p.WorkLen4() != 162*g {
				t.Fatal(m, g, e)
			}
			dst := make([]int32, 4*m+2)
			w := make([]uint32, p.WorkLen4()+1)
			for rep := range 3 {
				start := rep & 1
				for i := range b {
					b[i] = int8(rng.Uint32())
					if rep == 0 {
						b[i] = -128
					}
					if rep == 1 {
						b[i] = 127
					}
				}
				for i := range dst {
					dst[i] = -100000
				}
				w[len(w)-1] = 1103
				y := dst[start : start+4*m]
				if e := p.Mul4(y, b[start:start+512], w); e != nil {
					t.Fatal(e)
				}
				if dst[len(y)+start] != -100000 || start > 0 && dst[0] != -100000 || w[len(w)-1] != 1103 {
					t.Fatal("overrun")
				}
				for i, x := range y {
					var s int32
					for j := range 128 {
						s += int32(a[128*(i/4)+j]) * int32(b[start+4*j+i%4])
					}
					if x != s {
						t.Fatal(m, g, rep, i, s, x)
					}
				}
				if m == 16 && testing.AllocsPerRun(5, func() {
					if p.Mul4(y, b[:512], w) != nil {
						panic("work")
					}
				}) != 0 {
					t.Fatal("alloc")
				}
			}
			if p.Mul4(dst[:4*m], b[:512], w[:p.WorkLen4()-1]) != ErrShape {
				t.Fatal("short table")
			}
		}
	}
}

func TestWalkReject(t *testing.T) {
	a := make([]int8, 128)
	for _, g := range []int{-1, 0, 1, 2, 4, 7, 31, 33} {
		if _, e := PackTritWalk(a, 1, 128, g); e != ErrShape {
			t.Fatal(g)
		}
	}
	for i := range 128 {
		for _, bad := range []int8{-128, -2, 2, 127} {
			a[i] = bad
			if _, e := PackTritWalk(a, 1, 128, 3); e != ErrShape {
				t.Fatal(i, bad)
			}
		}
		a[i] = 0
	}
}

func TestWalkDigest(t *testing.T) {
	if os.Getenv("FMATRIX_WALK_AUDIT") != "1" {
		t.Skip("requires book frames")
	}
	f, e := os.Open("../../results/row-order/book/cases.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	cases, e := csv.NewReader(f).ReadAll()
	if e != nil || len(cases) != 27 {
		t.Fatal("cases", e)
	}
	for _, entry := range []struct {
		groups int
		digest string
	}{
		{3, "98e014eba370501fbad545abdd066bd6d3f3536fe181f6566b983d7e7b7ceb8f"},
		{6, "8ba0d3a8ba5326d5391b0dbb498ae12cd24709719c8a77bccf3983b5813ac909"},
		{32, "6e29b57276cc3c8bb78d52673bb367a925b3e26a8c72d79bf0977fa9317f671e"},
	} {
		h := sha256.New()
		for _, r := range cases[1:] {
			buf, e := os.ReadFile("../../build/row-groups-inputs/" + r[0] + ".pmm1")
			if e != nil || fmt.Sprintf("%x", sha256.Sum256(buf)) != r[13] {
				t.Fatal(r[0], e)
			}
			m, e := strconv.Atoi(r[2])
			if e != nil {
				t.Fatal(e)
			}
			a, b := make([]int8, m*128), make([]int8, 512)
			for i := range a {
				a[i] = int8(buf[64+i])
			}
			for i := range b {
				b[i] = int8(buf[64+len(a)+i])
			}
			p, e := PackTritWalk(a, m, 128, entry.groups)
			if e != nil {
				t.Fatal(e)
			}
			_, _ = h.Write(p.data)
			d := make([]int32, 4*m)
			if e = p.Mul4(d, b, make([]uint32, p.WorkLen4())); e != nil {
				t.Fatal(e)
			}
			for i, x := range d {
				if x != int32(binary.LittleEndian.Uint32(buf[576+len(a)+4*i:])) {
					t.Fatal(r[0], entry.groups, i, x)
				}
			}
		}
		if got := fmt.Sprintf("%x", h.Sum(nil)); got != entry.digest {
			t.Fatal(entry.groups, got)
		}
	}
}
