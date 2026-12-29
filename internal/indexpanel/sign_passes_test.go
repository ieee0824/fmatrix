package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

// Decode as independent sign vectors, using explicit scalar bit
// positions rather than the reader's uint64 shifts or table builder.
func decodePasses(t *testing.T, p *SignPasses, a []int8) {
	t.Helper()
	bytesPer := 8
	if p.mode >= 2 {
		bytesPer = 12
	}
	for pass := range 2 {
		cursor := 32
		for i := range p.m {
			location := (2*i + pass) * bytesPer
			if p.mode%2 == 1 {
				location = (p.m*pass + i) * bytesPer
			}
			src := p.data[location : location+bytesPer]
			var ranks [12]int
			if p.mode >= 2 {
				for j, x := range src {
					g := 2 * j
					if g >= 12 {
						g = 23 - g
					}
					if x == 0 || x > 191 {
						t.Fatal("delta out of bounds")
					}
					if j >= 1 && j <= 6 {
						cursor += int(x)
					} else {
						cursor -= int(x)
					}
					start := 256 * (g / 6)
					for h := 0; h < g%6; h++ {
						if h < 4 {
							start += 32
						} else {
							start += 64
						}
					}
					ranks[g] = cursor - start
				}
			}
			col := 0
			for g, q := range ranks {
				w := 5
				if g%6 >= 4 {
					w = 6
				}
				if p.mode < 2 {
					for j := range w {
						at := col + j
						q |= int(src[at/8]>>uint(at%8)&1) << uint(j)
					}
				}
				if q < 0 || q >= 1<<w {
					t.Fatalf("cursor outside group %d: %d", g, q)
				}
				gray := q ^ (q >> 1)
				for j := range w {
					index := i*128 + pass*64 + col + j
					if v := int8((gray>>j&1)*2 - 1); v != a[index] {
						t.Fatalf("mode=%d row=%d col=%d", p.mode, i, index%128)
					}
				}
				col += w
			}
			if col != 64 {
				t.Fatal(col)
			}
		}
	}
}

func TestSignPassesProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(20261229, 34))
	for _, m := range []int{1, 2, 3, 17, 65, 129, 257, 1024, 4096} {
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = 1
			// Constant -1, constant +1, every single sign flip, then random.
			row := j / 128
			switch {
			case row == 0:
				a[j] = -1
			case row < 130:
				if j%128 == row-2 {
					a[j] = -1
				}
			case r.Uint32()&1 != 0:
				a[j] = -1
			}
		}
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
		want := reference(a, b, m, 128)
		var previous []byte
		for mode := range 4 {
			p, e := PackSignPasses(a, m, 128, mode)
			if e != nil {
				t.Fatal(e)
			}
			w := 8 + 4*(mode/2)
			if p.Bytes() != m*2*w || cap(p.data) != p.Bytes() || p.WorkLen4() != 1024 {
				t.Fatal("unexpected cost")
			}
			decodePasses(t, p, a)
			if mode%2 != 0 {
				for pass := range 2 {
					for i := range m {
						x, y := (pass*m+i)*w, (i*2+pass)*w
						if !bytes.Equal(p.data[x:x+w], previous[y:y+w]) {
							t.Fatal("layout changed contents")
						}
					}
				}
			}
			previous = p.data
			check(t, p, b, want)
			dst, work := make([]int32, 4*m), make([]uint32, p.WorkLen4())
			before := slices.Clone(p.data)
			if testing.AllocsPerRun(3, func() {
				if p.Mul4(dst, b, work) != nil {
					panic("unexpected failure")
				}
			}) != 0 {
				t.Fatal("allocation")
			}
			if !slices.Equal(dst, want) || !bytes.Equal(before, p.data) {
				t.Fatal("changed on reuse")
			}
		}
	}
}

func TestSignPassesInputs(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = 1
	}
	for mode := range 4 {
		for _, v := range []int8{0, -2, 2, 127, -128} {
			for i := range a {
				a[i] = v
				if _, e := PackSignPasses(a, 1, 128, mode); e != ErrShape {
					t.Fatal(i, v, mode)
				}
				a[i] = 1
			}
		}
	}
	for _, s := range [][3]int{{0, 128, 1}, {4097, 128, 1}, {1, 127, 1}, {2, 128, 2}, {1, 128, 4}, {1, 128, -1}} {
		if _, e := PackSignPasses(a, s[0], s[1], s[2]); e != ErrShape {
			t.Fatal(s)
		}
	}
	if (*SignPasses)(nil).Mul4(nil, nil, nil) == nil {
		t.Fatal("nil")
	}
}
