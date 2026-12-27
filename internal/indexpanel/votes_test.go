//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && votesprobe)

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/coindex"
)

func checkVotes(t *testing.T, a []int8, m, k int, mode coindex.VoteMode) *VotePlan {
	t.Helper()
	original := slices.Clone(a)
	p, err := PackVotes(a, m, k, mode)
	if err != nil || !slices.Equal(original, a) {
		t.Fatal("preparation", err)
	}
	return checkVoteProduct(t, p, original, m, k, int(mode))
}

func checkVoteProduct(t *testing.T, p *VotePlan, original []int8, m, k, mode int) *VotePlan {
	t.Helper()
	if p.Bytes() != p.base.Bytes()+4*len(p.fix) || p.WorkLen4() != p.base.WorkLen4() {
		t.Fatal("size")
	}
	saved, data := slices.Clone(p.fix), slices.Clone(p.base.data)
	seen := make(map[uint32]bool)
	if len(p.fix) != 0 {
		for i, x := range p.fix[1:] {
			if seen[x] || int(x>>8) >= m || int(x&255) >= k || (original[int(x>>8)*k+int(x&255)] == 1) != (i < int(p.fix[0])) {
				t.Fatal("patch")
			}
			seen[x] = true
		}
	}
	arena := make([]uint32, p.WorkLen4()+1)
	out := make([]int32, 4*m+1)
	rhs := make([]int8, k*4+1)
	for d := 0; d < 4; d++ {
		b := rhs[d%2 : d%2+k*4]
		for i := range b {
			b[i] = [4]int8{-128, 127, int8(i*31 - i/7), int8((i%2)*255 - 128)}[d]
		}
		prev := slices.Clone(b)
		for j := range out {
			out[j] = 0x1234
		}
		for j := range arena {
			arena[j] = 0xbebefeed
		}
		dst, w := out[:4*m], arena[:len(arena)-1]
		if testing.AllocsPerRun(1, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("shape")
			}
		}) != 0 {
			t.Fatal("allocation")
		}
		if out[len(dst)] != 0x1234 || arena[len(w)] != 0xbebefeed || !slices.Equal(b, prev) ||
			!slices.Equal(saved, p.fix) || !slices.Equal(data, p.base.data) {
			t.Fatal("write outside output")
		}
		for i := range m {
			var expected [4]int32
			for j, x := range original[k*i : k*(i+1)] {
				for z := range expected {
					expected[z] += int32(x) * int32(b[4*j+z])
				}
			}
			if !slices.Equal(dst[4*i:4*(i+1)], expected[:]) {
				t.Fatalf("mode=%d row=%d got=%v expected=%v", mode, i, dst[4*i:4*(i+1)], expected)
			}
		}
		if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[1:], w) != ErrShape || p.Mul4(dst, b, w[1:]) != ErrShape {
			t.Fatal("shape")
		}
	}
	return p
}

func TestVotesProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(20261228, 47))
	for _, m := range []int{1, 11, 259, 1021} {
		for _, k := range []int{8, 24, 128} {
			a := make([]int8, m*k)
			for mode := coindex.VotesPrice; mode <= coindex.VotesUpper; mode++ {
				if mode != coindex.VotesPrice {
					for j := range a {
						if j%k%13 < 9 {
							a[j] = int8(r.IntN(2))
						}
					}
				}
				checkVotes(t, a, m, k, mode)
			}
		}
	}
}

func TestVotesBothSigns(t *testing.T) {
	// All 256 eight-bit cores. A ninth bit is almost the parity.
	// Vary positive/negative counts including one empty half.
	const m, k = 4096, 16
	for _, leading := range []bool{false, true} {
		for mode := 1; mode <= 3; mode++ {
			a := make([]int8, m*k)
			for i := range m {
				for j := range 8 {
					col := j
					if leading {
						col += 8
					}
					a[k*i+col] = int8(i >> j & 1)
				}
				pos := 12
				if leading {
					pos = 3
				}
				bit := int8(bits.OnesCount8(byte(i)) & 1)
				if i == 0 && mode&1 != 0 || i == 1 && mode&2 != 0 {
					bit ^= 1
				}
				a[i*k+pos] = bit
			}
			kind := coindex.VotesRight4
			if leading {
				kind = coindex.VotesLeft4
			}
			p := checkVotes(t, a, m, k, kind)
			if p.base.Groups() != 1 || p.Corrections() != bits.OnesCount(uint(mode)) || p.fix[0] != uint32(mode&1) {
				t.Fatal("conditional bit", p.base.Groups(), p.Corrections(), mode)
			}
		}
	}
}

func TestVotesInvalid(t *testing.T) {
	if (*VotePlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil plan")
	}
	a := make([]int8, 128)
	for _, x := range []int8{-1, 2, 127, -128} {
		a[0] = x
		if _, err := PackVotes(a, 1, 128, coindex.VotesSingle); err != ErrShape {
			t.Fatal(x)
		}
	}
	a[0] = 0
	for _, v := range [][2]int{{0, 128}, {2, 128}, {1, 127}, {1, 136}, {1, 0}, {16385, 128}} {
		if _, err := PackVotes(a, v[0], v[1], coindex.VotesSingle); err != ErrShape {
			t.Fatal(v)
		}
	}
	if _, err := PackVotes(a, 1, 128, coindex.VotesUpper+1); err != ErrShape {
		t.Fatal("mode")
	}
}
