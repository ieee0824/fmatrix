//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Exhaust every candidate value, without the suffix slack bound. Work
// forwards, storing the best start in each residue. PMM1 widths here
// are multiples of four, so all rounded lengths fit in the segment.
func jointPrefix(row []int8, xs []uint16, v int8) int {
	h := [4]int{1 << 24, 1 << 24, 1 << 24, 1 << 24}
	d := 0
	for _, x := range xs {
		b := int(x &^ 3)
		r := x & 3
		h[r] = min(h[r], d-b)
		price := d + 3
		if row[x] == v {
			price--
		}
		cost := h[0]
		if r < 1 {
			cost = min(cost, h[1]-4)
		} else {
			cost = min(cost, h[1])
		}
		if r < 2 {
			cost = min(cost, h[2]-4)
		} else {
			cost = min(cost, h[2])
		}
		if r < 3 {
			cost = min(cost, h[3]-4)
		} else {
			cost = min(cost, h[3])
		}
		d = min(price, 8+b+cost)
	}
	return d
}

type jointEvidence struct {
	choices, tested, active, together, triple, folded, common, explicit, peak int
}

func (z *jointEvidence) verify(t *testing.T, name string, a []int8, p *Joint4) {
	t.Helper()
	g := len(p.headers) / p.m
	xs := make([]uint16, 0, min(p.k, 65536))
	total := len(p.headers) * 4
	for i, h := range p.headers {
		row := a[i/g*p.k : (i/g+1)*p.k]
		row = row[i%g*65536 : min(p.k, (i%g+1)*65536)]
		if len(row)%4 != 0 {
			t.Fatal("unaligned fixture")
		}
		xs = xs[:0]
		var hist [256]int
		for j, v := range row {
			if v != 0 {
				xs = append(xs, uint16(j))
				hist[uint8(v)]++
			}
		}
		z.peak = max(z.peak, len(xs))
		if len(xs) != 0 {
			z.active++
		}
		base := jointPrefix(row, xs, 0)
		opt := base
		for b, n := range hist {
			if n == 0 {
				continue
			}
			z.choices++
			opt = min(opt, jointPrefix(row, xs, int8(b)))
		}
		// Independently reproduce the number of price assignments that
		// survive the bound. Do not use the bound in the oracle above.
		path := make([]uint16, len(xs))
		var limit, singles [256]int
		if jointDP(row, xs, path, 0, &limit) != base {
			t.Fatal("base", name, i)
		}
		for at := 0; at < len(xs); at += int(path[at]) + 1 {
			if path[at] == 0 {
				singles[uint8(row[xs[at]])]++
			}
		}
		_, saved := jointWinner(&singles)
		for b, n := range limit {
			if n > saved {
				z.tested++
				saved = max(saved, base-jointPrefix(row, xs, int8(b)))
			}
		}
		if base-saved != opt {
			t.Fatal("unjustified pruning", name, i, base, saved, opt)
		}
		total += opt
		c, e, _ := jointParse(h)
		z.common += c
		z.explicit += e
		if c > 256 {
			z.folded++
		}
		if c != 0 && h&jointWindows != 0 {
			z.together++
			if e != 0 {
				z.triple++
			}
		}
	}
	if total != p.Bytes() {
		t.Fatal("prefix optimum", name, total, p.Bytes())
	}
}

// Run via tools/joint_common.py. Its manifest and each operand hash
// are validated by the host before running this optional Go test.
func TestJointArchive(t *testing.T) {
	path := os.Getenv("FMATRIX_JOINT_MANIFEST")
	if path == "" {
		t.Skip("optional local PMM1 fixtures")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := csv.NewReader(f).ReadAll()
	if err != nil || len(items) != 124 {
		t.Fatal(err, len(items))
	}
	for _, line := range items[1:] {
		name := line[1]
		if filepath.Base(name) != name {
			t.Fatal("case")
		}
		buf, err := os.ReadFile(filepath.Join("..", "..", "build", "factor-inputs", name+".pmm1"))
		if err != nil || len(buf) < 64 {
			t.Fatal(err, name)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(buf[i : i+4])) }
		m, k := word(36), word(40)
		pad := func(n int) int { return (n + 31) &^ 31 }
		b0 := 64 + pad(m*k)
		c0 := b0 + pad(4*k)
		if word(44) != 4 || word(4) != len(buf) || c0+pad(16*m) != len(buf) {
			t.Fatal(name, "size")
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		for i := range b {
			b[i] = int8(buf[b0+i])
		}
		y := make([]int32, 4*m)
		var sizes [4]int
		var z jointEvidence
		var l, u int
		for rule := JointWindows; rule <= JointExact; rule++ {
			p, err := PackJoint4(a, m, k, rule)
			if err != nil {
				t.Fatal(name, err)
			}
			sizes[rule] = p.Bytes()
			for i := range y {
				y[i] = ^int32(word(c0 + 4*i))
			}
			if p.MulGo4(y, b, nil) != nil {
				t.Fatal("mul")
			}
			for i, v := range y {
				if v != int32(word(c0+4*i)) {
					t.Fatal(name, rule, i)
				}
			}
			if rule == JointExact {
				z.verify(t, name, a, p)
				checkJointRepack(t, a, p)
				l, u = len(p.spans), len(p.quads)
			}
		}
		fmt.Printf("joint,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			name, sizes[0], sizes[1], sizes[2], sizes[3], z.choices, z.tested, z.active,
			z.together, z.triple, z.folded, z.common, z.explicit, l, u, z.peak)
	}
}
