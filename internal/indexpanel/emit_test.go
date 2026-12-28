//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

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

	"fmatrix/internal/arbor"
)

func TestEmitThreeStages(t *testing.T) {
	a := make([]int8, 384)
	a[0], a[128], a[129], a[258], a[259] = 1, 1, 1, 1, 1
	schedule := []byte{3, 0, 0, 1, 1, 0, 0, 0, 1, 1, 1, 1, 2, 1, 1, 0, 1, 0, 1, 1, 1, 3, 4, 1, 1, 0, 2, 0, 1}
	for _, half := range []bool{false, true} {
		packet, r := slices.Clone(schedule), emitValidationRecipe()
		p, err := PackEmit(a, 3, 128, r, packet, half)
		if err != nil || p.WorkLen4() != 512 || p.BackingBytes() != p.Bytes() {
			t.Fatal(half, err)
		}
		clear(packet)
		clear(r[:])
		b, dst, w := make([]int8, 512), make([]int32, 12), make([]uint32, p.WorkLen4()+1)
		for j := range 8 {
			for i := range b {
				b[i] = int8(j*37 + 128 + i*53)
			}
			if p.Mul4(dst, b, w[:512]) != nil || w[512] != 0 {
				t.Fatal("work length")
			}
			for col := range 4 {
				if dst[col] != int32(b[col]) || dst[col+4] != int32(b[col])+int32(b[col+4]) ||
					dst[col+8] != int32(b[col+8])+int32(b[col+12]) {
					t.Fatal(j, half, dst)
				}
			}
		}
		if p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[:511], w) != ErrShape || p.Mul4(dst, b, w[:511]) != ErrShape {
			t.Fatal("shape")
		}
		if testing.AllocsPerRun(8, func() {
			if p.Mul4(dst, b, w) != nil {
				t.Fatal(half)
			}
		}) != 0 {
			t.Fatal("product allocated")
		}
	}
	if _, err := PackEmit(a, 3, 127, emitValidationRecipe(), schedule, false); err != ErrShape {
		t.Fatal("k")
	}
	if _, err := PackEmit(a, 3, 128, emitValidationRecipe(), schedule[:21], true); err != ErrShape {
		t.Fatal("length")
	}
	if _, err := PackEmitGlobal(a, 3, 129, emitValidationRecipe(), nil, 0); err != ErrShape {
		t.Fatal("global k")
	}
}

func TestEmitAudit(t *testing.T) {
	if os.Getenv("FMATRIX_EMIT_AUDIT") != "1" {
		t.Skip("optional local stage frames")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/emit/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		x, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return x[1:]
	}
	value := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(s)
		}
		return n
	}
	signed := func(x []byte) []int8 {
		v := make([]int8, len(x))
		for i := range v {
			v[i] = int8(x[i])
		}
		return v
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	cases, plans := read("cases"), read("plans")
	if len(cases) != 42 || len(plans) != 378 {
		t.Fatal("roster")
	}
	total := 0
	for i, row := range cases {
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + row[0] + ".pmm1")
		if err != nil || hash(frame) != row[21] {
			t.Fatal(row[0], err)
		}
		m := value(row[1])
		end := 64 + 128*m
		a, b := signed(frame[64:end]), signed(frame[end:end+512])
		end += 512
		aux := frame[end+((16*m+31)&^31):]
		at := 1104
		r := (*arbor.Recipe)(aux[arbor.Center*arbor.Size:])
		for j, kind := range []string{"single-a", "single-c", "fixed-a", "fixed-c", "drop-a", "drop-c", "advance-a", "advance-c", "global"} {
			data := plans[9*i+j]
			if data[0] != row[0] || data[1] != kind {
				t.Fatal("reader order")
			}
			var p *Emit
			if j == 8 {
				extra := aux[10 : 10+2*value(row[19])]
				p, err = PackEmitGlobal(a, m, 128, r, extra, value(row[20]))
				if i == 0 || i == 41 {
					v, e := PackEmitGlobal(a, m, 128, r, extra, -1)
					if e != nil || hash(v.data) != data[14] {
						t.Fatal("hint retry", e)
					}
				}
			} else {
				size := int(binary.LittleEndian.Uint32(aux[1088+4*(j/2):]))
				packet := aux[at : at+size]
				if hash(packet) != data[12] {
					t.Fatal("packet", kind)
				}
				p, err = PackEmit(a, m, 128, r, packet, j&1 != 0)
				if j&1 != 0 {
					at += size
				}
			}
			if err != nil || hash(p.data) != data[14] || p.Bytes() != value(data[13]) ||
				p.WorkLen4() != 2*(129+value(data[2])) || p.BackingBytes() < p.Bytes() ||
				(j < 8 && p.BackingBytes() != p.Bytes()) || p.BackingBytes() > p.Bytes()+256 {
				t.Fatal("packed bytes", row[0], kind, err)
			}
			dst, w := make([]int32, m*4+1), make([]uint32, p.WorkLen4()+1)
			for k := range w {
				w[k] = 0xdeadbeef
			}
			if p.Mul4(dst[:m*4], b, w[:len(w)-1]) != nil || dst[m*4] != 0 || w[len(w)-1] != 0xdeadbeef {
				t.Fatal("overrun", kind)
			}
			for k, v := range dst[:m*4] {
				exp := int32(binary.LittleEndian.Uint32(frame[end+4*k:]))
				if v != exp {
					t.Fatal(row[0], kind, k, v, exp)
				}
			}
			total += 4 * m
		}
		if at != value(row[24]) || hash(frame) != row[21] || !slices.Equal(a, signed(frame[64:end-512])) ||
			!slices.Equal(b, signed(frame[end-512:end])) {
			t.Fatal("input changed", row[0])
		}
	}
	if total != 10437264 {
		t.Fatal("outputs", total)
	}
	t.Log(len(plans), "readers,", total, "outputs")
}
