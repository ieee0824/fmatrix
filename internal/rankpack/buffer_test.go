package rankpack

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestFreeCountSubsets(t *testing.T) {
	// Enumerate all groups directly, then mark every subset containing
	// any such group. No recurrence, nearest-neighbor or greedy rule.
	const slots = 11
	var profiles int
	check := func(limits []uint32) {
		profiles++
		var contains [1 << slots]bool
		var want [slots]uint64
		for mask := uint(1); mask < 1<<slots; mask++ {
			n := bits.OnesCount(mask)
			if n == len(limits)+1 {
				first := bits.TrailingZeros(mask)
				rest := mask & (mask - 1)
				contains[mask] = true
				for _, d := range limits {
					if uint32(bits.TrailingZeros(rest)-first) > d {
						contains[mask] = false
						break
					}
					rest &= rest - 1
				}
			} else if n > len(limits)+1 {
				for rest := mask; rest != 0; rest &= rest - 1 {
					if contains[mask^(rest&-rest)] {
						contains[mask] = true
						break
					}
				}
			}
			if !contains[mask] {
				w := bits.Len(mask) - 1
				want[w] = max(want[w], uint64(n))
			}
		}
		for w := range want {
			if w > 0 {
				want[w] = max(want[w-1], want[w])
			}
			if got := FreeCount(limits, uint32(w)); got != want[w] {
				t.Fatalf("limits=%v width=%d got=%d want=%d", limits, w, got, want[w])
			}
		}
	}
	var visit func([]uint32, uint32)
	visit = func(limits []uint32, low uint32) {
		if len(limits) != 0 {
			check(limits)
		}
		if len(limits) < 5 {
			for d := low; d <= 8; d++ {
				visit(append(limits, d), d)
			}
		}
	}
	visit(nil, 0)
	if profiles != 2001 {
		t.Fatal(profiles)
	}
}

func TestFreeCountBase8(t *testing.T) {
	limits := []uint32{63, 127, 127, 255, 255, 255, 255}
	// From n=5 onward minimum spans repeat every seven terms with
	// increment 256. Check every residue, including at the uint32 limit.
	for _, block := range []uint32{0, 1, 2, 15, math.MaxUint32 / 256} {
		for r := uint32(0); r < 256; r++ {
			w := 256*block + r
			want := uint64(7*block + 4)
			for _, first := range []uint32{4, 5, 6, 70, 133, 134, 198} {
				if r >= first {
					want++
				}
			}
			if w < 4 {
				want = uint64(w + 1)
			}
			if got := FreeCount(limits, w); got != want {
				t.Fatalf("width=%d got=%d want=%d", w, got, want)
			}
		}
	}
}

func TestFreeCountPeriod(t *testing.T) {
	// Compare to an unaccelerated recurrence, including tied ratios and
	// profiles in which many short steps are dominated.
	rng := rand.New(rand.NewPCG(4251, 17))
	for range 512 {
		h := 1 + rng.IntN(16)
		limits := make([]uint32, h)
		p := 1
		for i := range limits {
			d := uint32(i + 1)
			if i != 0 {
				d = max(d, limits[i-1])
			}
			limits[i] = d + rng.Uint32N(6)
			if (limits[i]+1)*uint32(p) < (limits[p-1]+1)*uint32(i+1) {
				p = i + 1
			}
		}
		spans := make([]uint32, h*h+4*h+1)
		for n := 1; n < len(spans); n++ {
			if n <= h {
				spans[n] = uint32(n - 1)
			} else {
				x := uint32(math.MaxUint32)
				for j, d := range limits {
					x = min(x, spans[n-j-1]+d+1)
				}
				spans[n] = x
			}
			if n > p*h && spans[n]-spans[n-p] != limits[p-1]+1 {
				t.Fatalf("period: limits=%v p=%d n=%d", limits, p, n)
			}
			if n > h && (n%h == 0 || n == p*h+1) {
				for off := uint32(0); off <= 1; off++ {
					if got := FreeCount(limits, spans[n]-off); got != uint64(n)-uint64(off) {
						t.Fatalf("limits=%v n=%d offset=%d got=%d", limits, n, off, got)
					}
				}
			}
		}
	}
}

func TestFreeCountSharpPeriodStart(t *testing.T) {
	// h=p+1. Covering (p-1)*h exactly requires p-1 copies of h.
	// Any overshoot costs more. At n=p*(h-1), one term before the
	// guarantee, T(n+p) is exactly one less than T(n)+limits[p-1]+1.
	for p := uint32(2); p <= 64; p++ {
		h := p + 1
		limits := make([]uint32, h)
		for i := range p {
			limits[i] = p*h - 1
		}
		limits[p] = h * h
		n := p * (h - 1)
		base := p*p*p - 1
		for i, span := range []uint32{base, base + p*h - 1} {
			for off := uint32(0); off <= 1; off++ {
				want := uint64(n + uint32(i)*p - off)
				if got := FreeCount(limits, span-off); got != want {
					t.Fatalf("p=%d width=%d got=%d want=%d", p, span-off, got, want)
				}
			}
		}
	}
}

func TestFreeCountEdges(t *testing.T) {
	const top = math.MaxUint32
	for _, tc := range []struct {
		limits []uint32
		want   uint64
	}{
		{nil, 0},
		{[]uint32{0}, 1 << 32},
		{[]uint32{1, 1, top}, 1 << 32},
		{[]uint32{1}, 1 << 31},
		{[]uint32{top}, 1},
		{[]uint32{top - 1, top}, 2},
	} {
		if got := FreeCount(tc.limits, top); got != tc.want {
			t.Fatalf("limits=%v got=%d want=%d", tc.limits, got, tc.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("decreasing limits accepted")
		}
	}()
	FreeCount([]uint32{7, 3}, 0)
}
