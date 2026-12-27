package indexpanel

import (
	"math/bits"
	"os"
	"testing"
)

func shiftAdversary(blocks int) []shiftMask {
	var s [4]uint64
	for j := 1; j <= 15; j++ {
		for i := range s {
			if j>>i&1 == 1 {
				s[i] |= 1 << (j - 1)
			}
		}
	}
	var p, q uint64 = 1 << 15, 1 << 16
	base := [10]uint64{s[0], s[1], s[2], 0, s[2] | p | q, s[3] | p | q, s[0] | p, s[1] | p, s[2] | p, s[3] | p}
	x := make([]shiftMask, 10*blocks)
	for i := range x {
		j := uint64(i / 10)
		v := base[i%10] | j<<17
		if i&1 == 1 {
			v |= j << 30
		}
		x[i][0] = v
	}
	return x
}

func TestShiftAdversary(t *testing.T) {
	x := shiftAdversary(1)
	checkShiftMatches(t, x)
	checkShiftOptimal(t, x)
	stats := checkShiftResult(t, x, 17)
	short, long := stats[TranslateDelta], stats[TranslateSigned]
	if long.Records != 8 || short.Records != 8 || short.Adds >= long.Adds || short.Longest != 2 || long.Longest != 3 {
		t.Fatalf("same record count but shorter matches must save work: %+v", stats)
	}
	_, greedy := shiftParse(x, TranslateSigned)
	_, price := shiftParse(x, TranslateDelta)
	if price.size >= greedy.size {
		t.Fatalf("expected strictly fewer bytes %v %v", price, greedy)
	}

	n := 47
	if os.Getenv("FMATRIX_TRANSLATE") == "full" {
		n = 6553
	}
	cases := shiftAdversary(n)
	stats = checkShiftResult(t, cases, 43)
	alt := stats[TranslatePair]
	t.Logf("rows=%d signed=%+v delta=%+v pair=%+v", len(cases), stats[TranslateSigned], stats[TranslateDelta], alt)
	if stats[TranslateSigned].Records != 8*n || stats[TranslateDelta].Records != 8*n || alt.Records > 10+bits.Len(uint(n-1)) || alt.Pairs == 0 {
		t.Fatalf("period-two shifts missing: %+v", stats)
	}
}

func TestShiftOrientations(t *testing.T) {
	for f := 0; f < 4; f++ {
		for _, step := range []int{1, 2} {
			for n := 4; n <= 33; n++ {
				x := make([]shiftMask, 2*n)
				for j := range n {
					x[j][0] = uint64(1) << j
				}
				for j := range n {
					p := j
					if f&2 != 0 {
						p = n - 1 - j
					}
					x[j+n] = x[p]
					if f&1 != 0 {
						x[j+n][0] ^= 1<<n - 1
					}
					x[j+n][1] = uint64(1) << (j % step)
				}
				c := shiftMatches(x, step, true)[n]
				if int(c.length) != n || int(c.flags) != f {
					t.Fatalf("f=%d step=%d n=%d %v", f, step, n, c)
				}
				checkShiftResult(t, x, 128)
			}
		}
	}
}

func TestShiftMaximum(t *testing.T) {
	if os.Getenv("FMATRIX_TRANSLATE") != "full" {
		t.Skip("bounded exhaustive mode")
	}
	const n = 65535
	x := make([]shiftMask, n)
	for i := range x {
		x[i] = shiftMask{^uint64(0), ^uint64(0)}
	}
	stats := checkShiftResult(t, x, 128)
	if stats[TranslateSigned].Records != 17 {
		t.Fatal(stats)
	}
}
