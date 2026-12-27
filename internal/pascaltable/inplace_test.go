package pascaltable

import (
	"math/bits"
	"testing"
)

// Reference implementation generates every new word from its own columns.
func nextMask(x uint64) uint64 {
	y := x + (x & -x)
	return y | ((x^y)>>2)>>bits.TrailingZeros64(x)
}

// Fill only new suffixes. At a join, the old suffix fixed the highest
// old.i-new.i positions. Include them once more in the accumulated
// offset, even if a later subset also selects one of those positions.
// The total number of terms, counting repetitions, never exceeds 31.
func (p *Plan) build(b []int8, w [][4]int16) {
	if len(p.layers) == 0 {
		w[0] = [4]int16{}
		return
	}
	var offset [4]int16
	for k, s := range p.layers {
		mask := low(s.i)
		if k > 0 {
			prev := p.layers[k-1]
			first := s.i + prev.j
			offset = addMask(offset, b, low(prev.i+prev.j)^low(first))
			mask = uint64(1)<<first | low(s.i-1)
		}
		for j := s.skip; j < choose(s.i+s.j, s.i); j++ {
			w[s.start+j] = addMask(offset, b, mask)
			mask = nextMask(mask)
		}
	}
}

func TestInPlaceSchedule(t *testing.T) {
	checked := 0
	for n := 1; n <= 13; n++ {
		for k := 0; k <= n/2; k++ {
			var ends [32]uint8
			var walk func(int, int)
			walk = func(i, prev int) {
				if i <= k {
					for j := prev; j >= i; j-- {
						ends[i] = uint8(j)
						walk(i+1, j)
					}
					ends[i] = 0
					walk(i+1, 0)
					return
				}
				v := Point{Words: 1, Runs: 1, End: ends}
				for a := 1; a <= k; a++ {
					v.Words += choose(a+int(ends[a])-1, a)
					for b := max(a, int(ends[a])+1); b <= n-k; b++ {
						v.Runs += occurrences(n, k, a, b)
					}
				}
				p := Compile(n, k, v)
				if p == nil {
					t.Fatal(n, k, v)
				}
				w, old := make([][4]int16, v.Words+1), make([][4]int16, v.Words)
				ready := make([]bool, v.Words)
				for j := range max(1, p.Seeds()) {
					ready[len(ready)-1-j] = true
				}
				writes, ops := 0, 0
				if !p.Extensions(func(op Extension) bool {
					if op.Add >= op.Remove || op.Remove >= n || op.Count == 0 || op.Dst+op.Count > op.Src || op.Src+op.Count > v.Words {
						t.Fatal(n, k, v, op)
					}
					for j := range op.Count {
						if !ready[op.Src+j] || ready[op.Dst+j] {
							t.Fatal("bad dependency", n, k, v, op)
						}
						ready[op.Dst+j] = true
						writes++
					}
					ops++
					return true
				}) {
					t.Fatal(n, k, v)
				}
				want := 0
				for _, j := range v.End[2:] {
					want += int(j)
				}
				if ops != want || writes+max(1, p.Seeds()) != len(ready) || ops > 0 && p.Extensions(func(Extension) bool { return false }) {
					t.Fatal(ops, writes, n, k, v)
				}
				b := make([]int8, 4*n)
				for j := range n {
					b[j*4], b[j*4+1], b[j*4+2], b[j*4+3] = -128, 127, int8(53*j), int8(j*j-71)
				}
				p.build(b, old)
				for j := range w {
					w[j] = [4]int16{8888, -1111, 222, 0}
				}
				if !p.Build4(w[:v.Words], b) || w[v.Words][0] != 8888 {
					t.Fatal("guard")
				}
				var shift [4]int16
				for lane := range shift {
					shift[lane] = old[0][lane] - w[0][lane]
				}
				for j := range old {
					for lane := range 4 {
						if old[j][lane]-w[j][lane] != shift[lane] {
							t.Fatal("not a common translation", j, lane, n, k, v)
						}
					}
				}
				checked++
			}
			walk(1, n-k)
		}
	}
	t.Log("checked construction on staircases", checked)
}

func TestInPlaceLarge(t *testing.T) {
	for _, s := range [][3]int{{8, 3, 15}, {16, 8, 32}, {20, 7, 8}, {22, 11, 512}, {22, 11, 1024}} {
		n, k, r := s[0], s[1], s[2]
		q := At(Frontier(n, k, uint64(r)), uint64(r))
		p := Compile(n, k, q)
		if p == nil {
			t.Fatal(s)
		}
		ops := 0
		p.Extensions(func(Extension) bool { ops++; return true })
		t.Log("n,k,budget", s, "runs, words, seeds, ranges, endpoints", q.Runs, q.Words, p.Seeds(), ops, q.End[1:k+1])
		w := make([][4]int16, q.Words)
		b := make([]int8, 4*n)
		for j := range b {
			b[j] = int8(39*j + j*j)
		}
		d := make([]int32, 4*choose(n, k))
		if !p.Mul4(d, b, w) {
			t.Fatal(s, q)
		}
		idx := 0
		for z := uint64(1)<<k - 1; z < 1<<n; z = nextMask(z) {
			sums := addMask([4]int16{}, b, z)
			for lane := range 4 {
				if d[4*idx+lane] != int32(sums[lane]) {
					t.Fatal(s, idx, lane)
				}
			}
			idx++
		}
		if idx*4 != len(d) {
			t.Fatal("incomplete")
		}
		if n <= 16 && testing.AllocsPerRun(10, func() { p.Mul4(d, b, w) }) != 0 {
			t.Fatal("product allocated")
		}
	}
}
