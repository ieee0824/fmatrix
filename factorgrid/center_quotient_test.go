package factorgrid

import (
	"encoding/binary"
	"math/bits"
	"testing"
)

// Use whole physical column vectors as exact strings. This oracle
// knows nothing about intersection-count states.
func slowCenterClasses(e centerExample) (adds, muls, reverse int) {
	matrix := e.dense()
	n := len(e.y)
	live, xs, seen := make([]bool, n), []int{}, make(map[uint64]bool)
	for i, x := range e.x {
		nz := false
		for j, v := range matrix[i*n : (i+1)*n] {
			if v != 0 {
				live[j] = true
				nz = true
			}
		}
		if nz {
			reverse++
		}
		if seen[x] {
			continue
		}
		seen[x] = true
		xs = append(xs, i)
		if nz {
			adds--
			reverse--
		}
	}
	for _, v := range live {
		if v {
			adds++
		}
	}
	var visit func([]int)
	visit = func(ii []int) {
		if len(ii) == 1 {
			values := make(map[int64]bool)
			for _, v := range matrix[ii[0]*n : (ii[0]+1)*n] {
				if v != 0 && v != 1 {
					values[v] = true
				}
			}
			muls += len(values)
			return
		}
		var different uint64
		for _, i := range ii {
			different |= e.x[ii[0]] ^ e.x[i]
		}
		bit := bits.TrailingZeros64(different)
		var parts [2][]int
		for _, i := range ii {
			k := int(e.x[i] >> bit & 1)
			parts[k] = append(parts[k], i)
		}
		signatures := make(map[string]bool)
		for j := range n {
			var key []byte
			var active [2]bool
			for k, part := range parts {
				for _, i := range part {
					a := matrix[i*n+j]
					key = binary.LittleEndian.AppendUint64(key, uint64(a))
					if a != 0 {
						active[k] = true
					}
				}
			}
			if active[0] && active[1] {
				signatures[string(key)] = true
			}
		}
		adds += len(signatures)
		reverse += len(signatures)
		visit(parts[0])
		visit(parts[1])
	}
	visit(xs)
	return
}

func TestCenterQuotient(t *testing.T) {
	samples := append(centerSamples(314), centerMixed())
	for i, e := range samples {
		for trial := range 2 {
			if trial == 1 {
				for j := range e.f {
					e.f[j] = []int64{1, 0, 0, -1, 7, 1, -1 << 63}[j%7]
				}
			}
			p := e.compile(t, CenterQuotient)
			q := e.compile(t, CenterPrefix)
			a, b := p.Stats(), q.Stats()
			sum, prod, tr := slowCenterClasses(e)
			if a.Multiplies != prod || a.Additions != sum || p.TransposeStats().Additions != tr ||
				a.Multiplies > b.Multiplies || a.Additions > b.Additions {
				t.Fatal(i, a, b, sum, prod, tr, p.TransposeStats())
			}
			l := p.Compiled()
			l.Visits--
			if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, CenterQuotient, l); err != ErrCenterLimit {
				t.Fatal("limit", l, err)
			}
		}
	}
}
func TestCenterValueTies(t *testing.T) {
	e := centerExample{[]uint64{0, 3}, []uint64{2, 3}, 0, 0, []int64{1, 1, 0}}
	direct, cut, quotient := e.compile(t, CenterDirect), e.compile(t, CenterCut), e.compile(t, CenterQuotient)
	if direct.Stats().Additions != 1 || cut.CutPrice() != 5 || quotient.Stats().Additions != 1 {
		t.Fatal(direct.Stats(), cut.CutPrice(), quotient.Stats())
	}
	// The ordinary cut price can fall while the live arithmetic rises.
	s := cut.Stats()
	if s.Additions+s.Multiplies <= 1 {
		t.Fatal(s)
	}
}
