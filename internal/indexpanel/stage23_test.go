//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && switch23probe && switch23intoprobe && stage23probe)

package indexpanel

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestStage23Canonical(t *testing.T) {
	var raw [131]int8
	for offset := range 4 {
		a := raw[offset : offset+128]
		for i := 0; i < 128; i++ {
			for j := i + 1; j < 128; j++ {
				for k := j; k < 128; k++ {
					a[i], a[j], a[k] = 1, 1, 1
					want := [3]byte{byte(i), byte(j), 0}
					if k != j {
						want[2] = byte(k)
					}
					for _, reg := range []bool{false, true} {
						var got [3]byte
						if ReadStage23(got[:], a, reg) != nil || got != want {
							t.Fatal("locations", offset, i, j, k, want, got, reg)
						}
					}
					a[i], a[j], a[k] = 0, 0, 0
				}
			}
		}
		for _, reg := range []bool{false, true} {
			var out [3]byte
			for _, d := range []int{0, 1, 4, 5, 7, 128} {
				for k := range d {
					a[k] = 1
				}
				if ReadStage23(out[:], a, reg) != ErrShape {
					t.Fatal(d, reg, offset)
				}
				clear(a)
			}
			for pos := range 128 {
				for v := -128; v <= 127; v++ {
					if v == 0 || v == 1 {
						continue
					}
					a[pos], a[(pos+1)%128], a[(pos+2)%128] = int8(v), 1, 1
					if ReadStage23(out[:], a, reg) != ErrShape {
						t.Fatal(pos, v, offset, reg)
					}
					clear(a)
				}
			}
		}
	}
}

func TestStage23Equivalence(t *testing.T) {
	rng := rand.New(rand.NewSource(900))
	for _, m := range []int{1, 2, 3, 4, 5, 17, 63, 1021, 6144, 13317} {
		a := make([]int8, 128*m)
		for i := range m {
			row := a[128*i : 128*i+128]
			x := rng.Intn(128)
			row[x], row[(x+31)%128] = 1, 1
			if (i/100)%3 == 1 || (i/100)%3 == 2 && rng.Intn(3) == 0 {
				row[(x+63)%128] = 1
			}
		}
		p, err := PackStagePred23(a, m, 128)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := PackRows23(a, m, 128, Rows23Pred)
		if err != nil || !bytes.Equal(p.code, ref.code) {
			t.Fatal("pred", m)
		}
		storage := make([]byte, Switch23Capacity(m))
		for mode := Switch23One; mode <= Switch23DP512; mode++ {
			base, e := PackSwitch23(a, m, 128, mode)
			if e != nil {
				t.Fatal(e)
			}
			for _, reg := range []bool{false, true} {
				got, e := PackStage23Into(storage, a, m, 128, mode, reg)
				if e != nil || !bytes.Equal(got.code, base.code) {
					t.Fatal("plan", m, mode, reg, e)
				}
				if m == 1021 && testing.AllocsPerRun(8, func() { _, _ = PackStage23Into(storage, a, m, 128, mode, reg) }) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}

func TestStage23Shape(t *testing.T) {
	a := make([]int8, 128)
	a[0], a[127] = 1, 1
	buf := make([]byte, 4)
	if ReadStage23(buf, a, false) != ErrShape || ReadStage23(buf[:3], a[:127], true) != ErrShape || ReadStage23(nil, nil, false) != ErrShape {
		t.Fatal("input")
	}
	for _, shape := range [][3]int{{0, 128, 0}, {2, 128, 0}, {1, 127, 0}, {1, 128, 4}} {
		if _, e := PackStage23Into(buf, a, shape[0], shape[1], Switch23Mode(shape[2]), false); e != ErrShape {
			t.Fatal(shape)
		}
	}
	if _, e := PackStage23Into(buf[:2], a, 1, 128, Switch23One, false); e != ErrShape {
		t.Fatal("short buffer")
	}
	if _, e := PackStagePred23(a, 2, 128); e != ErrShape {
		t.Fatal("wrong length")
	}
	a[0] = 0
	if _, e := PackStagePred23(a, 1, 128); e != ErrShape {
		t.Fatal("bad degree")
	}
}
