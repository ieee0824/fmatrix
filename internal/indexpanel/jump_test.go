//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestJumpByteRollback(t *testing.T) {
	for _, collide := range []bool{false, true} {
		var rows []peelMask
		var code []byte
		n := 0
		for k := range 65536 {
			if collide && ((uint32(k)*0x9e3779b9)>>22) != 0 {
				continue
			}
			rows = append(rows, peelMask{uint32(k & 255)})
			code = append(code, byte(k>>8))
			n++
			if collide && n == 17 || !collide && n == 257 {
				break
			}
		}
		if len(rows) != n || n != map[bool]int{true: 17, false: 257}[collide] {
			t.Fatal("invalid keys")
		}
		// Repeat already-labelled rows before forcing the rollback.
		rows = append(slices.Clone(rows[:n-1]), rows...)
		code = append(slices.Clone(code[:n-1]), code...)
		old := slices.Clone(code)
		if q := jumpByte(rows, code, 16, 0); q != 0 || !slices.Equal(code, old) {
			t.Fatal("rollback", collide, q)
		}
		if q := jumpByte(rows[:n-1], code[:n-1], 16, 0); q != n-1 {
			t.Fatal("prefix", collide, q)
		}
		for i, v := range code[:n-1] {
			if v != byte(i) {
				t.Fatal("order")
			}
		}
	}
}

func checkJump(t *testing.T, rows []peelMask, k, start int) {
	t.Helper()
	var mask peelMask
	for _, x := range rows {
		for b, v := range x {
			mask[b] |= v
		}
	}
	base := slices.Clone(rows)
	want, next := panelTake(base, mask, k, start)
	for _, steps := range []bool{false, true} {
		for _, skip := range []bool{false, true} {
			got := slices.Clone(rows)
			a, y := jumpTake(got, mask, k, start, steps, skip)
			if !slices.Equal(a.code, want.code) || !slices.Equal(a.terms, want.terms) ||
				!slices.Equal(got, base) || next != y {
				t.Fatalf("prefix k=%d start=%d n=%d steps=%v skip=%v have=%d want=%d y=%v next=%v", k, start, len(rows), steps, skip, len(a.terms), len(want.terms), y, next)
			}
		}
	}
}

func TestJumpProjection(t *testing.T) {
	g := rand.New(rand.NewPCG(67, 1))
	for k := 8; k <= 128; k += 8 {
		for start := range k {
			for shape, n := range []int{7, 341, 499, 881, 519, 557, 730} {
				rows := make([]peelMask, n)
				for i := range rows {
					for j := range k {
						b := g.Uint32() & 1
						switch shape {
						case 0:
							b = 0
						case 1:
							b = 1
						case 2:
							b = uint32(i%193) >> ((j*3 + 7) & 7) & 1
						case 3:
							if j%4 != 0 {
								b = 0
							}
						case 4:
							if j < k/2 {
								b = uint32(i%249) >> (j & 7) & 1
							}
						case 5:
							b = uint32(i%257) >> ((j / 3) % 9) & 1
						}
						if b != 0 {
							rows[i].set(j)
						}
					}
				}
				checkJump(t, rows, k, start)
			}
		}
	}
}

func TestJumpPayload(t *testing.T) {
	g := rand.New(rand.NewPCG(67, 2))
	for k := 8; k <= 128; k += 8 {
		for pass, m := range []int{1, 197, 1024, 1033, 1157} {
			a := make([]int8, m*k)
			start := g.IntN(k)
			for i := range a {
				if pass == 0 || pass == 1 && i%k%2 == 0 {
					continue
				}
				if pass == 3 && i >= k*193 {
					a[i] = a[i%(k*193)]
				} else {
					a[i] = int8(g.Uint32() & 1)
				}
			}
			orig := slices.Clone(a)
			want, e := PackPanelPrefix(a, m, k, start, true, false)
			if e != nil {
				t.Fatal(e)
			}
			for mode := range 9 {
				var x *MendWalshPlan
				if mode < 4 {
					x, e = PackJump(a, m, k, start, mode&1 != 0, mode&2 != 0)
				} else {
					x, e = PackJumpWords(a, m, k, start, mode == 8, mode&1 != 0, mode&2 != 0)
				}
				if e != nil || x.Transformed() || !slices.Equal(want.ordinary.data, x.ordinary.data) || !slices.Equal(orig, a) {
					t.Fatal("payload", k, start, pass, mode, e)
				}
			}
		}
	}
	for _, x := range []struct{ m, k, j int }{{1, 8, 8}, {1, 8, -1}, {1, 7, 0}, {65537, 128, 0}, {0, 8, 0}, {9, 8, 0}} {
		if _, e := PackJump(make([]int8, 8), x.m, x.k, x.j, true, true); e != ErrShape {
			t.Fatal("invalid", x, e)
		}
	}
	for _, v := range []int8{-128, -1, 2, 127} {
		a := make([]int8, 128)
		a[127] = v
		if _, e := PackJump(a, 1, 128, 16, true, true); e != ErrShape {
			t.Fatal(v)
		}
	}
}

// For all masks on each half, including a random other half, a
// selected unit vector must land at its exact rank. The network
// is linear once its masks are fixed, so this tests every value.
func TestJumpExtractRanks(t *testing.T) {
	g := rand.New(rand.NewPCG(67, 3))
	for s := range 65536 {
		y := g.Uint32()
		for _, mask := range []uint32{uint32(s), uint32(s) << 16, uint32(s) | y&0xffff0000, uint32(s)<<16 | y&65535, ^uint32(0)} {
			if mask == 0 {
				continue
			}
			var p jumpExtract
			p.init(mask, 0)
			rank := 0
			for j := range 32 {
				x := uint32(1) << j
				if x&mask != 0 {
					if p.apply(x) != 1<<rank {
						t.Fatalf("mask %08x, bit %d, rank %d", mask, j, rank)
					}
					rank++
				}
			}
			if uint(rank) != p.width {
				t.Fatal("width")
			}
		}
	}
}

func TestJumpWriteExact(t *testing.T) {
	g := rand.New(rand.NewPCG(67, 4))
	for n := range 128 {
		for repeat := range 20 {
			var used peelMask
			for _, j := range g.Perm(128)[:n+1] {
				used.set(j)
			}
			q := 1 + g.IntN(256)
			x := make([]peelMask, q)
			for i := range x {
				for w, mask := range used {
					x[i][w] = g.Uint32() & mask
				}
			}
			size := n/8 + 1
			want := make([]byte, (q+8)*size)
			pos := 0
			for j := range 128 {
				if used.bit(j) == 0 {
					continue
				}
				want[pos] = byte(j)
				for i, row := range x {
					want[(i+8)*size+pos/8] |= byte(row.bit(j)) << (pos & 7)
				}
				pos++
			}
			got := make([]byte, len(want)+2)
			got[0], got[len(got)-1] = 0xaa, 0x55
			jumpWrite(got[1:len(got)-1], x, used)
			if got[0] != 0xaa || got[len(got)-1] != 0x55 || !slices.Equal(want, got[1:len(got)-1]) {
				t.Fatal("writer", n, repeat, q)
			}
		}
	}
}
