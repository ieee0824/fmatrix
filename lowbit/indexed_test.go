package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func checkIndex(t *testing.T, l *Left, p *IndexedLeft) {
	t.Helper()
	bits, esc := p.Encoding()
	if p.layout.m != l.m || p.layout.k != l.k || p.layout.width != l.width {
		t.Fatal("metadata")
	}
	if bits == 8 {
		if esc != 0 || p.Bytes() != l.Bytes() || p.WorkBytes() != 0 || !slices.Equal(l.data, p.layout.data) {
			t.Fatal("direct")
		}
		return
	}
	if p.layout.data != nil {
		t.Fatal("uncompressed stream retained")
	}
	size := len(l.data)/8*bits + (1 << bits) + 4*l.m
	if esc > 0 {
		size += esc + literalGuard - p.LocalTable()
	}
	if p.Bytes() != int64(size) {
		t.Fatal("size", p.Bytes(), size)
	}
	if p.WorkBytes() < l.pitch*l.width || p.WorkBytes() > len(l.data) || (p.WorkBytes() != len(l.data) && p.WorkBytes()%128 != 0) {
		t.Fatal("work")
	}
	for _, block := range []int{p.WorkBytes(), len(l.data)} {
		d := p.cursor()
		fast := p.cursor()
		out := make([]int8, len(l.data))
		got := make([]int8, len(out))
		for i := 0; i < len(out); i += block {
			end := min(i+block, len(out))
			d.decodeGo(out[i:end])
			fast.decode(got[i:end])
			if !slices.Equal(out[i:end], got[i:end]) || len(fast.literal) != len(d.literal) || len(fast.code) != len(d.code) {
				t.Fatal("decoded data", bits, esc, block, i)
			}
		}
		if !slices.Equal(out, l.data) || len(d.code) != 0 || len(d.literal) != len(p.literal)-esc {
			t.Fatal("stream", bits, esc)
		}
	}
}

func TestIndexedProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(52, 321))
	draw := func(n, w int) []int8 {
		x := make([]int8, n)
		for i := range x {
			if rng.IntN(4) != 0 {
				x[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
			}
		}
		return x
	}
	for _, w := range []int{1, 2, 4, 8} {
		for _, k := range []int{1, 15, 16, 17, 31, 48, 65, 127, 128, 192, 255, 256, 321, 512, 1281} {
			m := rng.IntN(39) + 1
			l, _ := PackLeft(draw(m*k, w), m, k, w)
			for bits := 0; bits <= 7; bits++ {
				p, err := l.Index(bits)
				if err != nil {
					t.Fatal(err)
				}
				checkIndex(t, l, p)
				for _, bw := range []int{1, 2, 4, 8} {
					n := 1 + rng.IntN(4)
					if bw == 8 {
						n = 1
					}
					x := draw(k*n, bw)
					b, _ := PackRight(x, k, n, bw)
					want := make([]int32, m*n)
					l.portable(want, b, 0)
					dst := make([]int32, m*n+2)
					got := dst[1 : len(dst)-1]
					dst[0], dst[len(dst)-1] = 458, 664
					for _, extra := range []int{0, 3, len(l.data)} {
						buf := make([]int8, p.WorkBytes()+extra+2)
						work := buf[1 : len(buf)-1]
						buf[0], buf[len(buf)-1] = 87, 83
						clear(got)
						if err := p.Mul(got, b, work); err != nil || !slices.Equal(want, got) {
							t.Fatal("product", m, k, n, w, bw, bits, err)
						}
						if n == 1 {
							clear(got)
							if err := p.MulVec(got, x, work); err != nil || !slices.Equal(want, got) {
								t.Fatal("vector", m, k, n, w, bw, bits, err)
							}
						}
						if buf[0] != 87 || buf[len(buf)-1] != 83 || dst[0] != 458 || dst[len(dst)-1] != 664 {
							t.Fatal("buffer guard")
						}
					}
				}
			}
		}
	}
}

