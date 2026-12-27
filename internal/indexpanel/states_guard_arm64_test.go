//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestStateEndOfPage(t *testing.T) {
	const k = 31
	for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 13, 22, 31, 128, 255, 256} {
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8((i*37 + i/11 + i/k*113) >> (i % k % 7) & 1)
		}
		a[k-1] = 1
		b := bounded(t, make([]int8, 4*k))
		want := make([]int32, 4*m)
		for i := range b {
			b[i] = int8(-128 + i*39)
		}
		for i, x := range a {
			for j := range 4 {
				want[4*(i/k)+j] += int32(x) * int32(b[4*(i%k)+j])
			}
		}
		for _, byteRows := range []bool{true, false} {
			p, err := PackStates(a, m, k, StateOptions{Sparse: true, ByteRows: byteRows})
			if err != nil {
				t.Fatal(err)
			}
			p.data = bounded(t, p.data)
			w := bounded(t, make([]uint32, p.WorkLen4()))
			dst := bounded(t, make([]int32, 4*m))
			if p.Mul4(dst, b, w) != nil || !slices.Equal(want, dst) {
				t.Fatal(m, byteRows)
			}
		}
	}
}

// Exercise all 729 possible width triples and several byte alignments,
// with an inaccessible page immediately after each stream.
func TestStateGatherWidths(t *testing.T) {
	w := bounded(t, make([]uint32, 3*2*256))
	for i := range w {
		w[i] = uint32(i*13579321 + 487)
	}
	const m = 43
	out := bounded(t, make([]int32, 4*m))
	want := make([]int32, 4*m)
	src := bounded(t, make([]byte, 3*m))
	for i := range src {
		src[i] = byte(i*i + 77*i + 23)
	}
	for idx := range 9 * 9 * 9 {
		var d stateLayout
		d.fields = 3
		for i, v := range [3]int{idx % 9, idx / 9 % 9, idx / 81} {
			d.base[i] = 256 * i
			d.width[i] = v
			d.mask[i] = 1<<v - 1
			d.rowBits += v
		}
		for _, n := range []int{2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 31, m} {
			stream := src[len(src)-(n*d.rowBits+7)/8:]
			dst := out[len(out)-4*n:]
			clear(dst)
			done := stateRowsNative(dst, w, stream, &d)
			if done > n || done%2 != 0 {
				t.Fatal("count")
			}
			stateRowsGo(want[:4*n], w, stream, &d, 0)
			if !slices.Equal(dst[:4*done], want[:4*done]) {
				t.Fatal("value", idx, n)
			}
			for _, x := range dst[4*done:] {
				if x != 0 {
					t.Fatal("tail write", idx, n)
				}
			}
		}
	}
}

func TestStateManyBoundary(t *testing.T) {
	for g := 4; g <= 8; g++ {
		for _, m := range []int{1, 2, 3, 7, 17, 255} {
			out := bounded(t, make([]int32, 4*m))
			src := bounded(t, make([]byte, g*m))
			w := bounded(t, make([]uint32, 512*g))
			for i := range w {
				w[i] = uint32(1247713*i + 37)
			}
			for i := range src {
				src[i] = byte(87*i + 13)
			}
			d := stateLayout{fields: g, rowBits: g * 8}
			for i := range g {
				d.base[i], d.width[i], d.mask[i] = 256*i, 8, 255
			}
			got := stateManyNative(out, w, src, &d)
			want := make([]int32, m*4)
			stateRowsGo(want, w, src, &d, 0)
			if got != m/2*2 || !slices.Equal(out[:got*4], want[:got*4]) {
				t.Fatal(g, m, got)
			}
		}
	}
}

func TestStateTreePageEnd(t *testing.T) {
	for _, m := range []int{1, 5, 17, 129, 256} {
		const k = 13
		a := make([]int8, m*k)
		b := bounded(t, make([]int8, k*4))
		for i := range a {
			a[i] = int8((i/k*617 + 1) >> (i % k % 9) & 1)
		}
		for i := range b {
			b[i] = int8(i*123 - 128)
		}
		for _, byteRows := range []bool{true, false} {
			p, err := PackStates(a, m, k, StateOptions{Sparse: true, ByteRows: byteRows})
			if err != nil {
				t.Fatal(err)
			}
			dst := bounded(t, make([]int32, m*4))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			want := make([]int32, m*4)
			if err := p.Mul4(want, b, w); err != nil {
				t.Fatal(err)
			}
			for _, policy := range []StateTreePolicy{StatePrefix, StateParents, StateSweeps, StateCheapest, StatePrune, StateTight} {
				f, err := p.Reparent(policy)
				if err != nil {
					t.Fatal(err)
				}
				f.data = bounded(t, f.data)
				if f.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
					t.Fatal(policy, m)
				}
			}
		}
	}
}
