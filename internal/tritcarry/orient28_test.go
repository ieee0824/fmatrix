package tritcarry

import (
	"slices"
	"testing"
)

func testOrientWord(t [5]int8, order [5]int8) (u [5]int8) {
	for j, r := range order {
		if r < 0 {
			u[j] = -t[-r-1]
		} else {
			u[j] = t[r-1]
		}
	}
	return
}

func TestOrient28Table(t *testing.T) {
	h := getOrient28()
	seen := make(map[[5]int8]bool)
	for id, o := range h.items {
		var set uint
		for _, v := range o.row {
			if v < 0 {
				v = -v
			}
			if v < 1 || v > 5 {
				t.Fatal(id, o.row)
			}
			set |= 1 << (v - 1)
		}
		if set != 31 || seen[o.row] {
			t.Fatal(id, o.row)
		}
		seen[o.row] = true
		good := 0
		for _, w := range low28Words() {
			p := low28Byte(w)
			u := testOrientWord(w, o.row)
			if o.encode(p) != low28Byte(u) || id == 0 && u != w {
				t.Fatal(id, w, u)
			}
			exact := true
			for _, b := range [...]int{1, 3, 9, 27, 82} {
				y := 0
				for j, c := range [...]int{1, -3, 9, 28, 84} {
					y += int(u[j]) * int(int8(c*b))
				}
				if y < -128 || y > 127 {
					exact = false
				}
			}
			if (h.veto[byte(p)][id/64]&(1<<uint(id%64)) != 0) == exact {
				t.Fatal(id, w, p)
			}
			if exact {
				good++
			}
		}
		if good != 206 {
			t.Fatal(id, good)
		}
	}
}

// Manufacture a stream supported on precisely the alphabet of each
// header. Check the high bits of the last word and both interleaves.
func TestOrient28Choose(t *testing.T) {
	h := getOrient28()
	for id, o := range h.items {
		for parity := range 2 {
			z := make([]int8, 512)
			n := 0
			for i, w := range low28Words() {
				z[16*(i/8)+8*(1-parity)+i%8] = low28Byte(w)
				if !low28Exception[byte(low28Byte(testOrientWord(w, o.row)))] {
					z[16*(n/8)+8*parity+n%8] = low28Byte(w)
					n++
				}
			}
			got := h.choose(z, parity)
			if got < 0 || got > id || h.choose(z, 1-parity) != -1 {
				t.Fatal(id, got, parity)
			}
			for i := 0; i < got; i++ {
				possible := true
				for _, w := range low28Words() {
					if !low28Exception[byte(low28Byte(testOrientWord(w, o.row)))] && low28Exception[byte(low28Byte(testOrientWord(w, h.items[i].row)))] {
						possible = false
						break
					}
				}
				if possible {
					t.Fatal("missed earlier header", id, got, i)
				}
			}
		}
	}
}

var orientBadFive = [5][5]int8{
	{-1, -1, -1, -1, 1}, {1, 1, 1, -1, 1}, {1, -1, -1, 1, 1}, {-1, 1, -1, 1, 1}, {-1, -1, 1, 1, 1},
}

