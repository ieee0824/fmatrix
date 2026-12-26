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
