//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func stateVariants(t *testing.T, p *StateTables, a []int8) {
	t.Helper()
	orig := slices.Clone(p.data)
	short, err := p.Shorten()
	if err != nil || short.Bytes() > p.Bytes() {
		t.Fatal("short size", err)
	}
	plans := []Product{p, short}
	for _, action := range []StateTreePolicy{StatePrefix, StateParents, StateSweeps, StateCheapest, StatePrune, StateTight} {
		q, err := p.Reparent(action)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := p.Reparent(action)
		if !slices.Equal(q.data, again.data) {
			t.Fatal("unstable parent selection")
		}
		plans = append(plans, q)
	}
	plain, e := p.PlainCommands()
	if e != nil {
		t.Fatal(e)
	}
	plans = append(plans, plain)
	if p.byteRows {
		many, err := p.WideBytes()
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, many)
	}
	if plans[7].Bytes() > plans[5].Bytes() || plans[5].Bytes() > plans[2].Bytes() || !slices.Equal(p.data, orig) {
		t.Fatal("source or upper bound")
	}
	m, k := p.m, p.k
	b := make([]int8, 4*k+1)[1:]
	want := make([]int32, 4*m)
	dst := make([]int32, 4*m+2)
	work := make([]uint32, 2+p.WorkLen4())
	for v := range 4 {
		clear(want)
		for i := range b {
			b[i] = int8(-128 + i*57 + i/3 + 31*v)
			if v == 0 {
				b[i] = -128
			}
			if v == 1 {
				b[i] = 127
			}
		}
		for i, x := range a {
			for j := range 4 {
				want[i/k*4+j] += int32(x) * int32(b[(i%k)*4+j])
			}
		}
		for label, z := range plans {
			if z.WorkLen4() != p.WorkLen4() {
				t.Fatal("scratch")
			}
			for i := range work {
				work[i] = 0xbcad5374
			}
			for i, x := range want {
				dst[1+i] = ^x
			}
			if err := z.Mul4(dst[1:1+4*m], b, work[1:len(work)-1]); err != nil ||
				!slices.Equal(want, dst[1:len(dst)-1]) || work[0] != 0xbcad5374 || work[len(work)-1] != 0xbcad5374 ||
				dst[0] != 0 || dst[len(dst)-1] != 0 {
				t.Fatalf("plan=%d m=%d k=%d v=%d err=%v", label, m, k, v, err)
			}
		}
	}
	if m >= 64 {
		for _, q := range plans {
			if q.Mul4(dst, b, work) != ErrShape || q.Mul4(want, b[:2], work) != ErrShape || q.Mul4(want, b, work[:1]) != ErrShape {
				t.Fatal("guards")
			}
			if n := testing.AllocsPerRun(3, func() {
				if q.Mul4(want, b, work) != nil {
					panic("shape")
				}
			}); n != 0 {
				t.Fatal("product alloc", n)
			}
		}
	}
}

func TestStateGraphsSmall(t *testing.T) {
	for support := 1; support < 256; support++ {
		var a []int8
		for v := range 8 {
			if support>>v&1 == 0 {
				continue
			}
			for j := range 3 {
				a = append(a, int8(v>>j&1))
			}
		}
		m := len(a) / 3
		c, _ := stateTranspose(a, m, 3)
		for _, order := range [][]byte{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			p := c.emit(statePath{count: 1, order: order, cuts: [8]byte{3}}, make([]byte, m), StateOptions{Sparse: true})
			stateVariants(t, p, a)
		}
	}
}

func TestStateGraphsRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(391, 333))
	for _, dim := range [][2]int{{1, 128}, {9, 9}, {36, 27}, {129, 128}, {255, 128}, {265, 22}, {8193, 13}} {
		m, k := dim[0], dim[1]
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(127) < (i%k*47+79)%128 {
				a[i] = 1
			}
		}
		for _, o := range []StateOptions{{Sparse: true}, {Sparse: true, ByteRows: true}, {Sparse: true, MaxTables: 8}, {Sparse: true, ByteRows: true, MaxTables: 8}} {
			p, err := PackStates(a, m, k, o)
			if err != nil {
				t.Fatal(err)
			}
			stateVariants(t, p, a)
		}
	}
	p, _ := PackStates([]int8{1}, 1, 1, StateOptions{})
	if _, err := p.Reparent(StatePrefix); err != ErrShape {
		t.Fatal("compact")
	}
	if _, err := p.Shorten(); err != ErrShape {
		t.Fatal("compact")
	}
	p.sparse = true
	if _, err := p.Reparent(100); err != ErrShape {
		t.Fatal("invalid policy")
	}
}

func TestStateMiddleLayers(t *testing.T) {
	for r := 1; r <= 4; r++ {
		n := 2*r + 1
		var a []int8
		for v := range 1 << n {
			d := bits.OnesCount(uint(v ^ ((1 << r) - 1)))
			if d == r || d == r+1 {
				for j := range n {
					a = append(a, int8(v>>j&1))
				}
			}
		}
		m := len(a) / n
		c, _ := stateTranspose(a, m, n)
		p := c.emit(statePath{count: 1, order: c.live, cuts: [8]byte{byte(n)}}, make([]byte, m), StateOptions{Sparse: true})
		stateVariants(t, p, a)
		graph, orig, _ := prefixGraph(p.data[4:4+n], p.data[4+n:])
		optimized := graph.plan(orig, StateSweeps)
		if optimized.writes != m-1 || orig.writes <= optimized.writes {
			t.Fatal(n, m, orig.writes, optimized.writes)
		}
	}
}

func TestStateCommandBoundaries(t *testing.T) {
	rng := rand.New(rand.NewPCG(711, 109))
	for n := 1; n <= 256; n++ {
		for _, s := range []int{0, 1, 2, 9, min(n, 256-n) / 2, min(n, 256-n)} {
			if s > n || n+s > 256 {
				continue
			}
			for _, ones := range []int{0, 1, 2, (n - s) / 2, n - s - 1, n - s} {
				if ones < 0 || ones > n-s {
					continue
				}
				// First build n distinct classes in lexicographic order.
				k := max(1, bits.Len(uint(n-1))) + 1
				m := n + s
				a := make([]int8, m*k)
				perm := rng.Perm(n)
				var order []byte
				for j := range k {
					order = append(order, byte(j))
				}
				for i, v := range perm {
					for j := 0; j < k-1; j++ {
						a[i*k+j] = int8((v >> (k - 2 - j)) & 1)
					}
					if i < s {
						copy(a[(n+i)*k:], a[i*k:(i+1)*k])
						a[(n+i)*k+k-1] = 1
					} else if i < s+ones {
						a[i*k+k-1] = 1
					}
				}
				c, _ := stateTranspose(a, m, k)
				p := c.emit(statePath{count: 1, order: order, cuts: [8]byte{byte(k)}}, make([]byte, m), StateOptions{Sparse: true})
				q, err := p.Shorten()
				if err != nil || q.Bytes() > p.Bytes() {
					t.Fatal(n, s, ones, err)
				}
				b := make([]int8, k*4)
				for j := range b {
					b[j] = int8(j*71 - 128)
				}
				want, got := make([]int32, 4*m), make([]int32, 4*m)
				w := make([]uint32, p.WorkLen4())
				if p.Mul4(want, b, w) != nil || q.Mul4(got, b, w) != nil || !slices.Equal(want, got) {
					t.Fatal(n, s, ones)
				}
			}
		}
	}
}
