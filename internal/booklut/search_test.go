package booklut

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"testing"
	"unsafe"
)

func TestInput(t *testing.T) {
	var w Workspace
	a := make([]int8, 128)
	for _, bad := range []struct{ n, m, cap int }{{128, 0, 256}, {127, 1, 256}, {128, 1, 384}, {128, 4097, 512}} {
		if _, _, err := w.Search(a[:bad.n], bad.m, bad.cap); err == nil {
			t.Fatal(bad)
		}
	}
	var order [128]byte
	if _, _, err := w.SearchOrdered(a, 1, 256, order); err == nil {
		t.Fatal("invalid order")
	}
	for _, x := range []int8{-128, -2, 2, 127} {
		a[127] = x
		if _, _, err := w.Search(a, 1, 256); err == nil {
			t.Fatal("invalid trit")
		}
	}
	a[127] = 0
	for i := range order {
		order[i] = byte(i)
	}
	if ord := Order(&[8128]uint16{}); ord != order {
		t.Fatal("distance tie order")
	}
	for _, limit := range []int{256, 512} {
		plans, _, err := w.SearchOrdered(a, 1, limit, order)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range plans[:limit/256] {
			if p.Terms != 0 || p.Slots != 128 || p.Size != 2 || len(p.Widths) != 128 || p.Commands > 0 {
				t.Fatalf("bad empty %d %d %d", p.Size, len(p.Widths), p.Slots)
			}
			q, e := p.AsDual()
			if e != nil || q.Size != 1 || !q.Dual {
				t.Fatal("dual")
			}
			if _, e = q.AsDual(); e == nil {
				t.Fatal("second conversion")
			}
		}
	}
}

func TestWindows(t *testing.T) {
	// Every signed width-eight word fits in these two complementary
	// halves up to an overall sign. Vary the suffix to cover all starts.
	const m = 3281
	a := make([]int8, cols*m)
	var order [128]byte
	for i := range order {
		order[i] = byte(127 - i)
	}
	for r := range m {
		x := 3280 + r
		for j := 7; j >= 0; j-- {
			a[cols*r+127-j] = int8(x%3) - 1
			x /= 3
		}
	}
	var w Workspace
	if !w.collect(a, order) {
		t.Fatal("input")
	}
	w.analyze(512)
	for size := 1; size <= width; size++ {
		p := w.win[0].part[size]
		if int(p.roots) != domain[size] || int(p.terms) != 3280-domain[8-size] {
			t.Fatal(size, p)
		}
	}
	for i := 8; i < cols; i++ {
		if w.win[i].part[1].roots != 0 {
			t.Fatal(i)
		}
	}
}

func same(a, b Plan) bool {
	return a.Dual == b.Dual && a.Slots == b.Slots && a.Terms == b.Terms && a.Size == b.Size &&
		a.Commands == b.Commands && bytes.Equal(a.Program, b.Program) &&
		bytes.Equal(a.Hints, b.Hints) && bytes.Equal(a.Widths, b.Widths)
}

func TestReused(t *testing.T) {
	var w Workspace
	for _, m := range []int{4096, 1, 31, 33, 63, 65, 127, 256} {
		a := make([]int8, m*cols)
		for i := range a {
			a[i] = int8((i*13+i/71)%3) - 1
		}
		full, _, e := w.Search(a, m, 512)
		if e != nil {
			t.Fatal(m, e)
		}
		small, _, e := w.Search(a, m, 256)
		if e != nil || !same(full[0], small[0]) {
			t.Fatal(m, e)
		}
		var d [8128]uint16
		distances(a, m, &d)
		known, _, e := w.SearchOrdered(a, m, 512, Order(&d))
		if e != nil || !same(full[0], known[0]) || !same(full[1], known[1]) {
			t.Fatal(m, e)
		}
	}
}

