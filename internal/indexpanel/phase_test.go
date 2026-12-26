//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
)

func TestPhaseStorage(t *testing.T) {
	for _, n := range []int{2, 1024, 9024} {
		w := make([]uint32, n*3/2)
		want := make([]int64, n)
		for i := range n {
			// Write odd entries first, and test sign extension and truncation.
			j := i ^ 1
			x := int64(j+1) * 0x123456789abc
			if i < 4 {
				x = []int64{-1 << 47, 1<<47 - 1, -1, 0}[i]
			}
			phasePut(w, j, x)
			want[j] = x << 16 >> 16
			for _, k := range []int{j, j ^ 1} {
				if got := phaseGet(w, k); got != want[k] {
					t.Fatal(n, j, k, got, want[k])
				}
			}
		}
	}
}

func TestPhaseTranspose(t *testing.T) {
	for origin := range 14 {
		var rows [32]uint32
		var matches [14]uint32
		for i := range 32 {
			j := (origin + 5*i) % 14
			matches[j] |= 1 << i
			rows[i] = uint32(i*13732719)&0xfffffff | uint32(j)<<28
		}
		block := rows
		phaseTranspose(&block)
		for j, expected := range matches {
			if phaseMatches(&block, uint32(j)) != expected {
				t.Fatal("label", j)
			}
		}
		for i, v := range rows {
			if phaseExtract(&block, i) != v&0xfffffff {
				t.Fatal("rank", i)
			}
		}
	}
}

// Recover the labels from packed data, then try all 31 nonempty projections
// independently of the hand-written per-phase predicates.
func TestPhaseFiveWitnesses(t *testing.T) {
	var labels [14]uint32
	var masks [14]uint32
	var block [32]uint32
	for i := range block {
		j := i % 14
		block[i] = uint32(j) << 28
		masks[j] |= 1 << i
	}
	phaseFive(&block)
	total, peak := 0, 0
	for j := range labels {
		for bit := range 5 {
			labels[j] |= (block[bit] >> j & 1) << bit
		}
		if phaseTest(&block, uint32(j)) != masks[j] {
			t.Fatal("projection", j)
		}
	}
	for i, x := range labels {
		best := 6
		for mask := uint32(1); mask < 32; mask++ {
			ok := true
			for j, y := range labels {
				if i != j && (x^y)&mask == 0 {
					ok = false
				}
			}
			if ok {
				best = min(best, bits.OnesCount32(mask))
			}
		}
		total += best
		peak = max(peak, best)
	}
	if total != 36 || peak != 3 {
		t.Fatal(total, peak)
	}
}

func TestPhaseEverySupport(t *testing.T) {
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			m := len(cols) / 16
			for mode := Resident6; mode <= Five6; mode++ {
				p, err := PackPhases(cols, m, 128, 16, mode)
				table := 6144
				if mode == Resident6 {
					table = 54144
				}
				if err != nil || p.Bytes() != 4*m || 4*p.WorkLen4() != table || cap(p.data) != m {
					t.Fatal("layout", err, mode)
				}
				checkLocalProduct(t, "phase", p, cols, count+rot)
			}
		})
	}
}

func TestPhaseLimits(t *testing.T) {
	var cols []byte
	for i := 0; i < 128; i++ {
		c := make([]byte, 16)
		for j := range c {
			c[j] = byte((i + j + (j/8)*8) & 127)
		}
		slices.Sort(c)
		cols = append(cols, c...)
	}
	for mode := Resident6; mode <= Five6; mode++ {
		for _, m := range []int{1, 2, 31, 32, 33, 62, 63, 64, 65, 128} {
			p, err := PackPhases(cols[:m*16], m, 128, 16, mode)
			if err != nil {
				t.Fatal(err)
			}
			checkLocalProduct(t, "phase", p, cols[:16*m], m)
			checkLocalInvalid(t, p)
			before := slices.Clone(p.data)
			w := make([]uint32, p.WorkLen4())
			out := make([]int32, m*4)
			for _, constant := range []int8{-128, 127, 0, 1, -1} {
				b := make([]int8, 512)
				for i := range b {
					b[i] = constant
				}
				for i := range out {
					out[i] = 999
				}
				if p.Mul4(out, b, w) != nil {
					t.Fatal("Mul4")
				}
				for i, x := range out {
					if x != 16*int32(constant) {
						t.Fatal(mode, m, constant, i, x)
					}
				}
				if !slices.Equal(before, p.data) {
					t.Fatal("changed ranks")
				}
			}
		}
	}
	invalid := slices.Clone(cols[:16])
	invalid[15] = 24
	for _, q := range [][]byte{nil, cols[:15], invalid} {
		if _, err := PackPhases(q, 1, 128, 16, Resident6); err != ErrShape {
			t.Fatal("invalid row")
		}
	}
	if _, err := PackPhases(cols[:16], 1, 128, 16, Five6+1); err != ErrShape {
		t.Fatal("invalid mode")
	}
}
