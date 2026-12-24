package rowspan

import (
	"math/rand/v2"
	"testing"
)

func TestMaskAgainstAllCuts(t *testing.T) {
	r := rand.New(rand.NewPCG(48528, 6884))
	for trial := range 16000 {
		k := 1 + r.IntN(192)
		if trial < 500 {
			k = 1 + r.IntN(4096)
		}
		if trial < 12 {
			k = 4096 + trial - 5
		}
		step, obj := 1+r.IntN(2), Objective(r.IntN(2))
		w := make([]uint32, (k+31)/32)
		density := r.IntN(101)
		var s TwoScan
		_ = s.Start(k, step, obj)
		active := false
		for j := range k {
			switch trial % 4 {
			case 0:
				active = r.IntN(100) < density
			case 1:
				if r.IntN(7) == 0 {
					active = !active
				}
			case 2:
				active = r.IntN(100) < density && j%67 < 40
			case 3:
				active = r.IntN(90) < 2 || j%61 >= 58 || j%71 < 23
			}
			if active {
				w[j/32] |= 1 << uint(j&31)
				_ = s.Add(j)
			}
		}
		want, e := s.Finish()
		got, err := SelectMask(k, step, w, obj)
		if e != nil || err != nil || got != want {
			t.Fatalf("trial=%d k=%d step=%d objective=%d bits=%x got=%+v want=%+v", trial, k, step, obj, w, got, want)
		}
	}
}

func TestMaskInputs(t *testing.T) {
	for _, q := range []struct {
		width, step int
		bits        []uint32
		obj         Objective
	}{
		{0, 1, nil, Loops}, {MaxWidth + 1, 1, nil, Loops}, {31, 1, []uint32{1 << 31}, Loops},
		{64, 2, []uint32{0}, Bytes}, {64, 2, []uint32{0, 0, 0}, Bytes},
		{1, 0, []uint32{0}, Loops}, {1, 1, []uint32{0}, 2},
	} {
		if _, err := SelectMask(q.width, q.step, q.bits, q.obj); err != ErrInput {
			t.Fatalf("accepted %+v", q)
		}
	}
	w := []uint32{0x0000ffff, 0x80000001, 0xf0ffff00}
	if testing.AllocsPerRun(100, func() { _, _ = SelectMask(96, 2, w, Loops) }) != 0 {
		t.Fatal("allocated")
	}
}
