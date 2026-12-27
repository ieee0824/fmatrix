//go:build !armprobe

package indexpanel

import (
	"math/rand"
	"slices"
	"testing"
)

// Use a separate bipartite matching decision with one vertex per item.
// Do not assume the placements are contiguous or in input order.
func stripMatch(q []int, limit, step, end int) bool {
	owner := make([]int, end)
	var augment func(int, []bool) bool
	augment = func(g int, visited []bool) bool {
		for v := step * g; v < min(end, step*g+limit); v++ {
			if visited[v] {
				continue
			}
			visited[v] = true
			if owner[v] == 0 || augment(owner[v]-1, visited) {
				owner[v] = g + 1
				return true
			}
		}
		return false
	}
	for g, n := range q {
		for range n {
			if !augment(g, make([]bool, end)) {
				return false
			}
		}
	}
	return true
}

func TestStripStep(t *testing.T) {
	cases := 0
	for limit := 1; limit <= 5; limit++ {
		for g := 1; g <= 5; g++ {
			q := make([]int, g)
			var visit func(int)
			visit = func(at int) {
				if at < g {
					for n := 1; n <= limit; n++ {
						q[at] = n
						visit(at + 1)
					}
					return
				}
				p := stripStep(q, limit)
				end := 0
				for j, n := range q {
					end = max(j*p, end) + n
				}
				if !stripMatch(q, limit, p, end) || stripMatch(q, limit, p, end-1) {
					t.Fatal(q, limit, p, end)
				}
				for step := 0; step <= limit; step++ {
					if stripMatch(q, limit, step, g*limit) != (step >= p) || stripMatch(q, limit, step, end-1) {
						t.Fatal("pitch/width", q, limit, p, step, end)
					}
				}
				cases++
			}
			visit(0)
		}
	}
	t.Log(cases, "positive demand lists")
}

func TestStripWindows(t *testing.T) {
	r := rand.New(rand.NewSource(3399))
	for trial := range 5000 {
		var q [16]int
		total := 0
		for i := range q {
			q[i] = 1 + r.Intn(256)
			if trial == 0 {
				q[i] = 1
			}
			if trial == 1 {
				q[i] = 256
			}
			total += q[i]
		}
		best := 4096
		for _, mode := range []StripMode{StripRoom, StripPeak, StripTight, StripWeave} {
			v := stripChoose(q[:], mode)
			if v.end > best || v.end < total {
				t.Fatal(trial, mode, v.end, best, total)
			}
			best = v.end
			prev := 0
			var seen [16]bool
			for j, g := range v.ids {
				start := j*v.step + int(v.offsets[j])
				if seen[g] || start < prev || int(v.offsets[j])+q[g] > 256 || start+q[g] > v.end {
					t.Fatal(trial, mode, q, v)
				}
				seen[g] = true
				prev = start + q[g]
			}
		}
	}
}

func TestStrips(t *testing.T) {
	rng := rand.New(rand.NewSource(2627))
	for _, m := range []int{1, 7, 256, 257, 521} {
		for typ := range 4 {
			a := make([]int8, m*128)
			for i := range m {
				for j := range 128 {
					switch typ {
					case 0: // zero
					case 1:
						a[128*i+j] = 1
					case 2:
						a[128*i+j] = int8(i >> (j % 16) & 1)
					case 3:
						x := rng.Intn(1 + (13*(j/8))%256)
						a[128*i+j] = int8(x >> (j % 8) & 1)
					}
				}
			}
			for mode := StripRoom; mode <= StripPair; mode++ {
				p, err := PackStrips(a, m, 128, mode)
				if err != nil {
					t.Fatal(m, typ, mode, err)
				}
				if p.Groups() == 8 && mode != StripPair || mode == StripPair &&
					(typ < 2 || m <= 256) && p.Groups() != 8 || mode == StripPair && typ == 2 &&
					m > 256 && p.Groups() != 16 {
					t.Fatal("pair fallback", m, typ, mode)
				}
				if p.Bytes() <= m*p.Groups() || p.WorkLen4() > 2*(4096+64) {
					t.Fatal("length")
				}
				orig := slices.Clone(p.data)
				dst := make([]int32, 4*m+1)
				b := make([]int8, 512)
				scratch := make([]uint32, p.WorkLen4()+2)
				for trial := range 3 {
					for j := range b {
						b[j] = int8(rng.Intn(256) - 128)
					}
					if trial == 0 {
						for j := range b {
							b[j] = []int8{-128, 127, -1, 1}[j%4]
						}
					}
					want := make([]int32, 4*m)
					for i, x := range a {
						if x == 0 {
							continue
						}
						for c := range 4 {
							want[i/128*4+c] += int32(b[i%128*4+c])
						}
					}
					for j := range scratch {
						scratch[j] = 0xa5697321
					}
					for i, v := range want {
						dst[i] = ^v
					}
					dst[4*m] = 444333
					first := trial & 1
					w := scratch[first : first+p.WorkLen4()]
					if err := p.Mul4(dst[:4*m], b, w); err != nil || !slices.Equal(want, dst[:4*m]) ||
						!slices.Equal(p.data, orig) || dst[4*m] != 444333 || scratch[first+p.WorkLen4()] != 0xa5697321 ||
						first != 0 && scratch[0] != 0xa5697321 {
						t.Fatal(m, typ, mode, trial, err)
					}
				}
				if x := testing.AllocsPerRun(3, func() { _ = p.Mul4(dst[:4*m], b, scratch) }); x != 0 {
					t.Fatal(x)
				}
				if p.Mul4(dst, b, scratch) != ErrShape || p.Mul4(dst[:4*m], b[:511], scratch) != ErrShape ||
					p.Mul4(dst[:4*m], b, scratch[:p.WorkLen4()-1]) != ErrShape {
					t.Fatal("shape")
				}
			}
		}
	}
}

func TestStripBadInputs(t *testing.T) {
	var p *StripPlan
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	a := make([]int8, 128)
	for _, v := range []struct {
		m, k int
		mode StripMode
	}{{0, 128, 0}, {1, 127, 0}, {1, 128, 255}, {2, 128, 0}} {
		if _, err := PackStrips(a, v.m, v.k, v.mode); err != ErrShape {
			t.Fatal(v)
		}
	}
	for _, n := range []int8{-128, -1, 2, 127} {
		a[127] = n
		if _, err := PackStrips(a, 1, 128, StripPair); err != ErrShape {
			t.Fatal(n)
		}
	}
}
