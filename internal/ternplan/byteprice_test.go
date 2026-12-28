package ternplan

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"fmatrix/internal/indexpanel"
)

// This oracle follows the physical entries one row at a time. It uses the
// two separate list tariffs, without bit planes or byteDiscount.
func bytePriceOracle(t *testing.T, a []int8, c Candidate) BytePrice {
	t.Helper()
	m, d := len(a)/128, len(c.Program)/4
	wide := c.Right() > 2048
	banks := 1
	if wide {
		banks++
	}
	lists, base, right := 2*banks, 13, 315
	if c.Dual {
		lists, base, right = banks, 10, 616
	}
	if wide {
		base += 2
	}
	if d > 0 {
		right += 10 + 11*d + 2*((d+7)/8)
		if c.Dual {
			right++
		}
	}
	price := BytePrice{Bytes: 4 * d, Instructions: right + 12 + m*base}
	for i := range m {
		var slots [512]int8
		copy(slots[:], a[128*i:128*i+128])
		for j := range d {
			op := binary.LittleEndian.Uint32(c.Program[4*j:])
			x, y, z := int(op%512), int(op/512%512), int(op>>23)
			sign := int8(1 - 2*int(op>>19&1))
			if c.Dual {
				sign = int8(1 - 2*(y%2))
				x, y, z = x/2, y/2, z/2
			}
			v := slots[x]
			if v != 0 && v == sign*slots[y] {
				slots[x], slots[y] = 0, 0
			} else {
				v = 0
			}
			if slots[z] != 0 {
				t.Fatal("overwrite in oracle")
			}
			slots[z] = v
		}
		var counts [4]int
		for j, x := range slots[:c.Slots] {
			if x == 0 {
				continue
			}
			if c.Dual {
				counts[2*j/256]++
			} else if x < 0 {
				counts[j/256]++
			} else {
				counts[lists-1-j/256]++
			}
		}
		row := lists
		for _, n := range counts[:lists] {
			row += n
			if n < 8 {
				price.Instructions += 5 + 5*n
			} else {
				price.Instructions += 11 + 17*(n/4) + 5*(n%4)
			}
		}
		price.Bytes += row
		price.Peak = max(price.Peak, row)
	}
	return price
}

func compareBytePrice(t *testing.T, a []int8, c Candidate) (BytePrice, *indexpanel.TritByteBook) {
	t.Helper()
	m := len(a) / 128
	got, err := c.BytePrice(a, m)
	if err != nil {
		t.Fatal(c.Method, m, err)
	}
	want := bytePriceOracle(t, a, c)
	if got != want {
		t.Fatal(c.Method, m, got, want)
	}
	p, err := indexpanel.PackTritByteBook(a, m, 128, c.Dual, c.Slots, c.Bytes, c.Program)
	if err != nil || p.Bytes() != got.Bytes || p.BackingBytes() != got.Bytes || p.WorkLen4()*4 != c.Right() {
		t.Fatal("retained bytes or table", c.Method, m, err)
	}
	return got, p
}

func TestBytePriceLengths(t *testing.T) {
	for n := 0; n <= 128; n++ {
		want := 5 + 5*n
		if n >= 8 {
			want = 11 + 17*(n/4) + 5*(n%4)
		}
		if got := 5 + 5*n - 3*byteDiscount(n); got != want {
			t.Fatal("list", n, got, want)
		}
	}
	// Counts for every possible set of sixteen rows. The maximum
	// population per row is 128, which must stay in its own byte.
	for mask := range 65536 {
		var a [4]uint32
		byteAccumulate(&a, uint32(mask))
		for i := range 16 {
			if int(byte(a[i/4]>>(8*(i%4)))) != mask>>i&1 {
				t.Fatal("counter lane", mask, i)
			}
		}
	}
	var all [4]uint32
	for range 128 {
		byteAccumulate(&all, 65535)
	}
	for _, v := range all {
		if v != 0x80808080 {
			t.Fatal("counter carry", all)
		}
	}
}

