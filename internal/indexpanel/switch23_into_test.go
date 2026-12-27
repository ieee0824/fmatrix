//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe)

package indexpanel

import (
	"bytes"
	"math/rand"
	"testing"
)

func switch23IntoEqual(t *testing.T, a []int8, m int) {
	t.Helper()
	n := Switch23Capacity(m)
	buf := bytes.Repeat([]byte{0xaa}, n+16)
	for mode := Switch23One; mode <= Switch23DP512; mode++ {
		ref, e := PackSwitch23(a, m, 128, mode)
		if e != nil {
			t.Fatal(e)
		}
		got, e := PackSwitch23Into(buf[8:n+8:n+8], a, m, 128, mode)
		if e != nil || got.m != ref.m || !bytes.Equal(got.code, ref.code) || cap(got.code) != ref.Bytes() {
			t.Fatalf("m=%d mode=%d need=%d got=%d want=%d err=%v", m, mode, n, got.Bytes(), ref.Bytes(), e)
		}
		for i := n + 8; i < len(buf); i++ {
			if buf[i] != 0xaa || buf[i-n-8] != 0xaa {
				t.Fatal("guard", m, mode, i)
			}
		}
		if _, e := PackSwitch23Into(buf[:n-1], a, m, 128, mode); e != ErrShape {
			t.Fatal("short")
		}
		if m == 513 && testing.AllocsPerRun(10, func() { _, _ = PackSwitch23Into(buf[8:n+8:n+8], a, m, 128, mode) }) != 0 {
			t.Fatal("allocation")
		}
	}
}

func TestSwitch23Into(t *testing.T) {
	rng := rand.New(rand.NewSource(915))
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 13, 31, 32, 37, 513, 1021, 4096, 13317, 4 * runLimit, 4*runLimit + 7} {
		a := make([]int8, 128*m)
		for i := range m {
			r := a[i*128 : (i+1)*128]
			r[0], r[127] = 1, 1
		}
		switch23IntoEqual(t, a, m)
		for i := range m {
			a[128*i+67] = 1
		}
		switch23IntoEqual(t, a, m)
		p, e := PackSwitch23Into(make([]byte, Switch23Capacity(m)), a, m, 128, Switch23DP128)
		if e != nil || p.Bytes() != Switch23Capacity(m) {
			t.Fatal("sharp", m, p.Bytes())
		}
		for i := range m {
			r := a[i*128 : (i+1)*128]
			clear(r)
			x := rng.Intn(128)
			r[x], r[(x+1)%128] = 1, 1
			if (i/120)%3 == 1 || (i/120)%3 == 2 && rng.Intn(3) == 0 {
				r[(x+62)%128] = 1
			}
		}
		switch23IntoEqual(t, a, m)
	}
}

func TestSwitch23IntoPaths(t *testing.T) {
	for n := 0; n <= 12; n++ {
		flags := make([]byte, n)
		raw := make([]byte, 12*n)
		for mask := 0; mask < 1<<n; mask++ {
			for mode := Switch23One; mode <= Switch23DP512; mode++ {
				for i := range n {
					flags[i] = byte(mask>>i&1) << 7
					raw[12*i+11] = flags[i] >> 1
				}
				markSwitch23(raw, mode)
				switch23Path(flags, mode)
				short, changes, prev := 0, 0, -1
				for i, x := range flags {
					j := getChoice(raw[12*i:])
					if j != int(x&3) {
						t.Fatal(n, mask, mode, i, j, x)
					}
					if j != prev && i > 0 {
						changes++
					}
					if x&128 == 0 && j != runP {
						short++
					}
					if short < changes {
						t.Fatal("prefix", n, mask, i, short, changes)
					}
					prev = j
				}
			}
		}
	}
}

func TestSwitch23Chunks(t *testing.T) {
	var a [131]int8
	for offset := range 4 {
		row := (*[128]int8)(a[offset:])
		for x := 0; x < 128; x++ {
			for y := x + 1; y < 128; y++ {
				for z := y; z < 128; z++ {
					row[x], row[y], row[z] = 1, 1, 1
					got, ok := readSwitch23Chunk(row)
					want := [3]byte{byte(x), byte(y), 0}
					if z != y {
						want[2] = byte(z)
					}
					if !ok || got != want {
						t.Fatal("alphabet", offset, x, y, z, got)
					}
					row[x], row[y], row[z] = 0, 0, 0
				}
			}
		}
		for i := range 128 {
			for v := -128; v <= 127; v++ {
				if v == 0 || v == 1 {
					continue
				}
				row[(i+1)%128], row[(i+2)%128], row[i] = 1, 1, int8(v)
				if _, ok := readSwitch23Chunk(row); ok {
					t.Fatal("nonbinary", offset, i, v)
				}
				clear(row[:])
			}
			row[1], row[2], row[3], row[4] = 1, 1, 1, 1
			if _, ok := readSwitch23Chunk(row); ok {
				t.Fatal("degree", offset)
			}
			clear(row[:])
		}
	}
}

func TestSwitch23IntoRejects(t *testing.T) {
	if Switch23Capacity(-1) != 0 || Switch23Capacity(0) != 0 || Switch23Capacity(int(^uint(0)>>1)) != 0 {
		t.Fatal("size")
	}
	buf := make([]byte, 16)
	a := make([]int8, 128)
	for _, shape := range [][3]int{{1, 127, 0}, {1, 128, 0}, {1, 128, 4}, {0, 128, 0}, {2, 128, 0}, {-1, 128, 0}} {
		if _, e := PackSwitch23Into(buf, a, shape[0], shape[1], Switch23Mode(shape[2])); e != ErrShape {
			t.Fatal(shape)
		}
	}
}
