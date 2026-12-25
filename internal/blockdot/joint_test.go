//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// Ternary set cover. For each ternary mask (zero, -128, 127) delete any
// one term or all terms in any legal interval. Residual masks are smaller
// integers. No assumptions on the order, overlap or placement of windows.
func jointCover(k int, pow []int) [][3]int {
	d := make([][3]int, pow[k])
	for m := 1; m < len(d); m++ {
		want := [3]int{3 * k, 3 * k, 3 * k}
		for i := range k {
			v := m / pow[i] % 3
			if v != 0 {
				r := m - v*pow[i]
				for q, tail := range d[r] {
					cost := 3 + tail
					if q == v {
						cost--
					}
					want[q] = min(want[q], cost)
				}
			}
			for width := 4; i+width <= k; width += 4 {
				r := m%pow[i] + m/pow[i+width]*pow[i+width]
				if r < m {
					for q, tail := range d[r] {
						want[q] = min(want[q], 4+width+tail)
					}
				}
			}
		}
		d[m] = want
	}
	return d
}

func TestJointCover(t *testing.T) {
	full := os.Getenv("FMATRIX_JOINT_EXHAUSTIVE") == "1"
	limit := 9
	if full {
		limit = 12
	}
	pow := []int{1}
	for range limit {
		pow = append(pow, pow[len(pow)-1]*3)
	}
	values := [...]int8{0, -128, 127}
	total, beatsMode, beatsRemaining, beatsBoth := 0, 0, 0, 0
	for k := 1; k <= limit; k++ {
		s := jointScratch{make([]uint16, 0, k), make([]uint16, k)}
		row := make([]int8, k)
		for m, costs := range jointCover(k, pow) {
			for i := range row {
				row[i] = values[m/pow[i]%3]
			}
			s.load(row)
			var bound [256]int
			base := jointDP(row, s.pos, nil, 0, &bound)
			for j, v := range values {
				if jointDP(row, s.pos, nil, v, nil) != costs[j] || base-costs[j] > bound[uint8(v)] {
					t.Fatal("price or bound", row, j, costs)
				}
			}
			var got [4]int
			var exact jointChoice
			for rule := JointWindows; rule <= JointExact; rule++ {
				choice := s.choose(row, rule)
				var size jointSize
				s.count(row, choice.common, &size)
				if size.bytes() != int64(choice.cost) {
					t.Fatal("path", row, rule, choice, size)
				}
				got[rule] = choice.cost
				if rule == JointExact {
					exact = choice
				}
			}
			for _, rule := range [...]JointRule{JointState, JointAuto} {
				if alternative := s.choose(row, rule); alternative != exact {
					t.Fatal("different optimal choice", row, rule, alternative, exact)
				}
			}
			opt := min(costs[0], costs[1], costs[2])
			if got[JointWindows] != costs[0] || got[JointExact] != opt ||
				got[JointMode] < opt || got[JointMode] > base ||
				got[JointResidual] < opt || got[JointResidual] > base {
				t.Fatal("cover", row, got, costs)
			}
			if opt < got[JointMode] {
				beatsMode++
			}
			if opt < got[JointResidual] {
				beatsRemaining++
			}
			if opt < min(got[JointMode], got[JointResidual]) {
				beatsBoth++
			}
			total++
		}
	}
	if full && (total != 797160 || beatsMode == 0 || beatsRemaining == 0) {
		t.Fatal(total, beatsMode, beatsRemaining)
	}
	t.Log(total, "covers", beatsMode, "better than original mode", beatsRemaining, "better than residual", beatsBoth, "better than both")
}

func jointReference(a, b []int8, m, k int) []int32 {
	dst := make([]int32, 4*m)
	for i := range m {
		for j := range k {
			for d := range 4 {
				dst[4*i+d] += int32(a[i*k+j]) * int32(b[4*j+d])
			}
		}
	}
	return dst
}

func jointCases(t *testing.T, f func([]int8, []int8, int, int)) {
	t.Helper()
	rng := rand.New(rand.NewPCG(281, 582))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 9, 11, 13, 16, 28, 31, 32, 63, 128, 257, 511, 1028, 4097, 65535, 65536, 65537, 65539, 65540, 131068, 131071} {
		m := 9
		a := make([]int8, m*k)
		b := make([]int8, 4*k)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for j := range k {
			a[k+j] = -128
			a[2*k+j] = 127
			a[3*k+j] = int8(rng.Uint32())
			if j%4 == 0 {
				a[4*k+j] = -128
			}
			if j%251 == 0 {
				a[5*k+j] = -1
			} else if j%331 == 0 {
				a[5*k+j] = 93
			}
			if j%32 >= 26 {
				a[6*k+j] = int8(89*j + 37)
			} else if j%7 == 2 {
				a[6*k+j] = -9
			}
			if j%3 == 0 {
				a[7*k+j] = 110
			}
			if rng.IntN(16) == 1 {
				a[8*k+j] = int8(rng.Uint32())
			}
		}
		f(a, b, m, k)
		if k >= 65535 {
			for i := range b {
				b[i] = -128
			}
			f(a, b, m, k)
		}
	}
}

