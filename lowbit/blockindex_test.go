package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestBlockCounts(t *testing.T) {
	// A occurs fifteen times, B four times but in four blocks.
	a := make([]int8, 64)
	for i := range 15 {
		a[i] = 71
	}
	for i := range 4 {
		a[16*i+15] = 74
	}
	count := blockCounts(a)
	if count[71] != 1 || count[74] != 4 || count[0] != 3 || count.order()[0] != 74 {
		t.Fatal(count)
	}
}

func TestBlockIndex(t *testing.T) {
	rng := rand.New(rand.NewPCG(951, 612))
	for _, w := range []int{1, 2, 4, 8} {
		for _, k := range []int{1, 9, 16, 31, 48, 67, 96, 127, 192, 384, 1280} {
			for _, m := range []int{7, 16, 35} {
				a := make([]int8, m*k)
				for i := range a {
					if rng.IntN(4) != 0 {
						a[i] = int8(rng.Uint32()) >> uint(8-w)
					}
				}
				l, e := PackLeft(a, m, k, w)
				if e != nil {
					t.Fatal(e)
				}
				x := make([]int8, k*3)
				for i := range x {
					x[i] = int8(rng.Uint32())
				}
				right, _ := PackRight(x, k, 3, 8)
				want := make([]int32, m*3)
				l.portable(want, right, 0)
				best := l.Bytes()
				for _, b := range []int{4, 5, 6, 7, 0} {
					p, e := l.BlockIndex(b)
					if e != nil {
						t.Fatal(e)
					}
					checkIndex(t, l, p)
					if b != 0 && p.bits != b || b == 0 && p.Bytes() > best {
						t.Fatal("width")
					}
					best = min(best, p.Bytes())
					var distinct [256]bool
					for _, v := range p.table {
						distinct[uint8(v)] = true
					}
					if p.local {
						if len(p.table)+16 != 1<<p.bits {
							t.Fatal("table")
						}
						// Count distinct exceptions with a separate set for each block.
						total := 0
						for j := 0; j < len(l.data); j += 16 {
							seen := distinct
							for _, v := range l.data[j : j+16] {
								if !seen[uint8(v)] {
									seen[uint8(v)] = true
									total++
								}
							}
						}
						if total+literalGuard != len(p.literal) {
							t.Fatal("local entries")
						}
					}
					out := make([]int32, len(want))
					work := make([]int8, p.WorkBytes()+1)
					if err := p.Mul(out, right, work); err != nil || !slices.Equal(want, out) {
						t.Fatal(m, k, b, w, err)
					}
				}
			}
		}
	}
}

func TestBlockIndexBalanced(t *testing.T) {
	const m, k = 24, 784
	rng := rand.New(rand.NewPCG(76, 827))
	a, x := make([]int8, m*k), make([]int8, k)
	for i := range a {
		a[i] = int8(rng.IntN(15) - 7)
	}
	for i := range x {
		x[i] = int8(rng.Uint32())
	}
	l, _ := PackLeft(a, m, k, 4)
	scales := make([]float32, m*((k+31)/32))
	for i := range scales {
		scales[i] = float32(1+rng.IntN(13)) / 31
	}
	s, _ := l.WithScales(32, scales)
	ref, _ := s.Balance()
	want := make([]float32, m)
	if ref.MulVec(want, x, nil, nil) != nil {
		t.Fatal("baseline")
	}
	for _, index := range []func(int) (*IndexedLeft, error){l.BlockIndex, l.SharedIndex} {
		for b := 4; b <= 7; b++ {
			p, _ := index(b)
			u, err := p.WithScales(32, scales)
			if err != nil {
				t.Fatal(err)
			}
			v, err := u.Balance()
			if err != nil {
				t.Fatal(err)
			}
			dst := make([]float32, m)
			tmp := make([]int8, p.WorkBytes())
			run := func() {
				if v.MulVec(dst, x, tmp, nil) != nil {
					t.Fatal("product")
				}
			}
			if testing.AllocsPerRun(4, run) != 0 || !slices.Equal(dst, want) {
				t.Fatal("balanced", b)
			}
		}
	}
	for _, invalid := range []int{-1, 1, 2, 3, 8, 38} {
		if _, e := l.BlockIndex(invalid); e != ErrIndexBits {
			t.Fatal(invalid, e)
		}
	}
	if _, e := new(Left).BlockIndex(4); e != ErrShape {
		t.Fatal(e)
	}
}

