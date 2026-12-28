//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
)

func tritWords(v ...uint16) []byte {
	var b []byte
	for _, x := range v {
		b = binary.LittleEndian.AppendUint16(b, x)
	}
	return b
}

func TestTritProducts(t *testing.T) {
	// An empty row, the two extrema, a repeat of one of them, and one
	// sparse row. Reuse the packed left with unrelated right operands.
	a := make([]int8, 5*128)
	for i := range 128 {
		a[128+i], a[256+i], a[384+i] = 1, -1, 1
	}
	a[512], a[639] = -1, 1
	for mode := TritRaw; mode <= TritPath4; mode++ {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			const nz = 128*3 + 2
			var hint []byte
			size := 5 + 2*nz
			switch mode {
			case TritRaw:
				size = 10 + nz
			case TritSplit:
				size = 10 + 2*nz
			case TritPrev:
				hint = tritWords(0, 0, 0, 0, 0)
			case TritRef2, TritRef4:
				hint = tritWords(0, 0, 0, 2, 0)
				size = 5 + 1 + 2*(nz-128)
			case TritStraight, TritUnique, TritStep2, TritStep4, TritPath2, TritPath4:
				// issue row 1 to both 1 and 3, then negate to produce row 2
				hint = tritWords(0x8001|8192, 3, 0x4002, 0x8004, 0x8000)
				size = 2 + 10 + 4 + 2*(128+2)
			}
			data, plan := slices.Clone(a), slices.Clone(hint)
			p, err := PackTrit(data, 5, 128, mode, size, plan)
			if err != nil || p.Bytes() != size || p.BackingBytes() != size {
				t.Fatal(mode, size, err)
			}
			clear(data)
			clear(plan)
			before := slices.Clone(p.data)
			for _, ns := range []int{size - 1, size + 1} {
				if _, err := PackTrit(a, 5, 128, mode, ns, hint); err != ErrShape {
					t.Fatal("inexact length", ns)
				}
			}
			b := make([]int8, 512)
			work := make([]uint32, p.WorkLen4()+1)
			dst := make([]int32, 21)
			work[p.WorkLen4()] = 0x71eab239
			dst[20] = 0x7132be42
			for seed := range 9 {
				for j := range b {
					b[j] = int8(seed*37 + 128 + j*63)
					if seed == 0 {
						b[j] = -128
					}
				}
				for j := range dst[:20] {
					dst[j] = 0x77777777
				}
				if p.Mul4(dst[:20], b, work[:p.WorkLen4()]) != nil || dst[20] != 0x7132be42 ||
					work[p.WorkLen4()] != 0x71eab239 || !slices.Equal(p.data, before) {
					t.Fatal("guards", seed)
				}
				for i, x := range dst[:20] {
					var ref int32
					for j, v := range a[128*(i/4) : 128*(i/4+1)] {
						ref += int32(v) * int32(b[4*j+i%4])
					}
					if x != ref {
						t.Fatalf("seed %d output %d got %d want %d", seed, i, x, ref)
					}
				}
			}
			if p.Mul4(dst[:19], b, work) != ErrShape || p.Mul4(dst[:20], b[:511], work) != ErrShape ||
				p.WorkLen4() > 0 && p.Mul4(dst[:20], b, work[:p.WorkLen4()-1]) != ErrShape {
				t.Fatal("shape")
			}
			if testing.AllocsPerRun(5, func() {
				if p.Mul4(dst[:20], b, work) != nil {
					t.Fatal("mul")
				}
			}) != 0 {
				t.Fatal("allocation")
			}
		})
	}
}