func TestBytePrice(t *testing.T) {
	for _, method := range []Method{Plain2, Plain4, PDual2, PDual4} {
		dual := method == PDual2 || method == PDual4
		headers, cap := 2, method.Limit()/8
		if dual {
			headers, cap = 1, cap/2
		}
		for _, m := range []int{1, 15, 16, 17, 129, 4096} {
			a := make([]int8, 128*m)
			nnz := 0
			for i := range m {
				for j := range (37*i + 128) % 129 {
					a[i*128+j] = int8(1 - 2*((i+j/7)&1))
					nnz++
				}
			}
			for _, slots := range []int{128, cap} {
				c := Candidate{Method: method, Dual: dual, Slots: slots, Terms: nnz, Bytes: headers*m + 2*nnz}
				compareBytePrice(t, a, c)
			}
		}
		// A signed source alias and a second pair in the highest available
		// slot. Rows after the first tile exercise both signs and empty rows.
		const m = 35
		a := make([]int8, m*128)
		terms := 0
		for i := range m {
			if i%5 == 0 {
				continue
			}
			x := int8(1 - 2*(i&1))
			a[128*i], a[128*i+1] = x, -x
			a[128*i+2], a[128*i+3] = x, x
			terms += 2
			for j := 4; j < 4+3*i; j++ {
				a[128*i+j] = x
				terms++
			}
		}
		z := cap - 1
		if z == 127 {
			z = 2
		}
		ops := [2]uint32{1<<9 | 1<<19, uint32(2 | 3<<9 | z<<23)}
		if dual {
			ops = [2]uint32{3 << 9, uint32(4 | 6<<9 | 2*z<<23)}
		}
		program := binary.LittleEndian.AppendUint32(nil, ops[0])
		program = binary.LittleEndian.AppendUint32(program, ops[1])
		c := Candidate{Method: method, Dual: dual, Slots: cap, Terms: terms,
			Bytes: 8 + headers*m + 2*terms, Program: program, Build: -1, Scan: -123}
		before, saved := slices.Clone(a), slices.Clone(c.Program)
		compareBytePrice(t, a, c)
		if !slices.Equal(before, a) || !slices.Equal(saved, c.Program) {
			t.Fatal("mutated input")
		}
		if n := testing.AllocsPerRun(20, func() {
			if _, err := c.BytePrice(a, m); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Fatal("allocations", n)
		}
	}
}

func TestBytePriceErrors(t *testing.T) {
	var a [128]int8
	a[0] = 1
	base := Candidate{Method: Plain2, Slots: 128, Terms: 1, Bytes: 4}
	bad := func(c Candidate, x []int8, m int) {
		t.Helper()
		if r, err := c.BytePrice(x, m); r != (BytePrice{}) || err != ErrChoice {
			t.Fatal("accepted", c, r, err)
		}
	}
	bad(base, a[:], 0)
	bad(base, a[:], 4097)
	bad(base, a[:127], 1)
	for _, edit := range []func(*Candidate){
		func(c *Candidate) { c.Method = LUT2 },
		func(c *Candidate) { c.Dual = true },
		func(c *Candidate) { c.Hints = []byte{1} },
		func(c *Candidate) { c.Bytes++ },
		func(c *Candidate) { c.Terms, c.Bytes = 2, 6 },
		func(c *Candidate) { c.Slots = 127 },
		func(c *Candidate) { c.Slots = 257 },
		func(c *Candidate) { c.Program, c.Bytes = []byte{0}, 5 },
	} {
		c := base
		edit(&c)
		bad(c, a[:], 1)
	}
	for _, op := range []uint32{0, 1<<9 | 1<<18, 1<<9 | 1<<21, 128<<9 | 128<<23, 1<<9 | 256<<23, 1 << 9} {
		c := base
		c.Slots, c.Bytes, c.Program = 256, 8, binary.LittleEndian.AppendUint32(nil, op)
		bad(c, a[:], 1)
	}
	for _, op := range []uint32{1 | 2<<9, 2<<9 | 1<<19, 2<<9 | 1<<23} {
		c := Candidate{Method: PDual2, Dual: true, Slots: 128, Terms: 1, Bytes: 7,
			Program: binary.LittleEndian.AppendUint32(nil, op)}
		bad(c, a[:], 1)
	}
	for _, v := range []int8{-128, -2, 2, 127} {
		a[0] = v
		bad(base, a[:], 1)
	}
	// The last row still needs x. Its term would silently disappear if
	// destination alias validation did not run on the partial tile.
	tail := make([]int8, 17*128)
	for i := range 16 {
		tail[i*128], tail[i*128+1] = 1, 1
	}
	tail[16*128] = 1
	c := Candidate{Method: Plain2, Slots: 128, Terms: 16, Bytes: 4 + 2*17 + 2*16,
		Program: binary.LittleEndian.AppendUint32(nil, 1<<9)}
	bad(c, tail, 17)
	tail[16*128] = -2
	bad(c, tail, 17)
}

func TestBytePriceSameTerms(t *testing.T) {
	// Same total and peak, but a single long list gets a full-word discount.
	a := make([]int8, 128)
	for i := range 12 {
		a[i] = 1
	}
	c := Candidate{Method: Plain2, Slots: 128, Terms: 12, Bytes: 26}
	one, _ := compareBytePrice(t, a, c)
	for i := range 6 {
		a[i] = -1
	}
	two, _ := compareBytePrice(t, a, c)
	if one.Bytes != two.Bytes || one.Peak != two.Peak || one.Instructions+3 != two.Instructions {
		t.Fatal(one, two)
	}

	// The same 12 references can also be spread across two rows.
	a = append(a, make([]int8, 128)...)
	c.Bytes += 2
	full, _ := compareBytePrice(t, a, c)
	copy(a[128:], a[6:12])
	clear(a[6:12])
	split, _ := compareBytePrice(t, a, c)
	if full.Bytes != split.Bytes || full.Peak != 14 || split.Peak != 8 {
		t.Fatal(full, split)
	}
}

func TestBytePriceWideCost(t *testing.T) {
	// A wide plain table needs two more bytes per row, even if the extra
	// bank supplies just one term. Compact IDs can then make the row larger.
	const m = 17
	a := make([]int8, 128*m)
	for i := range m {
		a[i*128], a[i*128+1] = 1, 1
	}
	for _, z := range []int{255, 256} {
		c := Candidate{Method: Plain4, Slots: z + 1, Terms: m, Bytes: 4 + 4*m,
			Program: binary.LittleEndian.AppendUint32(nil, 1<<9|uint32(z)<<23)}
		price, _ := compareBytePrice(t, a, c)
		want := 3
		if z == 256 {
			want = 5
		}
		if price.Bytes != 4+want*m || price.Peak != want {
			t.Fatal(z, price)
		}
	}
}

// Use only the original 26 development panels. Search from A alone, then check
// that the resulting program, packed bytes, work area and product all agree.
func TestBytePriceAudit(t *testing.T) {
	if os.Getenv("FMATRIX_TRIT_BYTE_PRICE_AUDIT") != "1" {
		t.Skip("requires local book development frames")
	}
	read := func(name string) [][]string {
		f, err := os.Open("../../results/row-order/book/" + name + ".csv")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows[1:]
	}
	num := func(s string) int {
		x, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	toInt8 := func(s []byte) []int8 {
		a := make([]int8, len(s))
		for i, x := range s {
			a[i] = int8(x)
		}
		return a
	}
	cases, plans := read("cases"), read("plans")
	if len(cases) != 26 || len(plans) != 520 {
		t.Fatal("unexpected development cohort")
	}
	h := sha256.New()
	var w Workspace
	var programs, outputs int
	for i, row := range cases {
		name, m := row[0], num(row[2])
		data, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != row[13] {
			t.Fatal(name, err)
		}
		end := 64 + 128*m
		a := toInt8(data[64:end])
		list, err := w.Search(a, m, Pairs)
		if err != nil {
			t.Fatal(name, err)
		}
		b, answer := toInt8(data[end:end+512]), data[end+512:end+512+16*m]
		for j, c := range list[:PDual4+1] {
			rec := plans[20*i+9+j]
			if rec[0] != name || rec[1] != c.Method.String() || num(rec[3]) != c.Terms ||
				num(rec[7]) != c.Bytes || num(rec[8]) != c.Right() || (rec[9] == "1") != c.Dual ||
				num(rec[10]) != c.Slots || num(rec[11])*4 != len(c.Program) ||
				rec[14] != fmt.Sprintf("%x", sha256.Sum256(c.Program)) {
				t.Fatal(name, j, "different program")
			}
			price, plan := compareBytePrice(t, a, c)
			if price.Instructions <= c.Instructions() {
				t.Fatal(name, c.Method, "unexpected instruction saving")
			}
			var buf [12]byte
			for i, x := range []int{price.Bytes, price.Peak, price.Instructions} {
				binary.LittleEndian.PutUint32(buf[4*i:], uint32(x))
			}
			h.Write(buf[:])
			got := make([]int32, 4*m)
			if err := plan.Mul4(got, b, make([]uint32, plan.WorkLen4())); err != nil {
				t.Fatal(name, c.Method, err)
			}
			for i, x := range got {
				if x != int32(binary.LittleEndian.Uint32(answer[4*i:])) {
					t.Fatal(name, c.Method, i, x)
				}
			}
			programs++
			outputs += len(got)
		}
	}
	digest := fmt.Sprintf("%x", h.Sum(nil))
	// Independently generated from the complete streams by trit_byte_price.py.
	if programs != 104 || outputs != 4*4*34738 ||
		digest != "b54d36752785cd9db2818a3a9f73ecfea4f6f6679c7d943093bb42ed2282233d" {
		t.Fatal(programs, outputs, digest)
	}
	t.Log("programs", programs, "outputs", outputs, digest)
}
