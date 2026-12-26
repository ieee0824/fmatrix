//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func stateCheck(t *testing.T, p *StateTables, a []int8) {
	t.Helper()
	m, k := p.m, p.k
	if len(p.data) != cap(p.data) || len(p.data) != p.Bytes() {
		t.Fatal("bytes")
	}
	b := make([]int8, 4*k+1)[1:]
	dst := make([]int32, 4*m+2)
	tmp := make([]uint32, p.WorkLen4()+2)
	want := make([]int32, len(dst))
	for trial := range 4 {
		for i := range b {
			v := int8(i*73 + 11*i/7 + trial*47 - 128)
			if trial == 0 {
				v = -128
			}
			if trial == 1 {
				v = 127
			}
			b[i] = v
		}
		clear(want)
		for i, x := range a {
			for j := range 4 {
				want[1+i/k*4+j] += int32(x) * int32(b[i%k*4+j])
			}
		}
		for i := range tmp {
			tmp[i] = 0xdeface22
		}
		err := p.Mul4(dst[1:1+4*m], b, tmp[1:1+p.WorkLen4()])
		if err != nil || !slices.Equal(dst, want) || tmp[0] != 0xdeface22 || tmp[len(tmp)-1] != 0xdeface22 {
			t.Fatalf("m=%d k=%d sparse=%t bytes=%t trial=%d err=%v", m, k, p.sparse, p.byteRows, trial, err)
		}
	}
}

func TestStateAllTiny(t *testing.T) {
	for mask := range 512 {
		var a [9]int8
		for i := range a {
			a[i] = int8((mask >> i) & 1)
		}
		for mode := range 4 {
			p, err := PackStates(a[:], 3, 3, StateOptions{Sparse: mode&1 != 0, ByteRows: mode&2 != 0})
			if err != nil {
				t.Fatal(err)
			}
			stateCheck(t, p, a[:])
		}
	}
}

func TestStateRows(t *testing.T) {
	rng := rand.New(rand.NewPCG(1573, 1901))
	for _, size := range [][2]int{{1, 128}, {2, 1}, {7, 9}, {11, 128}, {33, 32}, {35, 47}, {128, 63}, {241, 25}, {256, 128}, {371, 19}, {1025, 16}, {5, 2}} {
		m, k := size[0], size[1]
		a := make([]int8, k*m)
		for i := range a {
			if i%k%13 == 0 {
				a[i] = 1
				continue
			}
			if i%k%7 != 0 && rng.IntN(100) < (i%k*17+23)%100 {
				a[i] = 1
			}
		}
		for _, o := range []StateOptions{{}, {Natural: true}, {MaxTables: 8}} {
			var entries int
			for mode := range 4 {
				o.Sparse = mode&1 != 0
				o.ByteRows = mode&2 != 0
				p, err := PackStates(a, m, k, o)
				if err != nil {
					t.Fatal(size, err)
				}
				if entries > 0 && p.entries != entries {
					t.Fatal("changed table sizes")
				}
				entries = p.entries
				stateCheck(t, p, a)
			}
		}
	}
}