// Python sends the original signed matrix and independently calculated
// interval statistics, then the public plans' hashes. No timings are used.
func TestVerifySearch(t *testing.T) {
	value := os.Getenv("FMATRIX_BOOKLUT_VERIFY")
	if value == "" {
		t.Skip("optional Python audit")
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 128 {
		t.Fatal("sample count")
	}
	read := func(v any) {
		t.Helper()
		if e := binary.Read(os.Stdin, binary.LittleEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	var w Workspace
	fmt.Println("workspace", unsafe.Sizeof(w))
	for i := range n {
		var m uint32
		read(&m)
		if m < 1 || m > 4096 {
			t.Fatal("m")
		}
		a := make([]int8, int(m)*128)
		read(a)
		var order [128]byte
		read(&order)
		var d [8128]uint16
		distances(a, int(m), &d)
		if Order(&d) != order {
			t.Fatal(i, "column order")
		}
		ps, s, e := w.Search(a, int(m), 512)
		if e != nil {
			t.Fatal(i, e)
		}
		var expected [128][8][4]uint16
		read(&expected)
		for j := 0; j < cols; j++ {
			for size := 1; size <= min(width, cols-j); size++ {
				v := w.win[j].part[size]
				want := expected[j][size-1]
				if want[0] == 65535 && v.roots > capacity {
					continue
				}
				if [4]uint16{v.roots, v.terms, v.adds, uint16(v.cut)} != want {
					t.Fatalf("case %d at %d width %d got %+v want %v", i, j, size, v, want)
				}
			}
		}
		both, e := ps[0].AsDual()
		if e != nil {
			t.Fatal(i, e)
		}
		for id, p := range []Plan{ps[0], ps[1], both} {
			var meta [4]uint32
			var ph, hh [32]byte
			read(&meta)
			read(&ph)
			read(&hh)
			got := [4]uint32{uint32(p.Slots), uint32(p.Terms), uint32(p.Commands), uint32(p.Size)}
			if meta != got || sha256.Sum256(p.Program) != ph || sha256.Sum256(p.Hints) != hh {
				t.Fatalf("case %d id %d got %v want %v programOK=%t hintOK=%t widths %v", i, id, got, meta,
					sha256.Sum256(p.Program) == ph, sha256.Sum256(p.Hints) == hh, p.Widths)
			}
		}
		q, r, e := w.SearchOrdered(a, int(m), 256, order)
		if e != nil || !same(ps[0], q[0]) {
			t.Fatal(i, "limit 256", e)
		}
		for id, v := range []Stats{r, s} {
			fmt.Println("counts", i, 256*(id+1), v.Digits, v.WindowKeys, v.Projections, v.Intervals,
				v.Dominated, v.Infeasible, v.Candidates, v.Frontier, v.Attempts, v.Retries, v.Fallbacks,
				v.Scalar, v.Passes, v.Unconstrained, v.Exact, v.Restricted)
		}
	}
	if k, err := os.Stdin.Read(make([]byte, 1)); k != 0 || err != io.EOF {
		t.Fatal("trailing record")
	}
}

// Exercise the integer certificate separately from the interval builder.
// The coefficients here are generated, not taken from another corpus.
func TestCertificates(t *testing.T) {
	var w Workspace
	var rand uint32 = 0xbbc6d9a3
	draw := func() uint32 {
		rand ^= rand << 13
		rand ^= rand >> 17
		rand ^= rand << 5
		return rand
	}
	var order [128]byte
	for j := range order {
		order[j] = byte((j*53 + 17) % 128)
	}
	var direct, exact, reduced int
	for trial := 0; trial < 24; trial++ {
		m := 9 + int(draw()%220)
		a := make([]int8, m*cols)
		for j := range a {
			u := draw()
			if u%13 >= uint32(trial%13) {
				a[j] = 1 - 2*int8((u>>16)&1)
			}
		}
		plans, s, err := w.SearchOrdered(a, m, 512, order)
		if err != nil {
			t.Fatal(trial, err)
		}
		direct += s.Unconstrained
		exact += s.Exact
		reduced += s.Restricted
		// Also disable the local split dominance test.
		for i := range w.win {
			for j := 1; j <= width; j++ {
				w.win[i].part[j].dominated = false
			}
		}
		for n, cap := range []int{256, 512} {
			w.partition(cap, nil)
			full, ok := w.physical(a, order, cap)
			if !ok || !same(plans[n], full) {
				t.Fatalf("certificate or split pruning changed plan %d cap %d", trial, cap)
			}
		}
	}
	if direct == 0 || exact == 0 || reduced == 0 {
		t.Fatal("missing certificate case", direct, exact, reduced)
	}
}

// A block of four columns with eight roots that needs nine physical slots
// under both local write orders. Independent copies can exhaust the table.
func TestPhysicalRetry(t *testing.T) {
	const m = 512
	a := make([]int8, m*cols)
	keys := [8]int{1, 6, 7, 9, 22, 26, 34, 40}
	var r uint32 = 0x9a67b93d
	for i := 0; i < len(a); i += 4 {
		r ^= r << 13
		r ^= r >> 17
		r ^= r << 5
		q := keys[r&7]
		for j := 3; j >= 0; j-- {
			digit := (q+1)%3 - 1
			a[i+j] = int8(digit)
			q = (q - digit) / 3
		}
	}
	var order [128]byte
	for j := range order {
		order[j] = byte(j)
	}
	var w Workspace
	plans, s, err := w.SearchOrdered(a, m, 256, order)
	if err != nil || s.Retries != 1 || s.Attempts != 3 || s.Fallbacks != 0 {
		t.Fatal(s, err, plans[0].Widths)
	}
	if p := plans[0]; p.Slots != 255 || p.Terms != 16619 || p.Commands != 284 {
		t.Fatal("unexpected runner-up", p.Slots, p.Terms, p.Commands)
	}
	for i := range w.win {
		for j := 1; j <= width; j++ {
			w.win[i].part[j].dominated = false
		}
	}
	w.partition(256, nil)
	full, ok := w.physical(a, order, 256)
	if !ok || !same(full, plans[0]) {
		t.Fatal("retry altered the result")
	}
}
