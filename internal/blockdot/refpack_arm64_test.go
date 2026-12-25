//go:build chainbench && !purego

package blockdot

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/cpu"
)

func verifyRefProduct(t *testing.T, a, b []int8, m, k int, want []int32, mode int) (*Factors4, *RefPack4) {
	t.Helper()
	q, err := PackFactors4(a, m, k, mode)
	if err != nil {
		t.Fatal(err)
	}
	p := q.PackReferences()
	dst := make([]int32, 4*m+1)
	w := make([]uint32, p.WorkLen4()+1)
	for i := range dst {
		dst[i] = 0x458713af
	}
	for i := range w {
		w[i] = 0xc3107b4e
	}
	out, work := dst[:len(want):len(want)], w[:len(w)-1:len(w)-1]
	err = p.Mul4(out, b, work)
	if err != nil || dst[len(want)] != 0x458713af || w[len(work)] != 0xc3107b4e ||
		!slices.Equal(out, want) || p.Bytes() > q.Bytes() || p.WorkLen4() != q.WorkLen4() ||
		p.Groups() != q.Groups() || p.Records() != q.Records() || p.Classes() != q.Classes() {
		t.Fatal("inconsistent packed product", m, k, mode, err)
	}
	if p.Mul4(out[1:], b, work) != ErrShape || p.Mul4(out, b[1:], work) != ErrShape ||
		(len(work) > 0 && p.Mul4(out, b, work[1:]) != ErrShape) {
		t.Fatal("missing shape check")
	}
	return q, p
}

func TestRefPackProduct(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("SDOT unavailable")
	}
	for _, unique := range []bool{false, true} {
		a, b := crossedSupport(unique), make([]int8, 4*512)
		for i := range b {
			b[i] = int8(229*i - 128)
		}
		want := oracle4(a, b, 64, 512)
		for _, mode := range []int{Words8, RightPaired8} {
			_, p := verifyRefProduct(t, a, b, 64, 512, want, mode)
			w, dst := make([]uint32, p.WorkLen4()), make([]int32, len(want))
			if testing.AllocsPerRun(4, func() { _ = p.Mul4(dst, b, w) }) != 0 {
				t.Fatal("work allocated in product")
			}
		}
	}
	verifyRefProduct(t, make([]int8, 12), make([]int8, 16), 3, 4, make([]int32, 12), Words8)
}

// Parse the committed representation separately from its interpreter.
// Reconcile terms and four-lane arithmetic with the optimizer's totals.
func refInspect(t *testing.T, q *Factors4, p *RefPack4) (string, [7]int) {
	t.Helper()
	var rows [7]int
	if p.format != refProgram {
		rows[0] = q.m
		if p.format == refByteRows {
			return "byte", rows
		}
		return "raw", rows
	}
	stream := p.program
	count, loads, adds := 0, 0, 0
	for len(stream) > 0 {
		kind := stream[0] & 7
		n, rest := refCount(stream)
		r, read, arith, extra := 1, 0, 0, 0
		switch kind {
		case refLiteral, refGap:
			read, arith, extra = n, max(n-1, 0), int(p.width)*n
			if kind == refGap {
				extra = n + 1
			}
		case refEdit:
			plus, tail := refCount(rest)
			rest = tail
			read, arith, extra = n+plus, n+plus, (n+plus)*int(p.width)
		default:
			r = int(binary.LittleEndian.Uint16(rest)) + 1
			extra = 2
			switch kind {
			case refStrip:
				read = n + r
				if n != 0 {
					arith = n - 1 + r
				}
				extra += (n + 2) * int(p.width)
			case refRise, refSeed, refFall:
				read, arith = r, r
				if kind == refSeed {
					kind = refRise
					arith--
				}
				extra += 2 * int(p.width)
			}
		}
		stream = rest[extra:]
		count += r
		rows[kind] += r
		loads += read
		adds += arith
	}
	if count != q.m || loads != p.PartialReads() || adds != p.VectorAdds() {
		t.Fatal("program totals", count, loads, adds, q.m, p.PartialReads(), p.VectorAdds())
	}
	return "program", rows
}

// tools/refpack.py validates all PMM1 shapes, lengths and digests before
// requesting the corpus. The ordinary unit tests need no external files.
func TestRefPackCorpus(t *testing.T) {
	directory := os.Getenv("FMATRIX_REFPACK_DIR")
	if directory == "" {
		t.Skip("use tools/refpack.py for the optional PMM1 corpus")
	}
	if !cpu.ARM64.HasASIMDDP {
		t.Fatal("SDOT required for corpus products")
	}
	paths, err := filepath.Glob(filepath.Join(directory, "*.pmm1"))
	if err != nil || len(paths) == 0 {
		t.Fatal("missing inputs", err)
	}
	for _, file := range paths {
		name := strings.TrimSuffix(filepath.Base(file), ".pmm1")
		raw, err := os.ReadFile(file)
		if err != nil || len(raw) < 64 {
			t.Fatal(name, err)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(raw[4*i:])) }
		m, k := word(9), word(10)
		if word(0) != 0x314d4d50 || word(11) != 4 || m <= 0 || k <= 0 || m > 65536 || k > 131071 {
			t.Fatal(name)
		}
		b0 := 64 + (m*k+31)&^31
		end := b0 + (4*k+31)&^31
		if end+16*m > len(raw) {
			t.Fatal("short frame", name)
		}
		a, b, want := make([]int8, m*k), make([]int8, 4*k), make([]int32, 4*m)
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		for i := range b {
			b[i] = int8(raw[b0+i])
		}
		for i := range want {
			want[i] = int32(word(end/4 + i))
		}
		q, p := verifyRefProduct(t, a, b, m, k, want, RightPaired8)
		label, rows := refInspect(t, q, p)
		direct := 0
		for i := range m {
			direct += max(0, len(refRow(q, i))-1)
		}
		fmt.Printf("refpack,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", name, label,
			q.Classes(), q.References(), q.Bytes()-q.parts.Bytes(), p.ReferenceBytes(), q.Bytes(), p.Bytes(),
			4*p.WorkLen4(), p.PartialReads(), direct, p.VectorAdds())
		for _, count := range rows {
			fmt.Printf(",%d", count)
		}
		fmt.Println()
	}
}
