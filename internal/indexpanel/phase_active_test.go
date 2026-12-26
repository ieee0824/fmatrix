//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func phaseSupports(starts []int) []byte {
	var cols []byte
	r := rand.New(rand.NewPCG(1176, 14))
	for _, x := range starts {
		for sample := 0; sample < 5; sample++ {
			row := [16]byte{byte(x)}
			for j, n := range r.Perm(23)[:15] {
				if sample == 0 {
					n = j
				}
				if sample == 1 {
					n = j + 8
				}
				row[j+1] = byte((x + 1 + n) & 127)
			}
			slices.Sort(row[:])
			cols = append(cols, row[:]...)
		}
	}
	return cols
}

func TestActivePhaseEverySupport(t *testing.T) {
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			m := len(cols) / 16
			p, err := PackActivePhases(cols, m, 128, 16)
			if err != nil || p.Bytes() != 4*m+17 || p.WorkLen4()*4 != 6144 || len(p.rows.data) != cap(p.rows.data) {
				t.Fatal("plan", m, err)
			}
			checkLocalProduct(t, "active", p, cols, count+rot)
		})
	}
}

func TestActivePhaseStarts(t *testing.T) {
	all := make([]int, 128)
	for i := range all {
		all[i] = i
	}
	cases := []struct {
		xs    []int
		exact int
	}{
		{all, 9387}, {[]int{38}, 461}, {[]int{0, 1, 125, 126, 127}, 687},
		{[]int{0, 9, 18, 27, 36}, 1743}, {[]int{0, 18, 36, 64, 91}, 2305},
		{[]int{38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111}, 0},
	}
	for _, tc := range cases {
		cols := phaseSupports(tc.xs)
		p, err := PackActivePhases(cols, len(cols)/16, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		g := p.list(p.config)
		c := g.estimate()
		if tc.exact != 0 && c.ops != tc.exact {
			t.Fatal("cost", tc, c, p.config)
		}
		checkLocalProduct(t, "active", p, cols, 9)
		for cfg := range 256 {
			g = p.list(byte(cfg))
			if v := g.estimate(); v.less(c) || v == c && byte(cfg) < p.config {
				t.Fatal("non-minimal plan", cfg, c, v)
			}
			n := 0
			for _, s := range g {
				n += bits.OnesCount16(uint16(s))
			}
			if n != len(tc.xs) {
				t.Fatal("lost anchor", cfg)
			}
			if cfg%13 != 0 && cfg%64 != 0 {
				continue
			}
			q := *p
			q.config = byte(cfg)
			q.rows.data = make([]uint32, len(cols)/16)
			for i := range q.rows.data {
				x, mask, _ := foldMask((*[16]byte)(cols[16*i:]))
				q.rows.data[i] = g.code(x, mask, q.config)
			}
			for i := 0; i+32 <= len(q.rows.data); i += 32 {
				phaseTranspose((*[32]uint32)(q.rows.data[i:]))
			}
			checkLocalProduct(t, "fixed active", &q, cols, cfg)
		}
	}
}

func TestActivePhaseRandomShapes(t *testing.T) {
	r := rand.New(rand.NewPCG(96, 320))
	for i := range 256 {
		n := 1 + i%70
		xs := r.Perm(128)[:n]
		cols := phaseSupports(xs)
		m := len(cols) / 16
		p, err := PackActivePhases(cols, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		g := p.list(p.config)
		c := g.estimate()
		if n <= 5 && c.ops > 2954 || c.ops > 9515 || c.stages > 16 {
			t.Fatal(n, c)
		}
		checkLocalProduct(t, "mixed", p, cols, i)
		checkLocalProduct(t, "mixed", p, cols, i+1)
	}
	for _, xs := range [][]byte{nil, {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 24}} {
		if _, err := PackActivePhases(xs, 1, 128, 16); err != ErrShape {
			t.Fatal("invalid row")
		}
	}
	p, err := PackActivePhases(phaseSupports([]int{127})[:16], 1, 128, 16)
	if err != nil {
		t.Fatal(err)
	}
	checkLocalInvalid(t, p, 1)
	if (*ActivePhases)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil receiver")
	}
}
