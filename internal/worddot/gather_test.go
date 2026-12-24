package worddot

import "testing"

func TestGather(t *testing.T) {
	for mask := range 256 {
		var v uint32
		for j := range 4 {
			v |= uint32((mask>>j)&0x11) << (8 * j)
		}
		if int(gather(v)) != mask {
			t.Fatal(mask, v, gather(v))
		}
	}
}

func TestPackedRangeAllBytes(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		u := 1 << (w - 1)
		for size := 1; size <= 17; size++ {
			a := make([]int8, size+1)
			for t := range size {
				a[t+1] = int8(t%(2*u) - u)
			}
			for j := range size {
				save := a[j+1]
				for v := -128; v <= 127; v++ {
					a[j+1] = int8(v)
					l, err := Pack(a[1:], 1, size, w)
					if v < -u || v >= u {
						if err != ErrValue {
							t.Fatal(w, size, j, v, err)
						}
					} else {
						if err != nil {
							t.Fatal(err)
						}
						for h := range size {
							for b := range w {
								out := l.data[h/8*w+b] >> (h % 8) & 1
								if out != byte(a[h+1])>>b&1 {
									t.Fatal(w, size, j, v, h, b, out)
								}
							}
						}
					}
				}
				a[j+1] = save
			}
		}
	}
}
