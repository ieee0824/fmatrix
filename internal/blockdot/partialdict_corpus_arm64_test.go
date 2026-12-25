//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/cpu"
)

// Opt-in replay of the PMM1 archive used by cmd/chainbench.
// python3 -B tools/partialdict.py validates and summarizes the rows.
func TestPartialArchive(t *testing.T) {
	report := os.Getenv("FMATRIX_PARTIAL_REPORT")
	if report == "" {
		t.Skip("run tools/partialdict.py --verify-inputs to replay the local PMM1 archive")
	}
	if !cpu.ARM64.HasASIMDDP {
		t.Fatal("the PMM1 product replay requires SDOT")
	}
	root := filepath.Join("..", "..")
	f, err := os.Open(filepath.Join(report, "manifest.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	logs, err := csv.NewReader(f).ReadAll()
	if err != nil || len(logs) != 86 {
		t.Fatal("fixture count", len(logs), err)
	}
	for _, entry := range logs[1:] {
		name := entry[1]
		if filepath.Base(name) != name {
			t.Fatal("case name")
		}
		folder := filepath.Join(root, "build", "factor-inputs")
		if entry[0] == "partial" {
			folder = report
		}
		frame, err := os.ReadFile(filepath.Join(folder, name+".pmm1"))
		if err != nil {
			t.Fatal(err)
		}
		if len(frame) < 64 {
			t.Fatal("short PMM1")
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(frame[4*i:])) }
		m, k := word(9), word(10)
		if word(0) != 0x314d4d50 || word(1) != len(frame) || word(2) != 1 || word(3) != 0 || word(8) != len(frame)-32 ||
			strconv.Itoa(m) != entry[2] || strconv.Itoa(k) != entry[3] || word(11) != 4 || word(12) != 0 {
			t.Fatal("header", name)
		}
		pad := func(n int) int { return (n + 31) &^ 31 }
		b0 := 64 + pad(m*k)
		c0 := b0 + pad(4*k)
		if c0+pad(16*m) != len(frame) {
			t.Fatal("PMM1 size", name)
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i, v := range frame[64 : 64+m*k] {
			a[i] = int8(v)
		}
		for i, v := range frame[b0 : b0+4*k] {
			b[i] = int8(v)
		}
		digest := sha256.New()
		digest.Write(frame[64 : 64+m*k])
		digest.Write(frame[b0 : b0+4*k])
		if fmt.Sprintf("%x", digest.Sum(nil)) != entry[6] ||
			fmt.Sprintf("%x", sha256.Sum256(frame[c0:c0+16*m])) != entry[7] {
			t.Fatal("hash", name)
		}
		q, err := PackPartialDict4(a, m, k)
		if err != nil {
			t.Fatal(name, err)
		}
		direct, err := PackOctets4(a, m, k, RightPaired8)
		if err != nil {
			t.Fatal(err)
		}
		full, err := PackFactors4(a, m, k, RightPaired8)
		if err != nil {
			t.Fatal(err)
		}
		dst := make([]int32, 4*m)
		for _, test := range []struct {
			words int
			mul   func([]int32, []int8, []uint32) error
		}{
			{direct.WorkLen4(), direct.Mul4}, {full.WorkLen4(), full.Mul4}, {q.WorkLen4(), q.Mul4},
		} {
			w := make([]uint32, test.words)
			for i := range dst {
				dst[i] = ^int32(word(c0/4 + i))
			}
			if err := test.mul(dst, b, w); err != nil {
				t.Fatal(name, err)
			}
			for i, x := range dst {
				if x != int32(word(c0/4+i)) {
					t.Fatal("PMM1 answer", name, i, x)
				}
			}
		}
		var kinds [4]int
		for _, e := range q.events {
			kinds[e>>14]++
		}
		plan := "local"
		if q.dictionary != nil {
			plan = "shared"
			if q.Mixed() {
				plan = "mixed"
			}
		}
		fmt.Printf("partial,%s,%s", name, plan)
		for _, v := range []int{direct.Records() + direct.p.DensePairs(), direct.Bytes(), full.Records(), full.References(), full.Classes(), full.Bytes(), q.Records(), q.DensePairs(), q.Classes(), q.References(), kinds[0], kinds[1], kinds[2], kinds[3], len(q.counts), q.Bytes(), 4 * q.WorkLen4(), q.Groups()} {
			fmt.Printf(",%d", v)
		}
		fmt.Printf(",%d\n", q.Checksum())
	}
}