func TestIndexSelection(t *testing.T) {
	const m, k = 24, 128
	x := make([]int8, m*k)
	for _, distinct := range []int{1, 2, 3, 4, 7, 8, 9, 16, 17, 32, 33, 63, 64, 65, 128, 129, 255, 256} {
		for i := range x {
			x[i] = int8(i % distinct)
		}
		l, _ := PackLeft(x, m, k, 8)
		auto, err := l.Index(0)
		if err != nil {
			t.Fatal(err)
		}
		checkIndex(t, l, auto)
		minimum := l.Bytes()
		for bits := 1; bits <= 7; bits++ {
			p, _ := l.Index(bits)
			checkIndex(t, l, p)
			_, esc := p.Encoding()
			if (esc == 0) != (distinct <= 1<<bits) {
				t.Fatal("wrong literal count")
			}
			minimum = min(minimum, p.Bytes())
		}
		if auto.Bytes() != minimum {
			t.Fatal("minimum storage", auto.Bytes(), minimum)
		}
		if distinct == 256 && auto.bits != 8 {
			t.Fatal("uniform should use raw packed bytes")
		}
	}
}

func TestIndexErrors(t *testing.T) {
	var l0 Left
	var p0 IndexedLeft
	if _, err := l0.Index(0); err != ErrShape || p0.Mul(nil, &Right{}, nil) != ErrShape || p0.MulVec(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	const m, k = 24, 193
	l, _ := PackLeft(make([]int8, m*k), m, k, 4)
	for _, b := range []int{-1, 8, 9} {
		if _, err := l.Index(b); err != ErrIndexBits {
			t.Fatal(b, err)
		}
	}
	x := make([]int8, k)
	r, _ := PackRight(x, k, 1, 8)
	c := make([]int32, m)
	c[0] = 627
	p, _ := l.Index(4)
	work := make([]int8, p.WorkBytes())
	if p.Mul(c, r, work[1:]) != ErrWorkspace || p.Mul(c[1:], r, work) != ErrShape || p.MulVec(c, x[1:], work) != ErrShape || c[0] != 627 {
		t.Fatal("validation")
	}
	if testing.AllocsPerRun(8, func() { p.Mul(c, r, work); p.MulVec(c, x, work) }) != 0 {
		t.Fatal("allocation")
	}
}

// Enumerate all 65,536 positions of the literal markers in each vector.
// The final mask is empty to exercise a read at the guard boundary.
func TestEveryLiteralMask(t *testing.T) {
	everyLiteralMask(t, (*indexCursor).decode)
}

func everyLiteralMask(t *testing.T, decode func(*indexCursor, []int8)) {
	t.Helper()
	const size = 16 * (1 << 16)
	for b := 1; b <= 7; b++ {
		table := make([]int8, 1<<b)
		for i := 1; i < len(table); i++ {
			table[i] = int8(i * 29)
		}
		src, want := make([]int8, size), make([]int8, size)
		var inverse [256]byte
		for i := range inverse {
			inverse[i] = byte(i)
		}
		lit := make([]int8, size/2+literalGuard)
		count := 0
		for i := range size {
			mask := 65535 - i/16
			if mask&(1<<(i%16)) != 0 {
				want[i] = int8(i*35 + 79)
				lit[count] = want[i]
				count++
			} else {
				src[i] = int8(i%(len(table)-1) + 1)
				want[i] = table[src[i]]
			}
		}
		stream := make([]byte, size/8*b)
		packIndex(stream, src, &inverse, b)
		got := make([]int8, size+2)
		got[0], got[size+1] = 29, 57
		d := indexCursor{bits: b, table: table, code: stream, literal: lit}
		decode(&d, got[1:size+1])
		if !slices.Equal(want, got[1:size+1]) || got[0] != 29 || got[size+1] != 57 || len(d.literal) != literalGuard || len(d.code) != 0 {
			t.Fatal("literal positions", b)
		}
	}
}
