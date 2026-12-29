//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkAffineProduct(t *testing.T, a []int8, k, start int, expected bool) {
	t.Helper()
	m := len(a) / k
	g := rand.New(rand.NewPCG(uint64(k), uint64(m)))
	orig := slices.Clone(a)
	for _, move := range []bool{false, true} {
		var first *AffinePlan
		for mode := range 4 {
			p, e := PackAffine(a, m, k, start, move, mode&1 != 0, mode&2 != 0)
			if e != nil || p.Transformed() != expected {
				t.Fatalf("fit k=%d m=%d mode=%d expected=%v err=%v", k, m, mode, expected, e)
			}
			if expected && (p.Bytes() != len(p.data) || p.WorkLen4() != 1024) {
				t.Fatal("space")
			}
			if first != nil && (!slices.Equal(first.data, p.data) || !expected && !slices.Equal(first.ordinary.data, p.ordinary.data)) {
				t.Fatal("payload")
			}
			first = p
			payload := slices.Clone(p.data)
			for pass := range 4 {
				b := make([]int8, 4*k+pass)[pass:]
				for i := range b {
					switch pass {
					case 0:
						b[i] = -128
					case 1:
						b[i] = 127
					default:
						b[i] = int8(g.Uint32())
					}
				}
				check(t, p, b, reference(a, b, m, k))
			}
			if !slices.Equal(p.data, payload) || !slices.Equal(orig, a) {
				t.Fatal("input changed")
			}
		}
	}
}

// Make the two right-side prototypes numbered 0 and 1 disjoint.
// Pair every first-side prototype with both of them to force the
// exact intersection, then retain every other second-side prototype.
func affineWorkload(g *rand.Rand, start, h, flips, shape int) []int8 {
	var axes [2][256]peelMask
	for side := range 2 {
		n := 256 - side*h
		for j := range 64 {
			label, offset := 1+g.IntN(255), g.IntN(2)
			if j < 8 {
				label, offset = 1<<j, 0
			}
			if j >= 8 {
				switch shape {
				case 0:
					offset = 0
				case 1:
					if side == 0 {
						offset = 1
					}
				case 2:
					if side == 0 {
						label, offset = 0, 1
					}
				case 3:
					offset = bits.OnesCount(uint(label&175)) & 1
				}
			}
			if side == 1 && label&1 == 0 {
				offset = 0
			}
			col := (start + 64*side + j) % 128
			for u := range n {
				if bits.OnesCount(uint(label&u))&1 != offset {
					axes[side][u].set(col)
				}
			}
			// Keep the eight leading labels exact in this fixture.
			if j >= 8 {
				for _, i := range g.Perm(n - 2)[:flips] {
					axes[side][2+i][col>>5] ^= 1 << (col & 31)
				}
			}
		}
	}
	a := make([]int8, 0, 128*1021)
	add := func(x, y int) {
		z := pairXor(axes[0][x], axes[1][y])
		for j := range 128 {
			a = append(a, int8(z.bit(j)))
		}
	}
	for x := range 256 {
		add(x, 0)
		add(x, 1)
	}
	for y := 2; y < 256-h; y++ {
		add(0, y)
	}
	for len(a) < 128*1021 {
		add(g.IntN(256), g.IntN(256-h))
	}
	return a
}

func TestAffineProducts(t *testing.T) {
	g := rand.New(rand.NewPCG(68, 2))
	for _, start := range []int{0, 16, 31, 93, 127} {
		for shape := range 5 {
			for _, c := range [][2]int{{0, 0}, {0, 7}, {15, 7}, {63, 4}, {127, 0}} {
				a := affineWorkload(g, start, c[0], c[1], shape)
				checkAffineProduct(t, a, 128, start, true)
			}
		}
	}
	for k := 8; k <= 128; k += 8 {
		a := make([]int8, k*733)
		for i := range a {
			a[i] = int8(g.Uint32() & 1)
		}
		checkAffineProduct(t, a, k, k-1, false)
		a[0] = 2
		for _, start := range []int{-1, 0, k} {
			if _, err := PackAffine(a, 733, k, start, true, true, false); err != ErrShape {
				t.Fatal("shape", start, k)
			}
		}
	}
}

func TestAffineOverlappingConstants(t *testing.T) {
	// Both affine offsets include column 16. In each actual row
	// at most one of the two words sets that column. ORing the
	// constants before applying both linear parts would lose one.
	var a []int8
	add := func(x, y int) {
		l := x | ((1 ^ (x & 1)) << 16)
		r := y<<8 | ((1 ^ (bits.OnesCount(uint(y&3)) & 1)) << 16)
		if l&r != 0 {
			t.Fatal("overlap")
		}
		for j := range 24 {
			a = append(a, int8(((l|r)>>j)&1))
		}
	}
	for x := range 256 {
		add(x, 1)
		add(x, 254)
	}
	for y := range 256 {
		if y != 1 && y != 254 {
			add(1, y)
		}
	}
	if len(a) != 766*24 {
		t.Fatal(len(a))
	}
	checkAffineProduct(t, a, 24, 0, true)
}
