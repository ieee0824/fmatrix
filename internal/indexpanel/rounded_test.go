//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRoundedSignWindows(t *testing.T) {
	t.Log("RDM detected", RoundedRDMAvailable())
	for s := 2; s <= 4; s++ {
		var one [16]byte
		var two [256]byte
		c := nestedSigns(s, &one, &two)
		if 2*len(c) != []int{38, 142, 526}[s-2] || cap(c) != len(c) {
			t.Fatal(s, len(c))
		}
		for r := 1; r <= 2; r++ {
			table := signCoefficients(s, r == 2)
			stride := 4
			if r == 2 && s > 2 {
				stride = 8
			}
			covered := make([]bool, 1<<(s*r))
			for mask := range covered {
				pos := int(two[mask])
				if r == 1 {
					pos = int(one[mask])
				}
				if pos+stride > len(c) || covered[pos] {
					t.Fatal("range or duplicate", s, r, mask, pos)
				}
				covered[pos] = true
				for j := 0; j < s*r; j++ {
					want := int16(16384)
					if mask>>(j/s*s+s-1-j%s)&1 != 0 {
						want = -16384
					}
					if c[pos+j] != want || table[mask*stride+j] != want {
						t.Fatal("coefficient", s, r, mask, j)
					}
				}
			}
		}
	}
}

func TestRoundedRounding(t *testing.T) {
	for d := -2805; d <= 2805; d++ {
		for _, sign := range []int{-1, 1} {
			v := d * sign
			target := v / 2
			if v > 0 && v%2 != 0 {
				target++
			}
			for _, a := range []int{-9953, 0, 9953} {
				q := (65536*a + 2*d*sign*16384 + 32768) >> 16
				if q != target+a || q < -32768 || q > 32767 {
					t.Fatal("round", v, a, q)
				}
			}
		}
	}
}

func checkRoundedMarkers(t *testing.T, p *Rounded) {
	t.Helper()
	u := p.mask
	s := u.groups - 1
	m := len(u.words)
	start := 0
	if p.mode >= Twin8 {
		for i := 0; i < m/2; i++ {
			x := uint64(u.words[2*i]) | uint64(u.words[2*i+1])<<32
			if (x>>(62-2*s)&1 != 0) != (i == m/2-1) || x>>(63-2*s)&1 != 0 {
				t.Fatal("pair end", s, i)
			}
		}
		start = m / 2 * 2
	}
	for i := start; i < m; i++ {
		if (u.words[i]>>(31-s)&1 != 0) != (i == m-1) {
			t.Fatal("single end", s, i)
		}
	}
}

func TestRoundedProducts(t *testing.T) {
	for _, n := range []int{28, 32} {
		rng := rand.New(rand.NewPCG(8889, uint64(n)))
		cols := allUnionIndices(t, n)
		// All local indices as both first and second row and one odd tail.
		cols = append(append(append([]byte{}, cols...), cols[:16]...), cols...)
		m := len(cols) / 16
		out, ref := make([]int32, m*4+1)[1:], make([]int32, m*4)
		b := make([]int8, 513)[1:]
		for g := 3; g <= 5; g++ {
			var plans []*Rounded
			for mode := Linear8; mode <= Ring8; mode++ {
				p, err := PackRounded(cols, m, 128, 16, g, mode)
				if err != nil {
					t.Fatal(err)
				}
				entries := 0
				for j := range g {
					entries += 1 << ((n+j)/g - 1)
				}
				signs := [][]int{{0, 0, 0}, {32, 64, 128}, {32, 64, 128}, {128, 1024, 4096}, {38, 142, 526}}[mode][g-3]
				if p.Bytes() != 4*m+n+signs || p.WorkLen4() != 2*entries {
					t.Fatal(n, g, mode, p.Bytes(), p.WorkLen4())
				}
				checkLocalInvalid(t, p, m)
				checkRoundedMarkers(t, p)
				plans = append(plans, p)
			}
			if !slices.Equal(plans[0].mask.words, plans[1].mask.words) || !slices.Equal(plans[2].mask.words, plans[1].mask.words) {
				t.Fatal("single encoding")
			}
			w := make([]uint32, plans[0].WorkLen4()+1)[1:]
			backup := make([]uint32, len(w))
			for trial := range 15 {
				for i := range b {
					b[i] = int8(rng.Uint32())
					switch trial {
					case 0, 1:
						b[i] = []int8{-128, 127}[trial]
					case 2, 3:
						if (i/4 == 4*(n-1)) == (trial == 3) {
							b[i] = -128
						} else {
							b[i] = 127
						}
					case 4, 5, 6, 7:
						if i%4 == trial-4 {
							b[i] = -128
						} else {
							b[i] = 127
						}
					case 8:
						b[i] = int8(i*31 + 1)
					}
				}
				clear(ref)
				for i, x := range cols {
					for c := range 4 {
						ref[i/16*4+c] += int32(b[4*int(x)+c])
					}
				}
				for mode, p := range plans {
					for i := range w {
						w[i] = rng.Uint32()
					}
					if p.Mul4(out, b, w) != nil || !slices.Equal(out, ref) {
						t.Fatal("result", n, g, mode, trial)
					}
					if mode == int(Round8) {
						copy(backup, w)
					} else if mode > int(Round8) && !slices.Equal(backup, w) {
						t.Fatal("right mismatch", n, g, mode, trial)
					}
					if trial == 0 && testing.AllocsPerRun(4, func() {
						if p.Mul4(out, b, w) != nil {
							panic("shape")
						}
					}) != 0 {
						t.Fatal("allocation")
					}
					if trial == 14 {
						clear(out)
						p.scanGo(out, w, 0)
						if !slices.Equal(out, ref) {
							t.Fatal("go", n, g, mode)
						}
					}
				}
			}
		}
	}
}

func TestRoundedTails(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			for _, m := range []int{2, 3, 4, 5, 7, 8, 9, 16, 31, 32, 33, 257} {
				cols := streamTestColumns(n, m)
				for mode := Linear8; mode <= Ring8; mode++ {
					p, err := PackRounded(cols, m, 128, 16, g, mode)
					if err != nil {
						t.Fatal(err)
					}
					checkRoundedMarkers(t, p)
					checkLocalProduct(t, "rounded edge", p, cols, m)
				}
			}
		}
	}
}

func TestRoundedErrors(t *testing.T) {
	if (*Rounded)(nil).Mul4(nil, nil, nil) != ErrShape || (&Rounded{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	cols := streamTestColumns(28, 5)
	for _, bad := range [][3]int{{28, 15, 4}, {27, 16, 4}, {32, 16, 6}, {28, 16, 2}} {
		if _, err := PackRounded(streamTestColumns(bad[0], 5), 5, 128, bad[1], bad[2], Twin8); err != ErrShape {
			t.Fatal(bad)
		}
	}
	if _, err := PackRounded(cols, 5, 128, 16, 5, Ring8+1); err != ErrShape {
		t.Fatal("mode")
	}
}
