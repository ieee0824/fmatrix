//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPartialPairs(t *testing.T) {
	rng := rand.New(rand.NewPCG(232, 173))
	const m = 521
	for want := 8; want <= 16; want++ {
		var keys [16][m]byte
		for j := range keys {
			for i := range m {
				keys[j][i] = byte(i)
			}
			rng.Shuffle(m, func(a, b int) { keys[j][a], keys[j][b] = keys[j][b], keys[j][a] })
		}
		for j := 0; j < 16-want; j++ {
			for i, x := range keys[j] {
				keys[j+8][i] = x ^ 213
			}
		}
		a := make([]int8, 128*m)
		for j, row := range keys {
			for i, v := range row {
				for k := range 8 {
					a[i*128+8*j+k] = int8(v >> k & 1)
				}
			}
		}
		for mode := TwinFast4; mode <= TwinRent; mode++ {
			p, err := PackTwins(a, m, 128, mode)
			if err != nil {
				t.Fatal(err)
			}
			n := p.Groups()
			wantGroups := 16
			if mode == TwinFast4 {
				wantGroups = 32
			}
			if mode == TwinMatch || mode == TwinRent || mode == TwinGreedy {
				wantGroups = want
			}
			if n != wantGroups {
				t.Fatal(want, mode, n, wantGroups)
			}
			checkTwin(t, p, a)
		}
	}
}

func checkTwin(t *testing.T, p *TwinPlan, a []int8) {
	t.Helper()
	m := p.m
	dst, work := make([]int32, 4*m+2), make([]uint32, p.WorkLen4()+2)
	dst[0], dst[4*m+1] = 12345, -77777
	for i := range work {
		work[i] = 0xb1eaed01
	}
	left := slices.Clone(p.data)
	b := make([]int8, 512)
	for i := range 128 {
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = -128, 127, int8(i*157), int8(i*i-74)
	}
	right := slices.Clone(b)
	d := dst[1 : len(dst)-1]
	w := work[1 : len(work)-1]
	if p.Mul4(d, b, w) != nil {
		t.Fatal("product")
	}
	for i := range m {
		for j := range 4 {
			var v int32
			for k, x := range a[i*128 : i*128+128] {
				v += int32(x) * int32(b[k*4+j])
			}
			if v != d[4*i+j] {
				t.Fatal(i, j, v, d[4*i+j])
			}
		}
	}
	if !slices.Equal(p.data, left) || !slices.Equal(b, right) || work[0] != 0xb1eaed01 || work[len(work)-1] != 0xb1eaed01 || dst[0] != 12345 || dst[4*m+1] != -77777 {
		t.Fatal("modified guard")
	}
	if p.Mul4(d[1:], b, w) != ErrShape || p.Mul4(d, b[1:], w) != ErrShape || p.Mul4(d, b, w[1:]) != ErrShape {
		t.Fatal("shape")
	}
	if testing.AllocsPerRun(3, func() { p.Mul4(d, b, w) }) != 0 {
		t.Fatal("allocated")
	}
}

func TestTwinFringes(t *testing.T) {
	for _, m := range []int{1, 9, 129, 511} {
		for _, kind := range []int{0, 1, 2, 3} {
			a := make([]int8, 128*m)
			for i := range a {
				code := []int{0, 255, (i/128 + 3*(i/8%16)) % 10, (i/128 + 5*(i/8%16)) % (2 + 4*(i/8%16))}[kind]
				a[i] = int8(code >> (i % 8) & 1)
			}
			for mode := TwinFast4; mode <= TwinRent; mode++ {
				p, err := PackTwins(a, m, 128, mode)
				if err != nil {
					t.Fatal(err)
				}
				checkTwin(t, p, a)
				if mode == TwinTight || mode == TwinPair {
					s, err := PackStrips(a, m, 128, []StripMode{StripTight, StripPair}[mode-TwinTight])
					if err != nil || s.Bytes() != p.Bytes() || s.WorkLen4() != p.WorkLen4() || s.Groups() != p.Groups() {
						t.Fatal("control")
					}
					z := stripHeader + 3*p.Groups()
					if !slices.Equal(p.data[z:], s.data[z:]) {
						t.Fatal("control streams")
					}
				}
			}
		}
	}
	a := make([]int8, 128)
	a[32] = -1
	for mode := TwinFast4; mode <= TwinRent; mode++ {
		if _, err := PackTwins(a, 1, 128, mode); err != ErrShape {
			t.Fatal("negative")
		}
		if _, err := PackTwins(nil, 1, 127, mode); err != ErrShape {
			t.Fatal("narrow")
		}
	}
	if (*TwinPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