func testOrient28Product(t *testing.T, m, k int, mode string) {
	t.Helper()
	words := low28Words()
	a := make([]int8, m*k)
	orig := 0
	for g := 0; 10*g < m; g++ {
		for parity := range 2 {
			for x := range k {
				w := [5]int8{1, 0, -1, 0, -1} // -92 is an exception
				switch mode {
				case "easy":
					w = [5]int8{1, 0, 0, 0, 1}
				case "blocked":
					w = orientBadFive[x%5]
				case "mixed":
					switch g % 4 {
					case 0:
						if parity == 1 {
							w = [5]int8{}
						}
					case 1:
						if parity == 1 {
							w = orientBadFive[x%5]
						}
					case 2:
						w = orientBadFive[(x+parity)%4]
					case 3:
						if parity == 0 {
							w = orientBadFive[x%5]
						}
					}
				case "max":
					if parity == 1 {
						w = [5]int8{-1, 0, 1, 0, 1}
					}
				case "all":
					o := getOrient28().items[(2*g+parity)%orientations]
					w = words[x%243]
					if low28Exception[byte(low28Byte(testOrientWord(w, o.row)))] {
						w = [5]int8{}
					}
				}
				for j, v := range w {
					if row := 10*g + 2*j + parity; row < m {
						a[row*k+x] = v
					}
				}
			}
		}
		if g < m/10 && (mode == "easy" || mode == "max" || mode == "all" || mode == "mixed" && g%2 == 0) {
			orig++
		}
	}

	before := slices.Clone(a)
	base, err := PackColumns(a, m, k, Lookup28, false)
	if err != nil {
		t.Fatal(err)
	}
	v, err := PackOrient28(a, m, k)
	if err != nil || !slices.Equal(before, a) {
		t.Fatal(m, k, err)
	}
	fast, total, changed := v.Blocks()
	if fast != orig || total != m/10 {
		t.Fatal(mode, m, k, fast, total, orig)
	}
	extra := 0
	if changed > 0 {
		extra = 2 * total
	}
	if fast > 0 && fast < total {
		extra += (total + 7) / 8
	}
	if v.Bytes() != base.Bytes()+extra || v.BackingBytes() != base.BackingBytes()+extra {
		t.Fatal(mode, m, k, v.Bytes(), base.Bytes(), extra)
	}
	if (mode == "easy" || mode == "blocked") && changed != 0 || mode == "max" && changed != 2*total {
		t.Fatal(mode, m, changed)
	}
	for i := 0; i < total; i++ {
		if !v.linear.eligible(i) {
			if !slices.Equal(base.core.data[i*2*k:(i+1)*2*k], v.linear.core.data[i*2*k:(i+1)*2*k]) {
				t.Fatal("partial rewrite", i)
			}
		}
	}
	snap := slices.Clone(v.linear.core.data)
	labels := slices.Clone(v.labels)
	for _, n := range []int{1, 2} {
		b, dst := make([]int8, k*n), make([]int32, m*n+2)
		for j := range b {
			b[j] = int8(j*17 - j/11)
			if mode == "max" || j%9 == 2 {
				b[j] = -128
				if n == 2 && j%2 == 1 {
					b[j] = 127
				}
			}
		}
		keep := slices.Clone(b)
		want := streamReference(a, b, m, k, n)
		for _, f := range []func([]int32, []int8, int) error{v.Mul, v.MulLookup} {
			for i := range dst {
				dst[i] = 0x12345678
			}
			run := func() {
				if err := f(dst[1:len(dst)-1], b, n); err != nil {
					t.Fatal(err)
				}
			}
			run()
			if dst[0] != 0x12345678 || dst[len(dst)-1] != 0x12345678 || !slices.Equal(dst[1:len(dst)-1], want) || !slices.Equal(keep, b) || !slices.Equal(snap, v.linear.core.data) || !slices.Equal(labels, v.labels) {
				t.Fatal(mode, m, k, n)
			}
			if m == 200 && testing.AllocsPerRun(3, run) != 0 {
				t.Fatal("allocated in product")
			}
		}
	}
}

func TestOrient28Products(t *testing.T) {
	for _, m := range []int{1, 8, 10, 18, 19, 20, 49, 81, 91, 200} {
		for _, mode := range []string{"easy", "blocked", "mixed"} {
			testOrient28Product(t, m, 128, mode)
		}
	}
	testOrient28Product(t, 880, 256, "all")
	testOrient28Product(t, 40, MaxInner, "max")
}

func TestOrient28Errors(t *testing.T) {
	a := make([]int8, 1280)
	if _, e := PackOrient28(a[:1279], 10, 128); e == nil {
		t.Fatal("short input")
	}
	a[1279] = 2
	if _, e := PackOrient28(a, 10, 128); e == nil {
		t.Fatal("invalid trit")
	}
	a[1279] = 1
	p, e := PackOrient28(a, 10, 128)
	if e != nil {
		t.Fatal(e)
	}
	b, dst := make([]int8, 128), make([]int32, 10)
	var empty Orient28
	if (*Orient28)(nil).Mul(dst, b, 1) != ErrShape || empty.MulLookup(dst, b, 1) != ErrShape || p.Mul(dst, b, 3) != ErrShape || p.Mul(dst[:9], b, 1) != ErrShape || p.MulLookup(dst, b[:127], 1) != ErrShape {
		t.Fatal("invalid shape")
	}
}