func TestEverySharedSplit(t *testing.T) {
	order := make([]int8, 256)
	for i := range order {
		order[i] = int8(i)
	}
	for bits := 4; bits <= 7; bits++ {
		for r := 1; r <= 16; r++ {
			k := (1 << bits) - r
			p := indexPlan{bits: bits, direct: k}
			// 24 groups including the last, all-common group, and
			// lengths 0..r. A table with no common symbols needs at
			// least one local value per nonempty group.
			l := &Left{data: make([]int8, 24*16), sum: make([]int32, 8), m: 8, k: 96, pitch: 96, width: 4}
			for g := range 24 {
				n := (23 - g) % (r + 1)
				if k == 0 {
					n = max(n, 1)
				}
				p.literals += n
				for lane := range 16 {
					v := (lane*37 + g) % max(1, k)
					if lane < n || k == 0 {
						v = k + lane%n
					}
					l.data[g*16+lane] = int8(v)
				}
			}
			x := l.buildBlocks(p, order)
			checkIndex(t, l, x)
			if x.LocalTable() != r {
				t.Fatal("wrong local table length")
			}
		}
	}
}

// Slow independent checker: enumerate every available suffix size and
// explicitly build the common and ephemeral sets for every group.
func bruteSlots(src, order []int8, cap int) int {
	for r := 0; r <= 16; r++ {
		ok := true
		var fixed [256]bool
		for _, v := range order[:cap-r] {
			fixed[uint8(v)] = true
		}
		for i := 0; i < len(src); i += 16 {
			extra := map[int8]bool{}
			for _, v := range src[i : i+16] {
				if !fixed[uint8(v)] {
					extra[v] = true
				}
			}
			if len(extra) > r {
				ok = false
				break
			}
		}
		if ok {
			return r
		}
	}
	panic("16 values always suffice")
}

func TestSharedPrefixMinimum(t *testing.T) {
	rng := rand.New(rand.NewPCG(4637, 186))
	for trial := range 60 {
		l := &Left{data: make([]int8, 2048), m: 8, k: 512, pitch: 512, width: 4, sum: make([]int32, 8)}
		for i := range l.data {
			x := rng.IntN(256)
			if rng.IntN(60) > trial {
				x %= 8 + trial
			}
			l.data[i] = int8(x)
		}
		counts := blockCounts(l.data)
		order := counts.order()
		r := requiredSlots(l.data, order)
		for _, bits := range []int{0, 4, 5, 6, 7} {
			p, err := l.SharedIndex(bits)
			if err != nil {
				t.Fatal(err)
			}
			q, _ := l.BlockIndex(bits)
			if p.Bytes() > q.Bytes() {
				t.Fatal("grew payload")
			}
			if bits != 0 && 1<<bits < len(order) {
				want := bruteSlots(l.data, order, 1<<bits)
				if r[bits] != want || p.LocalTable() != want {
					t.Fatal(bits, want, r[bits], p.LocalTable())
				}
			}
			checkIndex(t, l, p)
		}
	}
}

func TestSharedIndexDirect(t *testing.T) {
	for _, bits := range []int{0, 4, 5, 6, 7} {
		l, _ := PackLeft(make([]int8, 32*64), 32, 64, 4)
		p, e := l.SharedIndex(bits)
		if e != nil || p.LocalTable() != 0 {
			t.Fatal("direct", e)
		}
		checkIndex(t, l, p)
	}
}
