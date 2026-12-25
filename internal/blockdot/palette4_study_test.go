//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These counts are for the signed dot products and the four raw or
// work-table lanes. They are neither CPU instructions nor cache events.
type palMeasurement struct {
	Case                                                string
	M, K, NNZ, Distinct                                 int
	DenseB, CSRB, CSR3B, LeftB, WorkB                   int
	Tiles, DenseRows, DirectRows, PaletteRows, SkipRows int
	Pivots, Groups, Masks, Selected, Direct, Multiplies int
	BRead, DirectRead, TableRead, TableWrite            int
}

func palAudit(t *testing.T, p *Palette4, z *palMeasurement) {
	t.Helper()
	z.LeftB, z.WorkB = p.Bytes(), 4*p.WorkLen4()
	if p.raw != nil {
		z.DenseRows = p.m
		z.Tiles = 1
		z.Direct = len(p.raw)
		z.BRead = z.Direct * 4
		z.DirectRead = z.BRead
		z.Multiplies = z.Direct * 4
		return
	}
	if p.flags == nil {
		return
	}
	z.Tiles = len(p.flags)
	code, data := p.code, p.data
	scaled := func(v int) {
		if v > 2 || v < -2 {
			z.Multiplies += 4
		}
	}
	for h, f := range p.flags {
		n := min(256, p.k-256*h)
		width := (n + 7) / 8
		if f != 0 {
			z.BRead += 4 * n
		}
		if f&palTotal != 0 {
			z.DirectRead += 4 * n
		}
		if f&palTable != 0 {
			z.TableWrite += 8 * n
		}
		group := func(size, d int) {
			if size < 1 || size >= n {
				t.Fatal("class length", n, size)
			}
			z.Groups++
			z.Selected += size
			if size >= width {
				z.Masks++
				count := 0
				for _, b := range data[:width] {
					count += bits.OnesCount8(b)
				}
				if count != size {
					t.Fatal("mask count", size, count)
				}
				data = data[width:]
			} else {
				if int(data[size-1]) >= n || !slices.IsSorted(data[:size]) {
					t.Fatal("invalid list")
				}
				data = data[size:]
			}
			scaled(d)
		}
		for row := 0; row < p.m; row++ {
			tag := code[0]
			code = code[1:]
			g, x := int(tag>>8), int(byte(tag))
			switch g {
			case palSkip:
				z.SkipRows += x + 1
				row += x
			case palRaw:
				z.DenseRows++
				z.Direct += n
				data = data[n:]
			case palList:
				z.DirectRows++
				z.Direct += x + 1
				data = data[2*(x+1):]
			default:
				z.PaletteRows++
				pivot := int(int8(x))
				if g >= palUnit {
					pair := palPairs[g-palUnit]
					pivot = int(pair[0])
					group(x, int(pair[1])-pivot)
				} else {
					for _, v := range code[:g] {
						group(int(byte(v)), int(int8(v>>8))-pivot)
					}
					code = code[g:]
				}
				if pivot != 0 {
					z.Pivots++
					scaled(pivot)
				}
			}
		}
	}
	if len(code) != 0 || len(data) != 0 || z.DenseRows+z.DirectRows+z.PaletteRows+z.SkipRows != p.m*z.Tiles {
		t.Fatal("unconsumed palette stream")
	}
	z.Multiplies += 4 * z.Direct
	z.TableRead = 8 * z.Selected
	z.BRead += 4 * z.Direct
	z.DirectRead += 4 * (z.Direct + z.Selected)
}

func palVerifyStudy(t *testing.T, name string, a, b []int8, m, k int, want []int32, report bool) {
	t.Helper()
	p := checkPalette4(t, a, b, m, k, want)
	csr, err := PackCSR(a, m, k)
	if err != nil {
		t.Fatal(name, err)
	}
	dst := make([]int32, 4*m)
	if csr.Mul4(dst, b) != nil || !slices.Equal(dst, want) {
		t.Fatal("CSR", name)
	}
	var seen [256]bool
	z := palMeasurement{Case: name, M: m, K: k, NNZ: csr.Nonzeros(), DenseB: len(a), CSRB: csr.Bytes(),
		CSR3B: 3*csr.Nonzeros() + 4*m*(1+(k-1)/65536)}
	for _, v := range a {
		if !seen[uint8(v)] {
			z.Distinct++
			seen[uint8(v)] = true
		}
	}
	palAudit(t, p, &z)
	if report {
		line, err := json.Marshal(z)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("palette4 %s\n", line)
	}
}

func TestPalette4Study(t *testing.T) {
	root := os.Getenv("FMATRIX_PALETTE4_INPUTS")
	const m, k = 257, 1024
	for i, name := range []string{"sign", "tails", "three", "five", "rare", "uniform8", "one-hot", "zero"} {
		rng := rand.New(rand.NewPCG(5783, 511+uint64(i)))
		a, b := make([]int8, m*k), make([]int8, k*4)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		for j := range a {
			switch i {
			case 0:
				a[j] = int8(2*rng.IntN(2) - 1)
			case 1:
				a[j] = 127
				if rng.IntN(64) == 0 {
					a[j] = -128
				}
			case 2:
				a[j] = [...]int8{-128, 0, 127}[rng.IntN(3)]
			case 3:
				a[j] = [...]int8{-120, -91, -52, 4, 81}[rng.IntN(5)]
			case 4:
				if rng.IntN(64) == 0 {
					a[j] = int8(rng.Uint32()) | 1
				}
			case 5:
				a[j] = int8(rng.Uint32())
			case 6:
				if j%k == (j/k*61)%k {
					a[j] = 1
				}
			}
		}
		palVerifyStudy(t, "pal-"+name, a, b, m, k, palDense(a, b, m, k), root != "")
	}
	if root == "" {
		return
	}
	for _, name := range strings.Split(os.Getenv("FMATRIX_PALETTE4_CASES"), ",") {
		if name == "" || filepath.Base(name) != name {
			t.Fatal("case name")
		}
		raw, err := os.ReadFile(filepath.Join(root, name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		word := func(at int) int { return int(binary.LittleEndian.Uint32(raw[at:])) }
		if len(raw) < 64 || word(0) != 0x314d4d50 || word(4) != len(raw) || word(8) != 1 || word(12) != 0 ||
			word(32) != len(raw)-32 || word(44) != 4 || word(48) != 0 {
			t.Fatal("PMM1", name)
		}
		rows, cols := word(36), word(40)
		if rows < 1 || cols < 1 || cols > 131071 || rows > len(raw)/cols || rows > len(raw)/16 {
			t.Fatal("shape", name)
		}
		align := func(u int) int { return (u + 31) &^ 31 }
		bo := 64 + align(rows*cols)
		co := bo + align(4*cols)
		if co+align(16*rows) != len(raw) {
			t.Fatal("PMM1 size")
		}
		a, b, want := make([]int8, rows*cols), make([]int8, 4*cols), make([]int32, 4*rows)
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		for i := range b {
			b[i] = int8(raw[bo+i])
		}
		for i := range want {
			want[i] = int32(word(co + 4*i))
		}
		palVerifyStudy(t, name, a, b, rows, cols, want, true)
	}
}
