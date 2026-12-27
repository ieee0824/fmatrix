//go:build !armprobe

package indexpanel

import (
	"math"
	"slices"
	"testing"
)

func TestPitchLayouts(t *testing.T) {
	const m, k = 259, 128
	a := make([]int8, m*k)
	keys := make([]byte, m*16)
	for i := range m {
		for g := range 16 {
			// Each group visits all 256 selectors. Finish with an
			// empty row, a full row and a three-column paint row.
			key := byte(i*(2*g+1) + g*13)
			switch i {
			case 256:
				key = 0
			case 257:
				key = 255
			case 258:
				key = 0
				if g == 0 || g == 8 || g == 15 {
					key = 1 << (g & 7)
				}
			}
			keys[16*i+g] = key
			for j := range 8 {
				a[i*k+8*g+j] = int8(key >> j & 1)
			}
		}
	}
	const words = 34720 / 4
	for _, pitch := range []int{2048, 2080, 2112, 2176} {
		for _, offset := range []int{0, 32} {
			p, err := PackPitch(a, m, k, pitch, offset)
			if err != nil {
				t.Fatal(err)
			}
			if p.Bytes() != 16*m || p.WorkLen4() != words || !slices.Equal(p.rows, keys) {
				t.Fatal("layout", pitch, offset)
			}
			buf := make([]uint32, words+3)
			expected := make([]uint32, len(buf))
			out := make([]int32, 4*m+2)
			b := make([]int8, 4*k)
			for pass := range 2 {
				for j := range k {
					b[4*j], b[4*j+1] = -128, 127
					b[4*j+2], b[4*j+3] = int8(19*j+pass), int8(11*j-15*pass)
				}
				want := make([]int32, 4*m)
				for i, x := range a {
					for lane := range 4 {
						want[4*(i/k)+lane] += int32(x) * int32(b[4*(i%k)+lane])
					}
				}
				// Adjacent uint32 slices give both doubleword alignments.
				// Check every table entry independently, including gaps.
				for _, shift := range []int{1, 2} {
					for j := range buf {
						buf[j] = 0xa5a50000 + uint32(j)
					}
					copy(expected, buf)
					for g := range 16 {
						for key := range 256 {
							var sum [4]int16
							for j := range 8 {
								if key&(1<<j) != 0 {
									for lane := range 4 {
										sum[lane] += int16(b[4*(8*g+j)+lane])
									}
								}
							}
							at := shift + (offset+pitch*g)/4 + 2*key
							for pair := range 2 {
								expected[at+pair] = uint32(uint16(sum[2*pair])) | uint32(uint16(sum[2*pair+1]))<<16
							}
						}
					}
					for j := range out {
						out[j] = 99999
					}
					if err := p.Mul4(out[1:1+4*m], b, buf[shift:shift+words:shift+words]); err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(expected, buf) {
						t.Fatal("workspace", pitch, offset, pass, shift)
					}
					if !slices.Equal(out[1:1+4*m], want) || out[0] != 99999 || out[4*m+1] != 99999 {
						t.Fatal("result", pitch, offset, pass, shift)
					}
				}
			}
		}
	}
}

func TestPitchShape(t *testing.T) {
	a := make([]int8, 128)
	for _, dims := range [][4]int{
		{0, 128, 2048, 0}, {-1, 128, 2048, 0}, {math.MaxInt, 128, 2048, 0},
		{2, 128, 2048, 0}, {1, 127, 2048, 0}, {1, 129, 2048, 0},
		{1, 128, 2047, 0}, {1, 128, 2144, 0}, {1, 128, 2208, 0},
		{1, 128, 2048, -32}, {1, 128, 2048, 4}, {1, 128, 2048, 64},
	} {
		if _, err := PackPitch(a, dims[0], dims[1], dims[2], dims[3]); err != ErrShape {
			t.Fatal(dims, err)
		}
	}
	for _, x := range []int8{-1, 2} {
		a[127] = x
		if _, err := PackPitch(a, 1, 128, 2048, 0); err != ErrShape {
			t.Fatal(x, err)
		}
	}
	a[127] = 1
	p, err := PackPitch(a, 1, 128, 2048, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, dst, work := make([]int8, 513), make([]int32, 5), make([]uint32, p.WorkLen4()+1)
	b[511] = -128
	if p.Mul4(dst[:4], b[:512], work[:len(work)-2]) != ErrShape ||
		p.Mul4(dst[:3], b[:512], work) != ErrShape || p.Mul4(dst, b[:512], work) != ErrShape ||
		p.Mul4(dst[:4], b[:511], work) != ErrShape || p.Mul4(dst[:4], b, work) != ErrShape {
		t.Fatal("bad multiplication shape accepted")
	}
	if err := p.Mul4(dst[:4], b[:512], work); err != nil || dst[3] != -128 {
		t.Fatal("single row", dst, err)
	}
}

// A full paint input touches only the zero and one-hot selectors of
// each table. Count distinct lines per set under the 16 KiB, four-way,
// 32-byte-line model, assuming a line-aligned workspace. This checks
// the layout hypothesis, not an estimate of runtime misses.
func TestPitchPaintSets(t *testing.T) {
	for _, tc := range []struct {
		pitch int
		hist  [17]int // includes empty sets
	}{
		{2048, [17]int{0: 114, 8: 14}},
		{2080, [17]int{64, 42, 6, 6, 10}},
		{2112, [17]int{64, 42, 6, 6, 10}},
		{2176, [17]int{64, 41, 7, 7, 9}},
	} {
		for _, offset := range []int{0, 32} {
			var load [128]int
			for g := range 16 {
				var seen [64]bool
				for key := range 256 {
					if key&(key-1) != 0 || seen[key/4] {
						continue
					}
					seen[key/4] = true
					line := (offset + g*tc.pitch + 8*key) / 32
					load[line%len(load)]++
				}
			}
			var hist [17]int
			for _, n := range load {
				hist[n]++
			}
			if hist != tc.hist {
				t.Fatalf("pitch=%d offset=%d: set occupancy %v, want %v", tc.pitch, offset, hist, tc.hist)
			}
		}
	}
}
