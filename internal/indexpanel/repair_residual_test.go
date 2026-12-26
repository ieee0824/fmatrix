//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// The first 17 rows span a binary choice in each of 16 pairs.
// Following rows have one of two imbalances, with varying free bits.
func repairExample() []byte {
	var cols []byte
	put := func(value, extra, missing int) {
		for i := range 16 {
			switch i {
			case extra:
				cols = append(cols, byte(2*i), byte(2*i+1))
			case missing:
				continue
			default:
				cols = append(cols, byte(2*i+((value>>i)&1)))
			}
		}
	}
	put(0, -1, -2)
	for i := range 16 {
		put(1<<i, -1, -2)
	}
	for i := range 96 {
		put(1817*i, 0, 1+i%2)
		if i%3 == 2 {
			put(121*i, -1, -2)
		}
	}
	return cols
}

func exerciseResidual(t *testing.T, cols []byte, d int, o RepairOptions, rows, distinct int) *Repaired {
	t.Helper()
	m := len(cols) / d
	input := slices.Clone(cols)
	p, ok := TryRepairProjection(input, m, 256, d, o)
	if !ok {
		t.Fatal("declined")
	}
	clear(input)
	if a, b := p.Residuals(); a != rows || b != distinct {
		t.Fatal("residuals", a, b, rows, distinct)
	}
	if p.Bytes() != p.main.Bytes()+4*(len(p.patch)+len(p.dict.terms)+distinct+1) {
		t.Fatal("retained bytes")
	}
	work := p.main.WorkLen4()
	if rows != 0 {
		work = max(work, 2 * (1 + distinct))
	}
	if p.WorkLen4() != work {
		t.Fatal("work", work)
	}
	rng := rand.New(rand.NewPCG(192, 8282))
	w := make([]uint32, work+1)[1:]
	dst := make([]int32, 4*m+1)[1:]
	b := make([]int8, 1025)[1:]
	for pass := range 5 {
		for j := range b {
			b[j] = int8(rng.Uint32())
			switch pass {
			case 0:
				b[j] = 127
			case 1:
				b[j] = -128
			case 2:
				b[j] = int8(255*((j+j/4)&1) - 128)
			}
		}
		for _, s := range []*Repaired{p, p.Accelerated()} {
			if work > 0 && s.Mul4(dst, b, w[1:]) != ErrShape {
				t.Fatal("short work")
			}
			if s.Mul4(dst, b, w) != nil {
				t.Fatal("shape")
			}
			for i := range m {
				var y [4]int32
				for _, j := range cols[i*d : (i+1)*d] {
					for k := range 4 {
						y[k] += int32(b[4*int(j)+k])
					}
				}
				if *(*[4]int32)(dst[4*i:]) != y {
					t.Fatal(pass, s.fast, i, dst[4*i:4*i+4], y)
				}
			}
		}
	}
	f := p.Accelerated()
	if testing.AllocsPerRun(3, func() {
		if f.Mul4(dst, b, w) != nil {
			panic("shape")
		}
	}) != 0 {
		t.Fatal("allocations")
	}
	return p
}

func TestResidualDictionary(t *testing.T) {
	cols := repairExample()
	for _, compact := range []bool{false, true} {
		o := RepairOptions{Groups: 3, Windows: 1, RowsPerWindow: 17, MaxExceptions: 96, Compact: compact, Residual: true}
		p := exerciseResidual(t, cols, 16, o, 96, 2)
		if p.Dimension() != 16 || len(p.dict.terms) != 4 {
			t.Fatal("bad residual representation")
		}
		o.MaxExceptions = 95
		if _, ok := TryRepairProjection(cols, len(cols)/16, 256, 16, o); ok {
			t.Fatal("budget")
		}
		o.MaxExceptions = 0
		exerciseResidual(t, cols[:16*17], 16, o, 0, 0)
		o.Rewrite = true
		if _, ok := TryRepairProjection(cols[:16*17], 17, 256, 16, o); ok {
			t.Fatal("incompatible options")
		}
		o.Residual = false
		o.MaxExceptions = 96
		exerciseRepair(t, cols, len(cols)/16, 256, 16, o, 16, 0, 96)
		o.Rewrite = false
		exerciseRepair(t, cols, len(cols)/16, 256, 16, o, 16, 96, 0)
	}
}

func TestResidualGap(t *testing.T) {
	cols := make([]byte, 2*65536+1)
	cols[len(cols)-1] = 255
	o := RepairOptions{Groups: 3, Windows: 1, RowsPerWindow: 8, MaxExceptions: 1, Residual: true}
	p := exerciseResidual(t, cols, 1, o, 1, 1)
	if !slices.Equal(p.patch, []uint32{65535, 65535, 65536}) {
		t.Fatal("gaps", p.patch)
	}
}

func TestResidualWrap(t *testing.T) {
	// Midpoint at either extreme of signed int16, corrected modulo
	// 2^16. Merely adding a sign-extended delta to int32 would fail.
	p := &Repaired{dict: &repairDictionary{start: []uint32{0, 1}, terms: []projectionTerm{{0, 1}}, count: 1}, patch: []uint32{1 << 16}}
	for _, fast := range []bool{false, true} {
		v := []int32{32767, -32768, 32767, -32768}
		p.fast = fast
		p.applyResidual(v, []int8{1, -1, 2, -2}, make([]uint32, 4))
		if !slices.Equal(v, []int32{-32768, 32767, -32767, 32766}) {
			t.Fatal("signed wrap", fast, v)
		}
	}
}
