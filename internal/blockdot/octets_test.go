//go:build chainbench || armprobe

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Independent bit-by-bit reader. Crosses both 32-bit boundaries of
// the 96-bit index data without using the packing shifts.
func decodeOctets(t *testing.T, q *Octets4) []uint32 {
	t.Helper()
	p := q.p
	if q.mode < Index16 {
		return slices.Clone(p.sparse)
	}
	width := 16
	if q.mode == Index12 {
		width = 12
	}
	var result []uint32
	in, extra := p.sparse, p.outside
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		for ; n >= 8; n -= 8 {
			for j := range 8 {
				var pos uint32
				for k := range width {
					bit := j*width + k
					pos |= (in[4+bit/32] >> (bit % 32) & 1) << k
				}
				pair := (in[j/2] >> ((j % 2) * 16)) & 65535
				result = append(result, pos<<20|pair)
			}
			in = in[4+width/4:]
		}
		result = append(result, in[:n]...)
		in = in[n:]
	}
	if len(in)+len(extra) != 0 || len(result) != q.Records() {
		t.Fatal("cursor")
	}
	return result
}

func TestOctetBitPositions(t *testing.T) {
	for v := range 4096 {
		var a [8]uint32
		for j := range a {
			a[j] = uint32((v+j*997)&4095)<<20 | uint32((v+73*j)*17&65535)
		}
		for _, mode := range []int{Index16, Index12} {
			p := &Patch4{Slice4: Slice4{desc: []uint32{8}, sparse: slices.Clone(a[:])}}
			packOctets(p, 1, mode == Index12)
			q := &Octets4{p: p, mode: mode, records: 8, groups: 1}
			if !slices.Equal(decodeOctets(t, q), a[:]) {
				t.Fatal(v, mode)
			}
		}
	}
}

func TestOctetStorage(t *testing.T) {
	rng := rand.New(rand.NewPCG(84318, 5747))
	const m = 9
	for _, k := range []int{1, 31, 1009, 8192, 8193, 16407, 32767} {
		a := make([]int8, m*k)
		for i := range a {
			if i/k == 3 && i%k%97 < 37 || rng.IntN(8) == 0 {
				a[i] = int8(rng.Uint32()) | 1
			}
		}
		base, err := PackChain4(a, m, k, false, false)
		if err != nil {
			t.Fatal(err)
		}
		for mode := Words4; mode <= Index12; mode++ {
			q, err := PackOctets4(a, m, k, mode)
			if err != nil || !slices.Equal(decodeOctets(t, q), base.sparse) ||
				!slices.Equal(q.p.dense, base.dense) || !slices.Equal(q.p.desc, base.desc) ||
				!slices.Equal(q.p.outside, base.outside) {
				t.Fatal(k, mode, err)
			}
			size := base.Bytes()
			if mode == Index12 {
				size -= 4 * q.Groups()
			}
			if q.Bytes() != size || q.WorkLen4() != base.WorkLen4() || q.Groups() > q.Records()/8 {
				t.Fatal(k, mode)
			}
		}
	}
	for _, mode := range []int{-1, RightPaired8 + 1} {
		if q, err := PackOctets4([]int8{1}, 1, 1, mode); q != nil || err != ErrShape {
			t.Fatal(mode)
		}
	}
}

func TestOctetsDoNotBorrowFromNextRow(t *testing.T) {
	const m, k = 73, 512
	for _, n := range []int{7, 8, 9, 15, 16, 17} {
		a := make([]int8, m*k)
		for i := range m {
			for j := range n {
				a[i*k+29*j] = int8(i+j) | 1
			}
		}
		p, err := PackOctets4(a, m, k, Words8)
		if err != nil {
			t.Fatal(err)
		}
		q, err := PackOctets4(a, m, k, Index12)
		if err != nil || q.Groups() != m*(n/8) || q.Records() != m*n || q.Bytes() != p.Bytes()-4*m*(n/8) {
			t.Fatal(n, err)
		}
		if !slices.Equal(decodeOctets(t, q), p.p.sparse) {
			t.Fatal("crossed row", n)
		}
	}
}
