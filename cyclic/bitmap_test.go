package cyclic

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestBitmapDetection(t *testing.T) {
	count, valid := 0, 0
	for k := 1; k <= 19; k++ {
		a := make([]int32, k)
		buf := make([]uint32, BitmapLen(k)+1)
		for word := range 1 << k {
			for i := range a {
				a[i] = int32(word >> i & 1)
			}
			for j := range buf {
				buf[j] = 0xffffffff
			}
			x, ok := detectBits(a, k, 1, buf[:len(buf)-1])
			_, want := Detect(a)
			if ok != want || buf[len(buf)-1] != 0xffffffff {
				t.Fatal(k, word, x, ok, want, buf)
			}
			if ok {
				valid++
				for i, v := range a {
					if value(x, i, k) != v {
						t.Fatal(k, word, x, i)
					}
				}
			}
			count++
		}
	}
	t.Log(count, valid)
}

func TestBitmapStrided(t *testing.T) {
	r := rand.New(rand.NewPCG(47719, 1778))
	for trial := range 20000 {
		k, stride := 1+r.IntN(2048), 1+r.IntN(7)
		if trial < 100 {
			k = trial + 1
		}
		x := Pulse{int32(r.Uint32()), int32(r.Uint32()), int32(r.IntN(k + 1)), math.MinInt32, math.MaxInt32}
		raw := make([]int32, k*stride)
		for i := range k {
			raw[i*stride] = value(x, i, k)
		}
		if trial%3 == 1 {
			raw[r.IntN(k)*stride] ^= -1
		}
		if trial%7 == 0 {
			raw[r.IntN(k)*stride] = 3
		}
		if trial%9 == 0 {
			for i := range k {
				raw[i*stride] = int32(r.Uint32N(2))
			}
		}
		buf := make([]uint32, BitmapLen(k))
		for j := range buf {
			buf[j] = r.Uint32()
		}
		y, ok := detectBits(raw, k, stride, buf)
		_, want := detect(raw, k, stride)
		if ok != want {
			t.Fatal(trial, x, y, k, ok, want)
		}
		if ok {
			for i := range k {
				if value(y, i, k) != raw[i*stride] {
					t.Fatal(trial, k, x, y, i)
				}
			}
		}
	}
	if BitmapLen(0) != 0 || BitmapLen(-2) != 0 || BitmapLen(math.MaxInt32) != 67108865 {
		t.Fatal("buffer size")
	}
}

func TestBitmapPacking(t *testing.T) {
	const m, k, n = 13, 4096, 17
	work := make([]uint32, BitmapLen(k)+1)
	src := make([]int32, m*k)
	right := make([]int32, k*n)
	for i := range m {
		x := Pulse{int32(78 * i), int32(-941 * i), int32(169 * i), int32(71 * i), -7}
		for j := range k {
			src[i*k+j] = value(x, j, k)
		}
	}
	for j := range n {
		x := Pulse{int32(187 * j), int32(771 * j), int32(7 + 3*j), int32(105 * j), 40}
		for h := range k {
			right[h*n+j] = value(x, h, k)
		}
	}
	work[len(work)-1] = math.MaxUint32
	left, err := PackLeftWithBitmap(src, m, k, work)
	if err != nil {
		t.Fatal(err)
	}
	r, err := PackRightWithBitmap(right, k, n, work)
	if err != nil || work[len(work)-1] != math.MaxUint32 {
		t.Fatal(err)
	}
	clear(work)
	p, err := Prepare(left, r)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int64, m*n)
	if err = p.Mul(out); err != nil {
		t.Fatal(err)
	}
	for i := range m {
		for j := range n {
			var want int64
			for h := range k {
				want += int64(src[i*k+h]) * int64(right[h*n+j])
			}
			if out[i*n+j] != want {
				t.Fatal(i, j, out[i*n+j], want)
			}
		}
	}
	short := work[:BitmapLen(k)-1]
	if _, err := PackLeftWithBitmap(src, m, k, short); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRightWithBitmap(right, k, n, short); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRightWithBitmap(nil, 0, n, nil); err != ErrShape {
		t.Fatal(err)
	}
	src[0], src[1] = 1, 2
	if _, err := PackLeftWithBitmap(src, m, k, work); err != ErrPulse {
		t.Fatal(err)
	}
}
