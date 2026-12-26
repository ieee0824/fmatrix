//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

// Use the most distant valid addresses in the right array on every
// row. Every tail length and a full final 8-row group meet a guard.
func TestTightHolesBoundary(t *testing.T) {
	cols := allHoleSupports(22)
	for _, w := range []int{19, 20, 24} {
		plan, err := PackTightHoles(cols, len(cols)/16, 256, w)
		if err != nil {
			t.Fatal(err)
		}
		plan.h.recipes = bounded(t, plan.h.recipes)
		plan.h.active = bounded(t, plan.h.active)
		for n := 1; n <= 17; n++ {
			t.Run("data", func(t *testing.T) {
				p := *plan
				p.h.m = n
				p.h.data = bounded(t, make([]byte, (n*w+7)/8))
				for i := 0; i < n; i++ {
					for j := 0; j < 10; j++ {
						pos := i*w + w/2 + j
						p.h.data[pos>>3] |= byte((uint16(855)>>j)&1) << (pos & 7)
					}
				}
				b := bounded(t, make([]int8, 1024))
				for i := range b {
					b[i] = int8(i*11 + i/5)
				}
				var ref [4]int32
				missing := holeRecipeMask(plan.h.recipes[0]) | holeRecipeMask(plan.h.recipes[855])
				// Repeated points are permissible in this artificial
				// boundary pair, so compute each subtraction separately.
				for i, x := range p.h.active {
					times := 1 - int(holeRecipeMask(plan.h.recipes[0])>>i&1) - int(holeRecipeMask(plan.h.recipes[855])>>i&1)
					for j := range 4 {
						ref[j] += int32(times) * int32(b[4*int(x)+j])
					}
				}
				for _, q := range []*TightHoles{&p, p.Digits()} {
					dst := bounded(t, make([]int32, 4*n))
					work := bounded(t, make([]uint32, q.WorkLen4()))
					if q.Mul4(dst, b, work) != nil {
						t.Fatal("shape")
					}
					for i := 0; i < n; i++ {
						if !slices.Equal(dst[i*4:4*i+4], ref[:]) {
							t.Fatal(w, n, i, missing, q.h.six)
						}
					}
				}
			})
		}
	}
}

// Repeat a real support that addresses the final live recipe, including
// the mixed-sector case in which the 17-bit output needs a guard word.
func TestTightHolesNarrowBoundary(t *testing.T) {
	cols := allHoleSupports(22)
	for _, width := range []int{17, 18} {
		m := len(cols) / 16
		plan, err := PackTightHoles(cols, m, 256, width)
		if err != nil {
			t.Fatal(err)
		}
		last := len(plan.h.recipes) - 1
		if width == 18 {
			last-- // Padding in the even-length recipe array.
		}
		sample := -1
		for i := range m {
			a, b := plan.row(i)
			if a == last || b == last {
				sample = i
				break
			}
		}
		if sample < 0 {
			t.Fatalf("width %d never selects the last recipe %d", width, last)
		}
		plan.h.recipes = bounded(t, plan.h.recipes)
		plan.h.active = bounded(t, plan.h.active)
		for n := 1; n <= 17; n++ {
			t.Run("tail", func(t *testing.T) {
				p := *plan
				p.h.m = n
				p.h.data = bounded(t, make([]byte, (n*width+7)/8))
				b := bounded(t, make([]int8, p.h.k*4))
				for i := range b {
					b[i] = int8(i*31 + i/9)
				}
				want := make([]int32, n*4)
				for i := range n {
					src := sample
					if i%2 == 0 && i+1 != n {
						src = m - 1 - (i*4283)%m
					}
					for j := range width {
						from, at := src*width+j, i*width+j
						bit := plan.h.data[from>>3] >> (from & 7) & 1
						p.h.data[at>>3] |= bit << (at & 7)
					}
					for _, c := range cols[16*src : 16*src+16] {
						for j := range 4 {
							want[4*i+j] += int32(b[4*int(c)+j])
						}
					}
				}
				for _, q := range []*TightHoles{&p, p.Digits()} {
					dst := bounded(t, make([]int32, 4*n))
					work := bounded(t, make([]uint32, q.WorkLen4()))
					if q.Mul4(dst, b, work) != nil || !slices.Equal(dst, want) {
						t.Fatal("boundary", width, q.h.six, n)
					}
				}
			})
		}
	}
}

func TestAuxHolesBoundary(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	for kind := range 4 {
		var h *Holes
		var test func(*testing.T, Holes)
		if kind < 2 {
			p, err := packLookupHoles(cols, m, 256, kind == 1)
			if err != nil {
				t.Fatal(err)
			}
			h = &p.h
			test = func(t *testing.T, x Holes) {
				q := *p
				q.h = x
				checkAuxGuard(t, &q, x, cols)
				checkAuxGuard(t, q.Digits(), x, cols)
			}
		} else {
			p, err := PackScaledHoles(cols, m, 256, kind == 3)
			if err != nil {
				t.Fatal(err)
			}
			h = &p.h
			p.desc = bounded(t, p.desc)
			test = func(t *testing.T, x Holes) {
				q := *p
				q.h = x
				checkAuxGuard(t, &q, x, cols)
				checkAuxGuard(t, q.Digits(), x, cols)
			}
		}
		h.active = bounded(t, h.active)
		h.recipes = bounded(t, h.recipes)
		for n := 1; n <= 17; n++ {
			t.Run("end", func(t *testing.T) {
				x := *h
				x.m = n
				x.data = bounded(t, h.data[:(17*n+7)/8])
				test(t, x)
			})
		}
		// Every address actually selected is covered by a bounded run.
		t.Run("all", func(t *testing.T) {
			x := *h
			x.data = bounded(t, h.data)
			test(t, x)
		})
	}
}

func checkAuxGuard(t *testing.T, p smallPlan17, h Holes, cols []byte) {
	t.Helper()
	b := bounded(t, make([]int8, 4*h.k))
	for i := range b {
		b[i] = int8(i*19 + i/7)
	}
	dst := bounded(t, make([]int32, 4*h.m))
	w := bounded(t, make([]uint32, p.WorkLen4()))
	if p.Mul4(dst, b, w) != nil {
		t.Fatal("shape")
	}
	for i := range h.m {
		var want [4]int32
		for _, c := range cols[i*16 : i*16+16] {
			for j := range 4 {
				want[j] += int32(b[4*int(c)+j])
			}
		}
		if !slices.Equal(dst[4*i:4*i+4], want[:]) {
			t.Fatal("aux guard", h.m, i)
		}
	}
}

func TestJoinedHolesBoundary(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	for _, l := range []JoinLayout{Join8, Join16, JoinCompact, Join18, JoinExpanded, JoinShared} {
		p, err := PackJoinedHoles(cols, m, 256, l)
		if err != nil {
			t.Fatal(err)
		}
		p.h.active = bounded(t, p.h.active)
		p.h.recipes = bounded(t, p.h.recipes)
		for n := 1; n <= 17; n++ {
			t.Run("tail", func(t *testing.T) {
				q := *p
				q.h.m = n
				q.h.data = bounded(t, p.h.data[:(n*l.width()+7)/8])
				checkAuxGuard(t, &q, q.h, cols)
			})
		}
		t.Run("all", func(t *testing.T) {
			q := *p
			q.h.data = bounded(t, p.h.data)
			checkAuxGuard(t, &q, q.h, cols)
		})
	}
}
