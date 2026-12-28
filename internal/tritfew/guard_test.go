package tritfew

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/bits"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"fmatrix/internal/tritone"
)

func guardSame(t *testing.T, a []int8) Reader {
	t.Helper()
	m := len(a) / 128
	u, err := Guard(a, m)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Choose(a, m)
	if err != nil || v.Bytes() != u.Bytes() || v.WorkLen1() != u.WorkLen1() ||
		u.Bytes() != u.BackingBytes() || u.Bytes() > 32*m || u.WorkLen1() > 512 {
		t.Fatalf("capacity or choice m=%d %v", m, err)
	}
	switch q := v.(type) {
	case *Plan:
		p, ok := u.(*Plan)
		if !ok || !bytes.Equal(p.data, q.data) || p.table != q.table {
			t.Fatalf("wrong few stream m=%d", m)
		}
	case *tritone.Plan:
		p, ok := u.(*tritone.Plan)
		if !ok || p.Signs() != q.Signs() {
			t.Fatalf("wrong fixed stream m=%d", m)
		}
	default:
		t.Fatal("unexpected reader")
	}
	return u
}

func TestGuardFields(t *testing.T) {
	if len(guardCounts) != 256 {
		t.Fatal("lookup length")
	}
	for mask, v := range guardCounts {
		h := 0
		for _, group := range []int{7, 56, 192} {
			if mask&group != 0 {
				h++
			}
		}
		if int(v) != bits.OnesCount8(uint8(mask))+h*256 {
			t.Fatal("entry", mask)
		}
	}
	var data [131]int8
	for field := range 6561 {
		tail := field
		mask := 0
		for j := range 8 {
			x := int8(tail%3) - 1
			tail /= 3
			if x != 0 {
				mask |= 1 << j
			}
			data[j] = x
		}
		var fieldBytes [8]byte
		for j := range fieldBytes {
			fieldBytes[j] = byte(data[j])
		}
		if int(guardKey(binary.LittleEndian.Uint32(fieldBytes[:]), binary.LittleEndian.Uint32(fieldBytes[4:]))) != mask {
			t.Fatalf("wrong projection %d", field)
		}
		var n [1]uint16
		guardCountGo(n[:], data[:128])
		if n[0] != guardCounts[mask] {
			t.Fatalf("field %d got %d", field, n[0])
		}
	}
	for off := range 4 {
		for j := range data {
			data[j] = int8(37*j + 13)
		}
		row := data[off : off+128]
		var v [1]uint16
		guardCount(v[:], row)
		if v[0] != 64+48*256 {
			t.Fatalf("low-bit projection offset %d got %d", off, v[0])
		}
	}
}

func TestGuardRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(141772))
	for _, m := range []int{1, 2, 7, 8, 9, 31, 32, 33, 63, 64, 65, 509, 4095, 4096} {
		for _, n := range []int{0, 3, 19, 20, 30, 31, 42, 126, 127, 128, -1} {
			offset := (n + m) & 3
			a := make([]int8, 128*m+offset)[offset:]
			for i := range m {
				nnz := n
				if nnz < 0 {
					nnz = rng.Intn(129)
				}
				for j := range nnz {
					k := j
					if i%2 == 1 {
						k = (37*j + i) & 127
					}
					a[128*i+k] = int8(1 - 2*rng.Intn(2))
				}
			}
			guardSame(t, a)
		}
	}
}

// In the first case one shorter direct record ties the fixed price.
// In the second case all 78 records use 32 bytes, so fixed wins the tie.
func TestGuardTies(t *testing.T) {
	for _, tc := range []struct {
		m, s, t int
		fixed   bool
	}{{6, 1, 23, false}, {78, 16, 30, true}} {
		a := make([]int8, 128*tc.m)
		for i := range tc.m {
			if i < tc.s {
				for j := range tc.t {
					a[128*i+8*(j/3)+(j%3)*3] = 1
				}
			} else {
				for j := range 128 {
					a[128*i+j] = 1
				}
			}
		}
		p, err := PackOptimal(a, tc.m)
		if err != nil {
			t.Fatal(err)
		}
		r, k := p.Cost()
		if r+k != 876+166*tc.m {
			t.Fatal("bad tie example")
		}
		if _, ok := guardSame(t, a).(*tritone.Plan); ok != tc.fixed {
			t.Fatal("wrong tie resolution")
		}
	}
}

func TestGuardBlockTie(t *testing.T) {
	const m = 35
	a := make([]int8, 128*m)
	for i := range 31*128 + 51 {
		a[i] = 1
	}
	_, seen, _ := guardEstimate(a, m)
	if _, ok := guardSame(t, a).(*Plan); !ok || seen != m {
		t.Fatal("exact boundary must inspect the remaining rows")
	}
	for i := range 128 {
		a[32*128+i] = 1
	}
	if _, ok := guardSame(t, a).(*tritone.Plan); !ok {
		t.Fatal("one more dense row must switch the winner")
	}
}

