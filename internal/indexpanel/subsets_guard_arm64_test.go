//go:build !purego && !armprobe && (darwin || linux)

package indexpanel

import "testing"

func TestSubsetScansBoundary(t *testing.T) {
	for q := 16; q <= 42; q++ {
		t.Run(string(rune('A'+q-16)), func(t *testing.T) {
			m := 15
			p := &SubsetTables{m: m, width: q, data: make([]byte, projectionBytes(m, q))}
			var starts [3]int
			total := 0
			for j := range 3 {
				starts[j] = total
				total += 1 << ((q + j) / 3)
			}
			work := bounded(t, make([]uint32, 2*total))
			for i := range work {
				work[i] = uint32(123456789*i + 13)
			}
			want := make([]int32, 4*m)
			for i := range m {
				var v [3]uint16
				var sum uint64
				for j, at := range starts {
					v[j] = uint16(((i + 1) * (123 + j*679)) & (1<<((q+j)/3) - 1))
					sum = roundAdd(sum, roundEntry(work, at+int(v[j])), false)
				}
				p.set(i, v)
				projectStore(want[4*i:], sum)
			}
			block := 8
			if q%2 == 0 {
				block = 4
			}
			if q >= 32 && q%4 == 0 {
				block = 2
			}
			for _, n := range []int{block, block + 1, m} {
				data := bounded(t, p.data[:projectionBytes(n, q)])
				dst := bounded(t, make([]int32, 4*n))
				done := subsetRowsNative(dst, data, work, starts, n, q)
				if done != n/block*block {
					t.Fatal("count", done)
				}
				for i := range dst {
					if (i < 4*done && dst[i] != want[i]) || (i >= 4*done && dst[i] != 0) {
						t.Fatal(q, n, i, dst[i], want[i])
					}
				}
			}
		})
	}
}

func TestSubsetFillBoundary(t *testing.T) {
	for n := 1; n <= 13; n++ {
		codes := bounded(t, make([]uint16, n))
		low := bounded(t, make([]uint32, 512))
		high := bounded(t, make([]uint32, 512))
		for i := range low {
			low[i] = uint32(i * i)
			high[i] = uint32(0xffffffff - i)
		}
		for i := range codes {
			codes[i] = uint16(65535 - 513*i)
		}
		out := bounded(t, make([]uint32, 2*n))
		if !subsetFillNative(out, low, high, codes) {
			t.Fatal("assembly")
		}
		for i, x := range codes {
			want := roundAdd(roundEntry(low, int(byte(x))), roundEntry(high, int(x>>8)), false)
			if roundEntry(out, i) != want {
				t.Fatal(n, i)
			}
		}
	}
}

func TestSubsetRunBoundary(t *testing.T) {
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 11, 12, 15, 16, 31, 63, 64, 65, 127, 128} {
		order := bounded(t, make([]byte, n))
		low := bounded(t, make([]uint32, 2*n))
		high := bounded(t, make([]uint32, 256))
		for i := range low {
			low[i] = uint32(790001*i + 7)
		}
		for i := range high {
			high[i] = ^uint32(7919 * i)
		}
		for i := range order {
			order[i] = byte(n - 1 - i)
		}
		cmd := bounded(t, []uint32{uint32(127<<16 | n<<8), uint32(1<<8 | n - 1)})
		scratch := bounded(t, make([]uint32, n*2))
		out := bounded(t, make([]uint32, 2*(n+1)))
		if !runFillNative(out, low, high, scratch, order, cmd) {
			t.Fatal("arm64")
		}
		for i := range n {
			want := roundAdd(roundEntry(low, n-i-1), roundEntry(high, 127), false)
			if roundEntry(out, i) != want {
				t.Fatal("body", i, n)
			}
		}
		if roundEntry(out, n) != roundAdd(roundEntry(low, 0), roundEntry(high, 0), false) {
			t.Fatal("last", n)
		}
	}
}

func TestSubsetOrbitBoundary(t *testing.T) {
	for id, u := range orbitPrograms {
		w := bounded(t, make([]uint32, 2*u.entries))
		cols := bounded(t, make([]byte, u.cols))
		b := bounded(t, make([]int8, 4*256))
		for j := range cols {
			cols[j] = byte(254 - j)
		}
		for j := range b {
			b[j] = int8(j*79 + j/7)
		}
		bias := 0
		if id == 0 || id == 2 || id == 4 {
			bias = 16
		}
		if !orbitNative(byte(id), w, b, cols, 255, bias) {
			t.Fatal("arm64")
		}
		ref := make([]uint32, len(w))
		u.scalar(ref, b, cols, 255, bias)
		for i, x := range w {
			if x != ref[i] {
				t.Fatal(id, i)
			}
		}
	}
}