func TestTritMalformed(t *testing.T) {
	a := make([]int8, 3*128)
	check := func(mode TritMode, size int, words ...uint16) {
		t.Helper()
		if p, err := PackTrit(a, 3, 128, mode, size, tritWords(words...)); err != ErrShape || p != nil {
			t.Fatal(mode, size, words)
		}
	}
	for _, bad := range []int8{-128, -2, 2, 127} {
		a[383] = bad
		check(TritRaw, 6)
	}
	a[383] = 0
	check(TritPath4+1, 11, 0x8000, 1, 2)
	check(TritHalf, 3, 1)
	check(TritPrev, 4, 0, 0, 2)
	check(TritRef2, 4, 1, 0, 0)
	check(TritRef4, 3, 0, 0)
	check(TritPath2, 11, 0, 1, 2)
	check(TritPath2, 11, 0x8000, 1, 1)
	check(TritPath2, 11, 0x8000, 1, 3)
	check(TritPath2, 11, 0x8000, 0xc001, 2)
	check(TritPath2, 11, 0x8000, 1, 0x2002)
	check(TritPath2, 10, 0xa000, 0x4001, 2)
	check(TritPath2, 10, 0xa000, 0x8001, 2)
	a[128] = 1
	check(TritPath2, 10, 0xa000, 1, 2)
	for j := range 128 {
		a[j], a[128+j] = 1, -1
	}
	check(TritPath2, 11+2*384, 0x8000, 1, 2)
	check(TritRef4, 4+2*256, 0, 1, 0)
	if _, e := PackTrit(a, 3, 127, TritRaw, 6, nil); e != ErrShape {
		t.Fatal("k")
	}
	if _, e := PackTrit(a[:383], 3, 128, TritRaw, 6, nil); e != ErrShape {
		t.Fatal("a")
	}
	if (*Trit)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestTritDistance(t *testing.T) {
	const m = 258
	a := make([]int8, 128*m)
	a[0], a[128*256] = 1, 1
	h := make([]byte, 2*m)
	h[2*256+1] = 1
	p, e := PackTrit(a, m, 128, TritRef2, m+3, h)
	if e != nil {
		t.Fatal(e)
	}
	b := make([]int8, 512)
	b[0] = -128
	dst := make([]int32, 4*m)
	if p.Mul4(dst, b, make([]uint32, 512)) != nil || dst[4*256] != -128 || dst[4*257] != 0 {
		t.Fatal("distance 256")
	}
	h[2*257], h[2*257+1] = 1, 1
	if _, e = PackTrit(a, m, 128, TritRef2, m+6, h); e != ErrShape {
		t.Fatal("distance 257")
	}
}

func TestTritAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TRIT_AUDIT") != "1" {
		t.Skip("optional local ternary frames")
	}
	names := []string{"dense", "csr", "raw", "split", "half", "wide", "ref-zero", "prev", "ref2", "ref4", "straight", "unique", "step2", "step4", "path2", "path4"}
	testTritFrames(t, "trit", names, func(id int) TritMode { return TritMode(id - 2) })
}

func TestSpliceAudit(t *testing.T) {
	if os.Getenv("FMATRIX_SPLICE_AUDIT") != "1" {
		t.Skip("optional local splice frames")
	}
	names := []string{"dense", "csr", "straight", "unique", "step2", "step4", "path2", "path4", "join2", "join4", "fold2", "fold4", "fwd2", "fwd4", "turn2", "turn4", "flat2", "flat4", "mix2", "mix4"}
	testTritFrames(t, "splice", names, func(id int) TritMode {
		if id >= 4 && id%2 == 1 {
			return TritPath4
		}
		return TritPath2
	})
}

func testTritFrames(t *testing.T, family string, names []string, mode func(int) TritMode) {
	t.Helper()
	read := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/" + family + "/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		r, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return r[1:]
	}
	value := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	signed := func(v []byte) []int8 {
		b := make([]int8, len(v))
		for j, x := range v {
			b[j] = int8(x)
		}
		return b
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != 26 || len(plans) != len(names)*len(cases) {
		t.Fatal("roster")
	}
	total, layouts := 0, 0
	for ci, r := range cases {
		c, m := r[0], value(r[2])
		data, e := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		if e != nil {
			t.Fatal(e)
		}
		if len(data) != value(r[12]) || hash(data) != r[13] {
			t.Fatal(c, "frame")
		}
		b0 := 64 + 128*m
		y0 := b0 + 512
		h0 := y0 + ((16*m + 31) &^ 31)
		a, b := signed(data[64:b0]), signed(data[b0:y0])
		want, h := data[y0:y0+16*m], data[h0:h0+value(r[11])]
		off := 4 * len(names)
		for id, n := range names {
			p := plans[ci*len(names)+id]
			size := int(binary.LittleEndian.Uint32(h[4*id:]))
			plan := h[off : off+value(p[9])]
			off += len(plan)
			if p[0] != c || p[1] != n || size != value(p[7]) || hash(plan) != p[10] {
				t.Fatal(c, n, "plan")
			}
			if id < 2 {
				continue
			}
			v, e := PackTrit(a, m, 128, mode(id), size, plan)
			if e != nil || v.Bytes() != size || v.BackingBytes() != size || 4*v.WorkLen4() != value(p[8]) ||
				hash(v.data) != p[11] {
				t.Fatal(c, n, "packed", e)
			}
			dst := make([]int32, m*4)
			if v.Mul4(dst, b, make([]uint32, v.WorkLen4())) != nil {
				t.Fatal(c, n, "compute")
			}
			for i, x := range dst {
				if int32(binary.LittleEndian.Uint32(want[4*i:])) != x {
					t.Fatal(c, n, i, x)
				}
			}
			total += len(dst)
			layouts++
		}
		if off != len(h) {
			t.Fatal("hint end")
		}
	}
	if total != 4*34738*(len(names)-2) || layouts != len(cases)*(len(names)-2) {
		t.Fatal(total, layouts)
	}
	t.Log("layouts", layouts, "answers", total)
}
