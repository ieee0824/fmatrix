package rowspan

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

type chainScore struct{ ins, bytes, count int }

// Score the actual row types directly. No transformed costs or reduced states.
func directChain(groups, count, outside int) chainScore {
	if count == 0 && outside == 0 {
		return chainScore{16, 0, 0}
	}
	s := chainScore{27 + 54*groups + 38*(outside/4) + 11*(outside%4), 16*groups + 4*outside, count}
	if count > 0 {
		s.ins += 7*(count-1) - 1
		s.bytes += 4 * (count - 1)
		if outside > 0 {
			s.ins += 13
			s.bytes += 4
		}
	}
	return s
}

func preferable(a, b chainScore, obj Objective) bool {
	if obj == Loops && a.ins != b.ins {
		return a.ins < b.ins
	}
	if a.bytes != b.bytes {
		return a.bytes < b.bytes
	}
	if a.ins != b.ins {
		return a.ins < b.ins
	}
	return a.count < b.count
}

func auditChain(t *testing.T, chain Chain, mask []uint32, width, step int) chainScore {
	t.Helper()
	full := (width + 7) &^ 7
	last, groups, e := 0, 0, 0
	addGap := func(end int) {
		for i := last; i < end; i++ {
			e += int(mask[i/32] >> uint(i%32) & 1)
		}
	}
	for _, r := range chain.Ranges {
		if r.Start < last || r.Start%step != 0 || r.End <= r.Start || (r.End-r.Start)%8 != 0 || r.End > full {
			t.Fatalf("bad interval for width %d, step %d: %+v", width, step, chain)
		}
		addGap(r.Start)
		groups += (r.End - r.Start) / 8
		last = r.End
	}
	addGap(full)
	actual := directChain(groups, len(chain.Ranges), e)
	if e != chain.Exceptions || chain.Payload != actual.bytes || chain.Instructions != actual.ins {
		t.Fatalf("wrong traceback %d/%d mask %x: %+v actual %+v outside %d", width, step, mask, chain, actual, e)
	}
	return actual
}

// Enumerate every legal first start/end, then recursively every suffix.
// Touching ranges and windows containing no useful slot are included.
func enumerateChain(width, step int, mask uint64) (best [2]chainScore) {
	total := bits.OnesCount64(mask)
	base := directChain(0, 0, total)
	best[0], best[1] = base, base
	var walk func(int, int, int, int)
	walk = func(at, groups, runs, outside int) {
		for i := at; i+8 <= (width+7)&^7; i += step {
			for j := i + 8; j <= (width+7)&^7; j += 8 {
				e := outside - bits.OnesCount64((mask>>uint(i))&((uint64(1)<<uint(j-i))-1))
				g := groups + (j-i)/8
				s := directChain(g, runs+1, e)
				for obj := range best {
					if preferable(s, best[obj], Objective(obj)) {
						best[obj] = s
					}
				}
				walk(j, g, runs+1, e)
			}
		}
	}
	walk(0, 0, 0, total)
	return
}

func TestChainEnumeration(t *testing.T) {
	var solver ChainSolver
	cases := 0
	check := func(n int, w uint64) {
		mask := []uint32{uint32(w), uint32(w >> 32)}
		mask = mask[:(n+31)/32]
		for _, step := range []int{1, 2} {
			for obj, want := range enumerateChain(n, step, w) {
				a, err := solver.Select(n, step, mask, Objective(obj))
				if err != nil {
					t.Fatal(err)
				}
				if got := auditChain(t, a, mask, n, step); got != want {
					t.Fatalf("width %d step %d obj %d mask %x got %+v want %+v", n, step, obj, w, a, want)
				}
				cases++
			}
		}
	}
	for n := 1; n <= 16; n++ {
		for w := uint64(0); w < 1<<uint(n); w++ {
			check(n, w)
		}
	}
	rng := rand.New(rand.NewPCG(4357927, 1370077))
	for n := 17; n <= 48; n++ {
		for i := 0; i < 128; i++ {
			w := rng.Uint64()
			switch i % 4 {
			case 1:
				w &= rng.Uint64()
			case 2:
				w |= rng.Uint64()
			case 3:
				w |= w>>1 | w>>2
			}
			check(n, w&(1<<uint(n)-1))
		}
	}
	check(48, 0x00ff00ff00ff)
	t.Log(cases, "optima checked")
}

func TestChainLimits(t *testing.T) {
	var s ChainSolver
	var m [128]uint32
	for i := range m {
		m[i] = 0x00ff00ff
	}
	for _, step := range []int{1, 2} {
		for _, obj := range []Objective{Bytes, Loops} {
			r, err := s.Select(4096, step, m[:], obj)
			if err != nil || len(r.Ranges) != 256 || r.Exceptions != 0 {
				t.Fatal(r, err)
			}
			auditChain(t, r, m[:], 4096, step)
			for j, u := range r.Ranges {
				if u != (Run{16 * j, 16*j + 8}) {
					t.Fatal(j, u)
				}
			}
		}
	}
	if testing.AllocsPerRun(10, func() { _, _ = s.Select(4096, 1, m[:], Loops) }) != 0 {
		t.Fatal("selection allocated")
	}
	for _, a := range []struct {
		n, step int
		words   []uint32
		obj     Objective
	}{
		{0, 1, nil, Loops}, {4097, 2, m[:], Bytes}, {2, 1, []uint32{4}, Bytes}, {32, 1, nil, Bytes},
		{1, 0, m[:1], Loops}, {32, 3, m[:1], Loops}, {32, 2, m[:1], 2}, {32, 2, m[:2], Loops},
	} {
		if _, err := s.Select(a.n, a.step, a.words, a.obj); err != ErrInput {
			t.Fatal(a, err)
		}
	}
	if _, err := (*ChainSolver)(nil).Select(32, 1, m[:1], Loops); err != ErrInput {
		t.Fatal("nil solver")
	}
}

func TestChainWide(t *testing.T) {
	var s ChainSolver
	rng := rand.New(rand.NewPCG(84761, 7113))
	for i := 0; i < 2048; i++ {
		n := rng.IntN(4096) + 1
		mask := make([]uint32, (n+31)/32)
		for j := range mask {
			switch rng.IntN(5) {
			case 0:
				mask[j] = ^uint32(0)
			case 1:
				mask[j] = 0
			default:
				mask[j] = rng.Uint32()
			}
		}
		if n%32 != 0 {
			mask[len(mask)-1] &= 1<<uint(n%32) - 1
		}
		step := i%2 + 1
		for _, obj := range []Objective{Loops, Bytes} {
			chain, err := s.Select(n, step, mask, obj)
			if err != nil {
				t.Fatal(err)
			}
			got := auditChain(t, chain, mask, n, step)
			for _, prior := range []Objective{Loops, Bytes} {
				q, err := SelectMask(n, step, mask, prior)
				if err != nil {
					t.Fatal(err)
				}
				runs := 0
				if q.Length != 0 {
					runs++
				}
				if q.Length2 != 0 {
					runs++
				}
				other := directChain((q.Length+q.Length2)/8, runs, q.Exceptions)
				if preferable(other, got, obj) {
					t.Fatal("two-range beat optimum", n, step, obj, chain, other)
				}
			}
		}
	}
}
