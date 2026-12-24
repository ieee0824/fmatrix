package blockdot

import (
	"math/rand/v2"
	"testing"
)

func TestPacking(t *testing.T) {
	r := rand.New(rand.NewPCG(4394, 194))
	for _, k := range []int{1, 2, 7, 8, 15, 63, 64, 65, 125, 128, 257} {
		const m = 9
		src := make([]int8, m*k)
		for i := range m {
			for j := range k {
				v := int8(-128 + ((i+j/64)*71)%241)
				if (i+j/64)%3 != 0 {
					v += int8(r.IntN(16))
				}
				src[i*k+j] = v
			}
		}
		for _, mode := range []Layout{Separate, Inline, Padded, Bytes} {
			for off := 0; off < 32; off += 4 {
				a, err := Pack(src, m, k, mode, off)
				if err != nil {
					t.Fatal(k, mode, off, err)
				}
				meta := off
				if mode == Separate {
					meta = 0
				} else if mode == Bytes {
					meta = -1
				}
				sz := 36
				if mode == Padded || mode == Bytes {
					sz = 64
				}
				if a.Offset() != off || a.MetaOffset() != meta || a.Blocks() != m*((k+63)/64) ||
					a.Bytes() != sz*a.Blocks()+60 {
					t.Fatal(k, mode, off, a.Offset(), a.MetaOffset(), a.Bytes())
				}
				count := 0
				for i := range m {
					for b := range a.blocks {
						idx := i*a.blocks + b
						row := src[i*k+b*64 : i*k+min(k, (b+1)*64)]
						var tag uint32
						if mode != Bytes {
							tag = a.data[a.meta+idx*a.dm]
							for _, v := range row {
								if v != row[0] {
									count++
									break
								}
							}
						}
						for h, want := range row {
							start := a.x + idx*a.dx
							var got int
							if mode == Bytes {
								v := a.data[start+h/4] >> uint(8*((h&1)*2+(h%4)/2))
								got = int(int8(v))
							} else {
								v := a.data[start+h/8] >> uint(4*((h&1)*4+(h%8)/2))
								got = int(int16(tag)) + int(v&15)
							}
							if got != int(want) {
								t.Fatal(k, mode, off, i, b, h, got, want)
							}
						}
					}
				}
				if a.Nonflat() != count {
					t.Fatal(k, a.Nonflat(), count)
				}
			}
		}
	}
}

func TestPackRejects(t *testing.T) {
	for _, x := range [][]int8{{-128, 127}, {-8, 8}, {-128, -112}} {
		if _, err := Pack(x, 1, 2, Separate, 0); err != ErrSpan {
			t.Fatal(x, err)
		}
		if _, err := Pack(x, 1, 2, Bytes, 0); err != nil {
			t.Fatal(err)
		}
	}
	v := []int8{0, 5}
	for _, bad := range []struct{ m, k, layout, offset int }{
		{0, 2, 0, 0}, {1, 0, 0, 0}, {1, 3, 0, 0}, {3, 1, 1, 0},
		{1, 2, 0, -4}, {1, 2, 1, 3}, {1, 2, 0, 32}, {1, 2, 4, 0},
	} {
		if _, err := Pack(v, bad.m, bad.k, Layout(bad.layout), bad.offset); err != ErrShape {
			t.Fatal(bad, err)
		}
	}
	if _, err := Pack(make([]int8, 131072), 1, 131072, Separate, 0); err != ErrShape {
		t.Fatal(err)
	}
}
