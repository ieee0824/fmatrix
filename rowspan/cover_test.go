package rowspan

import (
	"math/rand/v2"
	"testing"
)

type coverScore struct{ cost, h int }

func (x coverScore) improve(y coverScore) coverScore {
	if y.cost < x.cost || y.cost == x.cost && y.h < x.h {
		return y
	}
	return x
}

// Independent oracle. Tile from the left with a skipped zero or a
// four-cell dense block. Pay the range price only after a skip.
func tiledCover(width int, mask []uint32, a, b int) coverScore {
	const inf = 1 << 29
	var q [5][2]coverScore
	for i := range q {
		q[i] = [2]coverScore{{inf, 0}, {inf, 0}}
	}
	q[0][0] = coverScore{}
	pad := (width + 3) &^ 3
	for i := 0; i < pad; i++ {
		for last, s := range q[i%5] {
			if s.cost == inf {
				continue
			}
			if mask[i/32]&(1<<uint(i&31)) == 0 {
				x := &q[(i+1)%5][0]
				*x = x.improve(s)
			}
			if i+4 <= pad {
				x := &q[(i+4)%5][1]
				*x = x.improve(coverScore{s.cost + a + (1-last)*b, s.h + 1 - last})
			}
		}
		q[i%5] = [2]coverScore{{inf, 0}, {inf, 0}}
	}
	return q[pad%5][0].improve(q[pad%5][1])
}

func checkCover(t *testing.T, s *CoverSolver, width int, mask []uint32, a, b int, want coverScore) {
	q, err := s.Select(width, mask, uint16(a), uint16(b))
	if err != nil || (coverScore{q.Cost, len(q.Ranges)}) != want || q.Cost != q.Blocks*a+len(q.Ranges)*b {
		t.Fatalf("width=%d mask=%x a=%d b=%d got=%v err=%v want=%v", width, mask, a, b, q, err, want)
	}
	i, blocks := 0, 0
	for j, w := range q.Ranges {
		if w.Start < i || j > 0 && w.Start == i || w.End > (width+3)&^3 || w.Start >= w.End || (w.End-w.Start)%4 != 0 {
			t.Fatalf("invalid cover %v", q.Ranges)
		}
		if nextChange(mask, i, width, 0) < w.Start {
			t.Fatal("gap", i, w)
		}
		i = w.End
		blocks += (w.End - w.Start) / 4
	}
	if blocks != q.Blocks || nextChange(mask, i, width, 0) < width {
		t.Fatal("wrong reconstruction", q)
	}
}

func TestCoverEnumeration(t *testing.T) {
	// Directly enumerate every placement of 4-cell blocks, irrespective
	// of the locations of the occupied runs used in the production DP.
	type placement struct {
		mask uint32
		d, h int
	}
	var s CoverSolver
	for pad := 4; pad <= 16; pad += 4 {
		var all []placement
		var visit func(int, placement, bool)
		visit = func(i int, v placement, inside bool) {
			if i == pad {
				all = append(all, v)
				return
			}
			visit(i+1, v, false)
			if i+4 <= pad {
				v.mask |= 15 << uint(i)
				v.d++
				if !inside {
					v.h++
				}
				visit(i+4, v, true)
			}
		}
		visit(0, placement{}, false)
		for width := pad - 3; width <= pad; width++ {
			for bits := uint32(0); bits < 1<<uint(width); bits++ {
				for _, prices := range [][2]int{{4, 1}, {8, 4}, {54, 7}, {1, 11}} {
					a, b := prices[0], prices[1]
					want := coverScore{1 << 29, 0}
					for _, v := range all {
						if bits&^v.mask == 0 {
							want = want.improve(coverScore{a*v.d + b*v.h, v.h})
						}
					}
					checkCover(t, &s, width, []uint32{bits}, a, b, want)
				}
			}
		}
	}
}

func TestCoverWide(t *testing.T) {
	var s CoverSolver
	rng := rand.New(rand.NewPCG(183, 401))
	for it := range 4096 {
		width := 1 + rng.IntN(CoverWidth)
		if it < 6 {
			width = CoverWidth
		}
		mask := make([]uint32, (width+31)/32)
		for i := range mask {
			x := rng.Uint32()
			switch it % 8 {
			case 0:
				x = 0xaaaaaaaa
			case 1:
				x = ^uint32(0)
			case 2:
				x = 0
			case 3:
				x = 1
			case 4:
				x = 1 << 31
			case 5:
				x &= rng.Uint32() & rng.Uint32()
			}
			mask[i] = x
		}
		if width&31 != 0 {
			mask[len(mask)-1] &= (1 << uint(width&31)) - 1
		}
		a, b := 1+rng.IntN(65535), 1+rng.IntN(65535)
		if it < 6 {
			a, b = 65535, 65535
		}
		checkCover(t, &s, width, mask, a, b, tiledCover(width, mask, a, b))
	}
}

func TestCoverLimits(t *testing.T) {
	var s CoverSolver
	for _, x := range []struct {
		width int
		mask  []uint32
		a, b  uint16
	}{
		{0, nil, 1, 1}, {CoverWidth + 1, nil, 1, 1}, {1, []uint32{2}, 1, 1}, {2, nil, 1, 1},
		{1, []uint32{1}, 0, 1}, {1, []uint32{1}, 1, 0},
	} {
		if _, err := s.Select(x.width, x.mask, x.a, x.b); err != ErrInput {
			t.Fatal(x, err)
		}
	}
	mask := make([]uint32, CoverWidth/32)
	for i := range mask {
		mask[i] = 0x10101010
	}
	if testing.AllocsPerRun(20, func() { _, _ = s.Select(CoverWidth, mask, 4, 1) }) != 0 {
		t.Fatal("allocation")
	}
}
