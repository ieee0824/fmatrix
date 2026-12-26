//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func jointExact(t *testing.T, p *Joint, cols []byte, d int) {
	t.Helper()
	m, k := p.m, p.k
	work := make([]uint32, p.WorkLen4()+2)
	dst := make([]int32, m*4+2)
	b := make([]int8, k*4+1)[1:]
	for r := range 4 {
		for i := range b {
			b[i] = int8(43*i + 57*r + i/7)
			if r == 0 {
				b[i] = -128
			}
			if r == 1 {
				b[i] = 127
			}
		}
		want := make([]int32, m*4)
		for i := range m {
			for _, j := range cols[i*d : i*d+d] {
				for x := range 4 {
					want[i*4+x] += int32(b[int(j)*4+x])
				}
			}
		}
		for i := range work {
			work[i] = 0xdef999d0
		}
		for i, v := range want {
			dst[i+1] = ^v
		}
		if p.Mul4(dst[1:4*m+1], b, work[1:len(work)-1]) != nil ||
			!slices.Equal(dst[1:4*m+1], want) || dst[0] != 0 || dst[len(dst)-1] != 0 ||
			work[0] != 0xdef999d0 || work[len(work)-1] != 0xdef999d0 {
			for i, v := range want {
				if dst[1+i] != v {
					t.Fatalf("d=%d i=%d got=%d want=%d header=%d", d, i, dst[i+1], v, p.data[:8])
				}
			}
			t.Fatal("joint memory boundary")
		}
	}
	if p.Bytes() != len(p.data) || p.Bytes() != cap(p.data) ||
		p.Mul4(dst, b, work) != ErrShape ||
		p.Mul4(dst[1:4*m+1], b[:1], work) != ErrShape ||
		p.Mul4(dst[1:4*m+1], b, work[:p.WorkLen4()-1]) != ErrShape {
		t.Fatal("guard")
	}
	if allocs := testing.AllocsPerRun(2, func() {
		if p.Mul4(dst[1:4*m+1], b, work) != nil {
			panic("shape")
		}
	}); allocs != 0 {
		t.Fatal("allocated during product", allocs)
	}
}

func TestJointRing(t *testing.T) {
	for q := 1; q <= 8; q++ {
		n := 1 << q
		seen := make(map[uint16]bool)
		for a := 0; a < n; a++ {
			for b := a + 1; b < n; b++ {
				v := jointNumber(byte(a), byte(b), q)
				if v >= 1<<(2*q-1) || seen[v] {
					t.Fatal("collision")
				}
				x := int(v) & (n - 1)
				y := (x + (int(v) >> q) + 1) & (n - 1)
				if min(x, y) != a || max(x, y) != b {
					t.Fatal("ring pair")
				}
				seen[v] = true
			}
		}
	}
}

func TestJointRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(832, 553))
	for h := 1; h <= 8; h++ {
		for _, m := range []int{1, 3, 4, 7, 8, 15, 32, 127, 128, 129, 257, 1027} {
			var cols []byte
			for range m {
				start := len(cols)
				for _, j := range rng.Perm(128)[:h*2] {
					cols = append(cols, byte(j))
				}
				slices.Sort(cols[start:])
			}
			for code := range 6 {
				o := JointOptions{Natural: true, Scalar: code >= 3, Separate: code%3 == 1, Ring: code%3 == 2, MaxPatches: m}
				p, ok := TryJoint(cols, m, 128, 2*h, o)
				if !ok {
					t.Fatal("rejected natural")
				}
				again, ok := TryJoint(cols, m, 128, 2*h, o)
				if !ok || !slices.Equal(again.data, p.data) {
					t.Fatal("unstable")
				}
				jointExact(t, p, cols, h*2)
			}
		}
	}
	for _, o := range []JointOptions{{Sample: -1}, {MaxPatches: -1}, {Natural: true, Missing: true}, {Ring: true, Separate: true}} {
		if _, ok := TryJoint([]byte{0, 1}, 1, 8, 2, o); ok {
			t.Fatal("bad option")
		}
	}
	for _, row := range [][]byte{{0, 1, 2}, {0, 0}, {1, 0}, {0, 8}, nil} {
		if _, ok := TryJoint(row, 1, 8, len(row), JointOptions{}); ok {
			t.Fatal("bad columns")
		}
	}
}

func jointTestRows(width int, perm []int) []byte {
	var entries [][]byte
	for x := 0; x+width <= 128; x += width {
		for omitted := 0; omitted < 1<<width; omitted++ {
			var row []byte
			for j := range width {
				if omitted>>j&1 == 0 {
					row = append(row, byte(perm[x+j]))
				}
			}
			if len(row) != 8 {
				continue
			}
			if width == 10 && omitted&31 != 0 && omitted>>5 != 0 {
				continue
			}
			entries = append(entries, row)
		}
	}
	groups := 128 / width
	count := len(entries) / groups
	var cols []byte
	for i, row := range entries {
		for j := (i/count + 1) * count; j < len(entries); j++ {
			p := len(cols)
			cols = append(cols, row...)
			cols = append(cols, entries[j]...)
			slices.Sort(cols[p:])
		}
	}
	return cols
}

func TestJointCover(t *testing.T) {
	rng := rand.New(rand.NewPCG(911, 20))
	for _, width := range []int{9, 10} {
		cols := jointTestRows(width, rng.Perm(128))
		m := len(cols) / 16
		size := 126
		if width == 10 {
			size = 240
		}
		if m != 7371 && m != 26400 {
			t.Fatal("cover")
		}
		for code := range 6 {
			o := JointOptions{Missing: code > 0, Separate: code == 2, Ring: code == 3 || code == 5, Scalar: code >= 4, Sample: m}
			p, ok := TryJoint(cols, m, 128, 16, o)
			if !ok || p.Patches() != 0 {
				t.Fatal("full coverage", width, code)
			}
			if !o.Separate && p.WorkLen4() != 2*size {
				t.Fatal("entries")
			}
			jointExact(t, p, cols, 16)
		}
		rng.Shuffle(m, func(i, j int) {
			for k := range 16 {
				a, b := 16*i+k, 16*j+k
				cols[a], cols[b] = cols[b], cols[a]
			}
		})
		p, ok := TryJoint(cols, m, 128, 16, JointOptions{Missing: true, Ring: true})
		if !ok || p.Patches() != 0 {
			t.Fatal("sampling", width)
		}
		// A nonconforming row still has to get the exact result.
		for j := range 16 {
			cols[j] = byte(j)
		}
		p, ok = TryJoint(cols, m, 128, 16, JointOptions{Missing: true, Ring: true, MaxPatches: 1})
		if !ok || p.Patches() != 1 {
			t.Fatal("patch", width)
		}
		jointExact(t, p, cols, 16)
		if _, ok = TryJoint(cols, m, 128, 16, JointOptions{}); ok {
			t.Fatal("accepted over budget")
		}
	}
}
