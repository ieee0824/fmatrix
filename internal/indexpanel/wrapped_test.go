//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestWrapFold(t *testing.T) {
	for _, x := range []int64{-1 << 63, -3 * wrapM, -wrapM - 1, -wrapM, -wrapM + 1, -1, 0, 1, wrapM - 1, wrapM, wrapM + 1, 2 * wrapM, 1<<63 - 1} {
		if z := canonical48(x); z < 0 || z > wrapM || z%wrapM != (x%wrapM+wrapM)%wrapM {
			t.Fatal(x, z)
		}
		if -wrapM <= x && x <= 2*wrapM {
			if z := fold48(x); z < 0 || z > wrapM || z%wrapM != (x%wrapM+wrapM)%wrapM {
				t.Fatal(x, z)
			}
		}
	}
	for _, y := range []int64{4 * wrapU, 4084 * wrapU, wrapM - 6, 6} {
		for k := int64(-5); k <= 5; k++ {
			z := y + k*wrapM
			if z>>48 != k || (z+(z>>48))&wrapM != y {
				t.Fatal(k, y, z)
			}
		}
	}
}
func TestWrappedTopAndNegativeOdd(t *testing.T) {
	// Force both end values of the top biased digit, not just an
	// all-minimum or an all-maximum RHS (which recenters itself).
	cols := make([]byte, 32)
	for i := range cols {
		cols[i] = byte(i)
	}
	for g := 3; g <= 5; g++ {
		p, err := PackWrapped(cols, 2, 32, 16, g, true)
		if err != nil {
			t.Fatal(err)
		}
		b, w, out := make([]int8, 128), make([]uint32, p.WorkLen4()), make([]int32, 8)
		for index, top := range []int64{2055, 2054} {
			for i := range b {
				if (i%4 == 3 && i < 64) == (index == 0) {
					b[i] = 127
				} else {
					b[i] = -128
				}
			}
			var state wrapState
			p.tables(b, w, &state)
			if (state.delta+phaseBias)>>36 != top || p.Mul4(out, b, w) != nil {
				t.Fatal(g, index, "top")
			}
			checkWrapTable(t, p, b, w, &state)
			want := []int64{4087, 6}[index]
			if int64(out[3])+top != want {
				t.Fatal(index, out)
			}
		}
		clear(b)
		b[0] = -1
		var s wrapState
		p.tables(b, w, &s)
		checkWrapTable(t, p, b, w, &s)
		if (s.delta+phaseBias)>>36 != 2047 || s.adjust[0] != 0 || s.adjust[g-1] != wrapMid || phaseGet(w, 0)&wrapM != wrapMid {
			t.Fatal("negative odd half", g)
		}
		if p.Mul4(out, b, w) != nil || out[0] != -1 || out[4] != 0 {
			t.Fatal("negative", out)
		}
	}
}

// Test the non-wrapping range before truncation. Arithmetic in the
// ordinary Go reference sums each original component independently.
func checkWrapTable(t *testing.T, p *Wrapped, b []int8, w []uint32, s *wrapState) {
	t.Helper()
	u := p.pivot.mask
	n, g := len(u.positions), u.groups
	a := phaseInput(b[4*int(u.positions[n-1]):], 0)
	at := 0
	cn := 16*a + phaseBias + s.delta
	odd := 0
	for j := range g {
		width := (n + j) / g
		var total int64
		var x [11]int64
		for h := range width {
			x[h] = phaseInput(b[4*int(u.positions[at+h]):], 0) - a
			total += x[h]
		}
		var seed int64
		if j != g-1 {
			half := (total - (total&1)*wrapM) / 2
			seed = -half
			cn += half
			odd += int(total & 1)
		} else {
			seed = cn + int64(odd/2)*wrapM
		}
		for i := range 1 << (width - 1) {
			want := seed
			for h := 0; h < width-1; h++ {
				if i>>h&1 != 0 {
					want += x[h]
				}
			}
			actual := (phaseGet(w, s.starts[j]+i) & wrapM) - s.adjust[j]
			if (actual-want)%wrapM != 0 || (p.centered && actual != want) {
				t.Fatal("wrong stored term", n, g, j, i, p.centered, want, actual)
			}
		}
		at += width
	}
}

func TestWrappedProducts(t *testing.T) {
	for _, n := range []int{28, 32} {
		rng := rand.New(rand.NewPCG(4903, uint64(n)))
		for g := 3; g <= 5; g++ {
			for _, centered := range []bool{false, true} {
				cols := allUnionIndices(t, n)
				m := len(cols) / 16
				p, err := PackWrapped(cols, m, 128, 16, g, centered)
				if err != nil {
					t.Fatal(err)
				}
				q, err := PackPivot(cols, m, 128, 16, g, Half6)
				if err != nil || p.Bytes() != q.Bytes() || p.WorkLen4() != q.WorkLen4() || !slices.Equal(p.pivot.mask.words, q.mask.words) {
					t.Fatal("size or mask mismatch", err)
				}
				checkLocalInvalid(t, p, m)
				out := make([]int32, 4*m+1)[1:]
				ref := make([]int32, 4*m)
				w := make([]uint32, p.WorkLen4()+1)[1:]
				b := make([]int8, 513)[1:]
				for trial := 0; trial < 45; trial++ {
					for i := range b {
						value := int8(rng.Uint32())
						switch trial {
						case 0, 1:
							value = []int8{-128, 127}[trial]
						case 2, 3, 4, 5:
							sign := (i/4 == 4*(n-1))
							if trial > 3 {
								sign = i/4%8 == 0
							}
							if sign == (trial&1 == 0) {
								value = -128
							} else {
								value = 127
							}
						case 6, 7, 8, 9:
							if i%4 == trial-6 {
								value = 127
							} else {
								value = -128
							}
						default:
							if trial < 26 {
								value = []int8{-128, 127}[(trial-10)>>(i%4)&1]
							}
						}
						b[i] = value
					}
					var s wrapState
					p.tables(b, w, &s)
					checkWrapTable(t, p, b, w, &s)
					wrappedGo(ref, p.pivot.mask, w, &s)
					for i := range w {
						w[i] = rng.Uint32()
					}
					if p.Mul4(out, b, w) != nil || !slices.Equal(out, ref) {
						t.Fatal("native mismatch", n, g, centered, trial)
					}
					for i := range m {
						var want [4]int32
						for _, v := range cols[16*i : 16*i+16] {
							for c := range 4 {
								want[c] += int32(b[4*int(v)+c])
							}
						}
						if !slices.Equal(out[i*4:i*4+4], want[:]) {
							t.Fatal(n, g, centered, trial, i, want, out[4*i:4*i+4])
						}
					}
				}
				if testing.AllocsPerRun(5, func() {
					if p.Mul4(out, b, w) != nil {
						panic("shape")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		}
	}
}

func TestWrappedErrors(t *testing.T) {
	if (*Wrapped)(nil).Mul4(nil, nil, nil) != ErrShape || (&Wrapped{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
	for _, tc := range [][3]int{{28, 15, 4}, {27, 16, 4}, {28, 16, 2}, {32, 16, 6}} {
		if _, err := PackWrapped(streamTestColumns(tc[0], 3), 3, 128, tc[1], tc[2], true); err != ErrShape {
			t.Fatal(tc)
		}
	}
}