func TestGuardSampleWorstCase(t *testing.T) {
	const m = 4096
	a := make([]int8, m*128)
	for i := range 8 {
		j := (2*i + 1) * m / 16
		for k := range 128 {
			if i < 6 || 3*(k/8)+(k%8)/3 < 20+5*(i-6) {
				a[128*j+k] = 1
			}
		}
	}
	p, ok := guardSame(t, a).(*Plan)
	if !ok {
		t.Fatal("sample adversary selected wrong reader")
	}
	r, s := p.Cost()
	if r+s != 43087 {
		t.Fatal(r + s)
	}
}

// Even in the adverse case where 403 trailing zeros repeatedly delay
// the decision, the last row can still change the winning reader.
func TestGuardEarliest(t *testing.T) {
	const m = 4096
	const first = (156*m-2)/173 + 1
	a := make([]int8, m*128)
	for i := range (first - 1) * 128 {
		a[i] = 1
	}
	if _, n, fixed := guardEstimate(a, m); n != m || fixed {
		t.Fatal(n, fixed)
	}
	guardSame(t, a)
	for _, k := range []int{first, first + 1, m - 1, m} {
		r := a[(k-1)*128 : k*128]
		for i := range r {
			r[i] = 1
		}
		if _, n, fixed := guardEstimate(a, m); n != k || !fixed {
			t.Fatal(k, n, fixed)
		}
		guardSame(t, a)
		clear(r)
	}
}

func TestGuardStopsAndValidation(t *testing.T) {
	const m = 4096
	for _, value := range []int8{0, 1} {
		a := make([]int8, 128*m)
		for i := range a {
			a[i] = value
		}
		_, seen, fixed := guardEstimate(a, m)
		if (value == 0 && (seen != m || fixed)) || (value == 1 && (seen >= m || !fixed)) {
			t.Fatalf("prefix n=%d fixed=%v", seen, fixed)
		}
		for _, idx := range []int{0, 1, 127, len(a) - 1} {
			for _, bad := range []int8{-128, -2, 2, 127} {
				a[idx] = bad
				if p, e := Guard(a, m); e != ErrTrit || p != nil {
					t.Fatalf("bad byte %d %d", idx, bad)
				}
				a[idx] = value
			}
		}
	}
	for _, m := range []int{-1, 0, 2, 4097} {
		if p, e := Guard(make([]int8, 128), m); p != nil || e != ErrShape {
			t.Fatal("shape", m)
		}
	}
}

func TestGuardDevelopment(t *testing.T) {
	if os.Getenv("TRITGUARD_FIXTURES") != "1" {
		t.Skip("set TRITGUARD_FIXTURES=1 with the 56 onecol panels available")
	}
	src, e := os.Open("../../results/row-order/onecol/cases.csv")
	if e != nil {
		t.Fatal(e)
	}
	defer src.Close()
	records, e := csv.NewReader(src).ReadAll()
	if e != nil || len(records) != 57 {
		t.Fatal("case list", e)
	}
	var rows, seen, left, one, early int
	for _, rec := range records[1:] {
		name := rec[0]
		if filepath.Base(name) != name || !strings.HasPrefix(name, "onecol-") {
			t.Fatal(name)
		}
		m, e := strconv.Atoi(rec[3])
		if e != nil || m < 1 || m > 4096 {
			t.Fatal(name, m)
		}
		frame, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if e != nil {
			t.Fatal(e)
		}
		mid := 64 + 128*m
		if len(frame) < mid+512+16*m || fmt.Sprintf("%x", sha256.Sum256(frame)) != rec[11] {
			t.Fatal(name, "frame")
		}
		a := make([]int8, 128*m)
		for j := range a {
			a[j] = int8(frame[64+j])
		}
		p := guardSame(t, a)
		_, n, _ := guardEstimate(a, m)
		if _, ok := p.(*tritone.Plan); ok {
			one++
		}
		if n < m {
			early++
		}
		rows += m
		seen += n
		left += p.Bytes()
		w := make([]uint32, p.WorkLen1())
		out := make([]int32, m)
		for c := range 4 {
			var b [128]int8
			for j := range b {
				b[j] = int8(frame[mid+128*c+j])
			}
			if e := p.Mul1(out, b[:], w); e != nil {
				t.Fatal(e)
			}
			for j, v := range out {
				if v != int32(binary.LittleEndian.Uint32(frame[mid+512+4*(m*c+j):])) {
					t.Fatal(name, c, j)
				}
			}
		}
	}
	if rows != 101232 || left != 2744669 || one != 35 || early != 35 || seen != 94220 {
		t.Fatal(rows, left, one)
	}
	t.Logf("rows=%d seen=%d early panels=%d one=%d left=%d", rows, seen, early, one, left)
}
