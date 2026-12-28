package tritcarry

import (
	"slices"
	"testing"
)

func TestByteCarries(t *testing.T) {
	for x := -121; x <= 121; x++ {
		q := encode(x)
		y := int(q)*243 + 256*x
		if y < -121 || y > 121 {
			t.Fatal(x, q, y)
		}
		for b := -128; b <= 127; b++ {
			got := 0
			p := q
			for range 5 {
				next := p * 3
				d := (int(next) - 3*int(p)) * b
				if d%256 != 0 {
					t.Fatal("carry")
				}
				got = 3*got + d/256
				p = next
			}
			if got != x*b {
				t.Fatal(x, b, got)
			}
		}
	}
}

func TestProducts(t *testing.T) {
	for _, k := range []int{128, 256, 384, 1024, MaxInner} {
		for _, m := range []int{1, 9, 10, 11, 19, 20, 21, 27, 30, 51} {
			if k == MaxInner && m != 21 {
				continue
			}
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8((i+19*i/37+2*(i/k))%3 - 1)
				if k == MaxInner {
					a[i] = -1
				}
			}
			p, err := Pack(a, m, k)
			if err != nil || p.Bytes() != m/10*2*k+m%10*k/4 || p.BackingBytes() != p.Bytes() {
				t.Fatal(m, k, err)
			}
			enc := make([]int8, len(p.data))
			if !packGo(enc, a, m/10*10, k) || !slices.Equal(enc, p.data) {
				t.Fatal("encode", m, k)
			}
			for _, n := range []int{1, 2, 4} {
				work := map[int]int{1: 0, 2: p.WorkLen2(), 4: p.WorkLen4()}[n]
				w := make([]int8, work)
				b := make([]int8, k*n)
				for i := range b {
					b[i] = int8(i*13 - 128)
					if k == MaxInner {
						b[i] = -128
						if i%n > 0 {
							b[i] = 127
						}
					}
				}
				got := make([]int32, m*n)
				want := make([]int32, len(got))
				for i := range m {
					for z, x := range a[i*k : i*k+k] {
						for j := range n {
							want[i*n+j] += int32(x) * int32(b[z*n+j])
						}
					}
				}
				run := func() {
					var e error
					switch n {
					case 1:
						e = p.Mul1(got, b)
					case 2:
						e = p.Mul2(got, b, w)
					case 4:
						e = p.Mul4(got, b, w)
					}
					if e != nil {
						panic(e)
					}
				}
				run()
				if !slices.Equal(want, got) {
					t.Fatal("product", m, k, n)
				}
				if m == 19 && k == 256 && testing.AllocsPerRun(3, run) != 0 {
					t.Fatal("product allocated", n)
				}
				if work > 0 && p.mul(got, b, w[1:], n) != ErrShape {
					t.Fatal("workspace")
				}
			}
		}
	}
}
func TestInvalid(t *testing.T) {
	if _, err := Pack(nil, 1, 128); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := Pack(make([]int8, 65536), 1, 65536); err != ErrShape {
		t.Fatal(err)
	}
	a := make([]int8, 11*128)
	for i := range a {
		a[i] = -128
		if p, e := Pack(a, 11, 128); e != ErrTrit || p != nil {
			t.Fatal(i, p, e)
		}
		a[i] = 0
	}
}