func checkJointRepack(t *testing.T, a []int8, p *Joint4) {
	t.Helper()
	for _, rule := range [...]JointRule{JointState, JointAuto} {
		q, err := PackJoint4(a, p.m, p.k, rule)
		if err != nil || !slices.Equal(q.headers, p.headers) || !slices.Equal(q.spans, p.spans) ||
			!slices.Equal(q.quads, p.quads) || !slices.Equal(q.col, p.col) || !slices.Equal(q.val, p.val) {
			t.Fatal("changed joint stream", p.m, p.k, rule, err)
		}
	}
}

func TestJointProducts(t *testing.T) {
	jointCases(t, func(a, b []int8, m, k int) {
		want := jointReference(a, b, m, k)
		ref, _ := PackFlexSpan4(a, m, k, FlexFreeRun)
		group, _ := PackModal4(a, m, k, ModalBytes)
		var sizes [4]int
		for rule := JointWindows; rule <= JointExact; rule++ {
			p, err := PackJoint4(a, m, k, rule)
			if err != nil || p.WorkLen4() != 0 {
				t.Fatal(k, rule, err)
			}
			dst := make([]int32, len(want)+2)
			for i := range dst {
				dst[i] = 345
			}
			if err := p.MulGo4(dst[1:len(dst)-1], b, nil); err != nil || dst[0] != 345 || dst[len(dst)-1] != 345 || !slices.Equal(dst[1:len(dst)-1], want) {
				t.Fatal("product", k, rule, err, dst, want)
			}
			sizes[rule] = p.Bytes()
			if rule == JointExact {
				checkJointRepack(t, a, p)
			}
		}
		if sizes[JointWindows] != ref.Bytes() || sizes[JointMode] > group.Bytes() || sizes[JointExact] > min(sizes[0], sizes[1], sizes[2]) {
			t.Fatal(k, sizes, ref.Bytes(), group.Bytes())
		}
	})
}

func TestJointStrict(t *testing.T) {
	// The most frequent value is entirely in the dense part of the row.
	src := []int8{-1, -1, -1, -1, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2}
	p, err := PackJoint4(src, 1, len(src), JointExact)
	if err != nil || p.Bytes() != 18 || len(p.spans) != 1 || len(p.col) != 3 || len(p.val) != 0 || p.headers[0]&jointWindows == 0 {
		t.Fatal(p, err)
	}
	c, e, v := jointParse(p.headers[0])
	if c != 3 || e != 0 || v != 2 {
		t.Fatal(c, e, v)
	}
	for _, rule := range []JointRule{JointWindows, JointMode} {
		q, err := PackJoint4(src, 1, len(src), rule)
		if err != nil || q.Bytes() != 21 {
			t.Fatal(q, err)
		}
	}
}

func TestJointScratch(t *testing.T) {
	var s jointScratch
	row := make([]int8, 65536)
	for _, n := range []int{0, 1, 32, 33, 64, 65, 256, 257, 1024, 32769, 65536} {
		for i := range n {
			row[i] = 1
		}
		s.load(row)
		if len(s.pos) != n || len(s.use) != n || cap(s.pos) != cap(s.use) || cap(s.pos) > max(32, 2*n) {
			t.Fatal(n, cap(s.pos), cap(s.use))
		}
		for i, x := range s.pos {
			if int(x) != i {
				t.Fatal(i, x)
			}
		}
	}
}

func TestJointErrors(t *testing.T) {
	for _, shape := range [][2]int{{-1, 16}, {0, 16}, {1, -1}, {1, 0}, {1, 131072}, {1, 15}, {2, 16}} {
		if _, err := PackJoint4(make([]int8, 16), shape[0], shape[1], JointExact); err != ErrShape {
			t.Fatal(shape, err)
		}
	}
	if _, err := PackJoint4(make([]int8, 16), 1, 16, JointAuto+1); err != ErrShape {
		t.Fatal(err)
	}
	q, _ := PackJoint4(make([]int8, 16), 1, 16, JointExact)
	a, b := make([]int32, 4), make([]int8, 64)
	if q.MulGo4(a, b[:63], nil) != ErrShape || q.MulGo4(a[:3], b, nil) != ErrShape || (*Joint4)(nil).MulGo4(a, b, nil) != ErrShape {
		t.Fatal("invalid dimensions")
	}
}
