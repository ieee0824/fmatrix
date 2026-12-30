//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

func relayDirect(a, b []int8, m, k int) []int32 {
	dst := make([]int32, 4*m)
	for i, x := range a {
		if x == 0 {
			continue
		}
		for d := range 4 {
			dst[4*(i/k)+d] += int32(b[4*(i%k)+d])
		}
	}
	return dst
}

func TestRelayProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(72, 19))
	var pairs, rewrites, unmodified, omitted int
	check := func(a []int8, m, k, start int) {
		t.Helper()
		left := slices.Clone(a)
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = []int8{-128, 127, int8(rng.Uint32()), int8(rng.Uint32())}[i&3]
		}
		want := relayDirect(a, b, m, k)
		for mode := RelayKeep; mode <= RelayRewrite; mode++ {
			p, err := PackRelay(a, m, k, start, mode)
			if err != nil || !slices.Equal(left, a) {
				t.Fatal(m, k, start, mode, err)
			}
			if p.data[1] != 0 {
				omitted++
			} else {
				unmodified++
			}
			for j := range p.Groups() {
				h := relayHeader + relayMeta*j
				pairs += int(p.data[h+3])
				rewrites += int(binary.LittleEndian.Uint16(p.data[h+4:]))
			}
			before := slices.Clone(p.data)
			w := make([]uint32, p.WorkLen4()+1)
			dst := make([]int32, m*4+1)
			for i := range w {
				w[i] = rng.Uint32()
			}
			guard := w[len(w)-1]
			dst[4*m] = -19
			if e := p.Mul4(dst[:4*m], b, w); e != nil || !slices.Equal(want, dst[:4*m]) ||
				dst[4*m] != -19 || w[len(w)-1] != guard || !slices.Equal(p.data, before) {
				t.Fatalf("m=%d k=%d start=%d mode=%d g=%d e=%v", m, k, start, mode, p.Groups(), e)
			}
			if p.Mul4(dst[:4*m], b, w[:p.WorkLen4()-1]) != ErrShape ||
				p.Mul4(dst, b, w) != ErrShape || p.Mul4(dst[:4*m], b[1:], w) != ErrShape {
				t.Fatal("bounds")
			}
		}
	}
	check(make([]int8, 128), 1, 128, 0)
	for g := 1; g <= 16; g++ {
		m, k := 257+g%4, 8*g
		a := make([]int8, m*k)
		for row := range m {
			for j := range k {
				x := row
				if x >= 256 {
					x = j / 8 & 1
				}
				a[row*k+j] = int8(x >> (j & 7) & 1)
			}
		}
		check(a, m, k, 0)
	}
	for trial := 0; trial < 90; trial++ {
		k, m := 8*(2+rng.IntN(15)), 257+rng.IntN(1050)
		a, values := make([]int8, m*k), []int{2, 4, 8, 16}
		density := values[trial%4]
		for i := range a {
			if rng.IntN(density) == 0 {
				a[i] = 1
			}
		}
		check(a, m, k, rng.IntN(k))
	}
	// First byte has 200 possible values. The low bit of the next
	// byte overflows the joint table. High IDs have a unique partner.
	const m = 1021
	a := make([]int8, m*16)
	for i := range m {
		x := i%200 + 1
		y := i / 200 % 2
		if x >= 160 {
			y = 1
		}
		for j := range 8 {
			a[16*i+j] = int8(x >> j & 1)
		}
		a[16*i+8] = int8(y)
	}
	check(a, m, 16, 0)
	if min(pairs, rewrites, unmodified, omitted) == 0 {
		t.Fatal("coverage", pairs, rewrites, unmodified, omitted)
	}
}

func TestRelayFullTiles(t *testing.T) {
	const m = 65536
	a := make([]int8, 16*m)
	for i := range m {
		for j := range 16 {
			a[16*i+j] = int8(i >> (j ^ 8) & 1)
		}
	}
	b := make([]int8, 64)
	for i := range b {
		b[i] = int8(i*13 + 128)
	}
	dst := make([]int32, 4*m)
	want := relayDirect(a, b, m, 16)
	p, err := PackRelay(a, m, 16, 0, RelayEvents)
	if err != nil || p.Groups() != 1 {
		t.Fatal(err)
	}
	at := len(p.data) - 2*(256+255*256)
	for tile := range 256 {
		count := int(binary.LittleEndian.Uint16(p.data[at:]))
		if tile == 0 && count != 0 || tile > 0 && count != 256 {
			t.Fatal(tile, count)
		}
		at += 2 + count*2
	}
	w := make([]uint32, p.WorkLen4())
	if p.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
		t.Fatal("full tiles")
	}
	if testing.AllocsPerRun(3, func() {
		if p.Mul4(dst, b, w) != nil {
			panic("relay")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}

func TestRelayInvalid(t *testing.T) {
	a := make([]int8, 16)
	for _, v := range []int8{-1, 2, 127} {
		a[6] = v
		if _, e := PackRelay(a, 1, 16, 0, RelayProfit); e != ErrShape {
			t.Fatal(v, e)
		}
	}
	a[6] = 0
	for _, v := range [][4]int{{0, 16, 0, 0}, {1, 16, -1, 0}, {1, 16, 16, 0}, {1, 16, 0, 6}, {1, 8, 0, 0}, {2, 7, 0, 0}} {
		if _, e := PackRelay(a, v[0], v[1], v[2], RelayMode(v[3])); e != ErrShape {
			t.Fatal(v, e)
		}
	}
	if (*RelayPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
}