func TestStateLimits(t *testing.T) {
	for _, val := range []int8{0, 1} {
		a := slices.Repeat([]int8{val}, 128*5)
		for _, s := range []bool{true, false} {
			p, err := PackStates(a, 5, 128, StateOptions{Sparse: s})
			if err != nil {
				t.Fatal(err)
			}
			stateCheck(t, p, a)
		}
	}
	for _, c := range []struct {
		m, k int
		a    []int8
		o    StateOptions
	}{
		{0, 1, nil, StateOptions{}}, {1, 0, nil, StateOptions{}}, {1, 129, make([]int8, 129), StateOptions{}},
		{65536, 1, make([]int8, 65536), StateOptions{}}, {1, 2, []int8{1}, StateOptions{}},
		{1, 1, []int8{2}, StateOptions{}}, {1, 1, []int8{-1}, StateOptions{}},
		{1, 1, []int8{1}, StateOptions{MaxTables: 9}}, {1, 1, []int8{1}, StateOptions{MaxTables: 2}},
	} {
		if _, e := PackStates(c.a, c.m, c.k, c.o); e != ErrShape {
			t.Fatal("accepted", c.m, c.k)
		}
	}
	// Any nine consecutive columns of this periodic sequence have all
	// 512 possible patterns. Three tables cannot cover 25 columns.
	a := make([]int8, 512*25)
	for i := range a {
		a[i] = int8(i / 25 >> (i % 25 % 9) & 1)
	}
	if _, e := PackStates(a, 512, 25, StateOptions{Natural: true}); e != ErrShape {
		t.Fatal("cap")
	}
	p, err := PackStates(a, 512, 25, StateOptions{Natural: true, MaxTables: 8, Sparse: true})
	if err != nil {
		t.Fatal(err)
	}
	stateCheck(t, p, a)
	dst, b, w := make([]int32, 4*512), make([]int8, 100), make([]uint32, p.WorkLen4())
	if p.Mul4(dst[:1], b, w) != ErrShape || p.Mul4(dst, b[:2], w) != ErrShape || p.Mul4(dst, b, w[:len(w)-1]) != ErrShape || (*StateTables)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("buffer checks")
	}
	for _, o := range []StateOptions{{}, {Sparse: true}, {Sparse: true, ByteRows: true}, {Sparse: true, MaxTables: 8}} {
		p, err := PackStates(a, 512, 25, o)
		if err != nil {
			t.Fatal(err)
		}
		w = make([]uint32, p.WorkLen4())
		if n := testing.AllocsPerRun(10, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("shape")
			}
		}); n != 0 {
			t.Fatal(n, "allocations")
		}
	}
}

// Force all 256 state IDs, including one-only corrections with both
// a tied 128/128 split of the singletons and a flipped column.
func TestStateFull(t *testing.T) {
	const m, k = 256, 11
	a := make([]int8, m*k)
	for i := range m {
		for j := range 8 {
			a[i*k+j] = int8((i >> j) & 1)
		}
		a[i*k+8] = int8(i % 2)
		if i != 0 {
			a[i*k+9] = 1
		}
		a[i*k+10] = 1
	}
	c, _ := stateTranspose(a, m, k)
	path := statePath{count: 1, order: c.live, cuts: [8]byte{k}}
	for _, s := range []bool{true, false} {
		p := c.emit(path, make([]byte, m), StateOptions{Sparse: s})
		if p.entries != 256 {
			t.Fatal(p.entries)
		}
		stateCheck(t, p, a)
	}
}

func TestStateOpcodes(t *testing.T) {
	var stage stateStage
	for n := 1; n <= 256; n++ {
		for step := 1; step <= n; step++ {
			for _, op := range []byte{2, 3} {
				stage = stateStage{count: n}
				for j := range n {
					stage.seen[j] = 1
					if j%step == 0 {
						stage.seen[j] = op
						if op == 3 {
							stage.splits++
						} else {
							stage.extra++
						}
					}
				}
				stage.op = stage.tag()
				prog := stage.compact(nil)
				var split, extra stateMap
				used, q := stateMaps(prog, n, &split, &extra)
				if used != stage.meta()-1 || used != len(prog) || q != stage.splits {
					t.Fatal(n, step, op)
				}
				for j := range n {
					if split.contains(j) != (stage.seen[j] == 3) || extra.contains(j) != (stage.seen[j] == 2) {
						t.Fatal("map", n, step)
					}
				}
			}
		}
	}
}

func TestStateWord(t *testing.T) {
	v := []byte{246, 189, 37, 165, 100, 21, 122, 46, 199, 6, 127, 161, 39, 77, 111, 203}
	for q := range 65 {
		for i := 0; i+q <= 8*len(v); i++ {
			var want uint64
			for j := range q {
				want |= uint64((v[(i+j)/8]>>((i+j)%8))&1) << j
			}
			got := stateWord(v[:(i+q+7)/8], i, q) & (uint64(1)<<q - 1)
			if got != want {
				t.Fatalf("width=%d offset=%d, %x want %x", q, i, got, want)
			}
		}
	}
}
