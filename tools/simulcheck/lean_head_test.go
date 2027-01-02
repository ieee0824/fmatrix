package main

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestLeanSharpPrefix(t *testing.T) {
	for p := 0; p <= leanPrefix; p++ {
		need := new(big.Int).Exp(big.NewInt(243), big.NewInt(int64(p)), nil)
		need.Lsh(need, 1)
		room := new(big.Int).Lsh(big.NewInt(1), uint(8*p))
		if (need.Cmp(room) <= 0) != (p == leanPrefix) {
			t.Fatal("prefix capacity", p)
		}
	}
	rng := rand.New(rand.NewPCG(611019, 19))
	for index := 0; index < 20000; index++ {
		var src [leanPrefix + 5]byte
		for i := range src {
			src[i] = byte(rng.IntN(243))
			if index < 243 {
				src[i] = byte(index)
			}
			if index >= 243 && index < 243+14*243 {
				src[i] = 242
				if i == (index-243)/243 {
					src[i] = byte(index % 243)
				}
			}
		}
		var rank big.Int
		for _, v := range src[:leanPrefix] {
			rank.Mul(&rank, big.NewInt(243))
			rank.Add(&rank, big.NewInt(int64(v)))
		}
		for _, flag := range []bool{false, true} {
			b := src
			leanPut(b[:], flag)
			if (b[13]>>7 != 0) != flag || !slices.Equal(b[leanPrefix:], src[leanPrefix:]) {
				t.Fatal("tag or tail", index)
			}
			logical := b
			logical[13] &= 127
			slices.Reverse(logical[:leanPrefix])
			if new(big.Int).SetBytes(logical[:leanPrefix]).Cmp(&rank) != 0 {
				t.Fatal("rank", index)
			}
			got, f := leanGet(b[:])
			if f != flag || !slices.Equal(got[:], src[:leanPrefix]) {
				t.Fatal("prefix", index)
			}
		}
	}
}

func TestLeanColumnSwap(t *testing.T) {
	for _, z := range [][2]int{{512, 160}, {1024, 20}, {1466, 15}, {2048, 160}, {3072, 10}} {
		k, n := z[0], z[1]
		r := drawTritSource(rectCase{"column-test", 5, k, n, 611041}, 3072)
		p := newLeanColumn(k, n)
		if p == nil {
			t.Fatal(z)
		}
		for j, u := range r.b {
			switch j {
			case 0:
				clear(u)
			case 1:
				for i := range u {
					u[i] = 1
				}
			case 2:
				for i := range u {
					if i/n%10 != 0 {
						u[i] = 0
					}
				}
			}
			src := storePlain(u)
			w := leanBound(src, k, n)
			dst := p.mark(src, w)
			b := leanSource{data: dst}
			if len(dst) != len(src) || p.read(&b) != w {
				t.Fatal("column tag", z, j, w)
			}
			for i, c := range src {
				if b.at(i) != c {
					t.Fatal("patched index", z, j, i)
				}
			}
			for _, d := range []int{1, 7, 38, 130, k * n / 5} {
				out := make([]float32, 5*d)
				for i := 0; i < len(src); i += d {
					a := out[:5*min(d, len(src)-i)]
					b.read(a, i)
					for off, y := range a {
						if y != float32(u[5*i+off]) {
							t.Fatal("patch interval", z, j, i, d, off)
						}
					}
				}
			}
		}
	}
}

func TestLeanPrefixOffsets(t *testing.T) {
	r := drawTritSource(rectCase{"lean", 2, 3072, 85, 611009}, 3072)
	for j, a := range r.b {
		if j == 1 {
			clear(a)
		}
		if j == 2 {
			for i := range a {
				a[i] = 1
			}
		}
		if j == 3 {
			for i := range r.k {
				a[i*r.n+64] = -1
			}
		}
		data := storePlain(a)
		want := 0
		for col := range r.n {
			x := 0
			for i := range r.k {
				if a[i*r.n+col] != 0 {
					x++
				}
			}
			want = max(want, x)
		}
		if got := leanBound(data, r.k, r.n); got != want {
			t.Fatal("bound", got, want)
		}
		b := leanSource{data: data}
		leanPut(b.data, true)
		b.decodeBit()
		for i := 0; i < 18; i++ {
			for end := i + 1; end <= 24; end++ {
				dst := make([]float32, 5*(end-i))
				b.read(dst, i)
				for p, v := range dst {
					if v != float32(a[5*i+p]) || v != tritTable[b.at(i+p/5)][p%5] {
						t.Fatal(i, end, p)
					}
				}
			}
		}
	}
}
