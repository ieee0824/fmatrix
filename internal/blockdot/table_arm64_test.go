//go:build !purego

package blockdot

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestCompactTables(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	for k := 1; k <= 67; k++ {
		padded := (k + 15) &^ 15
		if naturalWords4(padded) != padded {
			t.Fatal("expected one word per padded right row")
		}
		for off := range 16 {
			b := make([]int8, 4*k+off)[off:]
			for j := range b {
				b[j] = int8(j*97 + off)
			}
			for _, paired := range []bool{false, true} {
				buf := make([]uint32, padded+2)
				for j := range buf {
					buf[j] = 0xdededead
				}
				naturalRight4(b, buf[1:1+padded], paired)
				if buf[0] != 0xdededead || buf[padded+1] != 0xdededead {
					t.Fatal("table guard")
				}
				for j := range padded {
					lane := j % 4
					if paired {
						lane = []int{0, 2, 1, 3}[lane]
					}
					for c := range 4 {
						got := int8(buf[1+4*(j/4)+c] >> (8 * lane))
						var want int8
						if j < k {
							want = b[4*j+c]
						}
						if got != want {
							t.Fatalf("k=%d offset=%d paired=%v at (%d,%d): %d vs %d", k, off, paired, j, c, got, want)
						}
					}
				}
			}
		}
	}
}

func TestDenseDotRows(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("no ASIMDDP")
	}
	for m := 1; m <= 13; m++ {
		for _, k := range []int{1, 7, 16, 17, 48, 127, 8193, 131071} {
			a := make([]int8, k*m)
			b := make([]int8, k*4)
			for i := range a {
				a[i] = int8((i + 9) * (i/k + 31))
				if i < k {
					a[i] = -128
				}
			}
			for i := range b {
				b[i] = int8(i*93 + 23)
				if i%4 == 0 {
					b[i] = -128
				}
			}
			p, err := BindDense4(a, m, k)
			if err != nil {
				t.Fatal(err)
			}
			want := oracle4(a, b, m, k)
			all := make([]int32, 4*m+2)
			all[0], all[4*m+1] = 991, -991
			dst := all[1 : 4*m+1]
			buf := make([]uint32, p.WorkLen4()+1)[1:]
			if p.Right4(b, buf) != nil || !streamDense(dst, buf, p.data, p.stride) || !slices.Equal(dst, want) || all[0] != 991 || all[4*m+1] != -991 {
				t.Fatal("dense SDOT", m, k, dst, want)
			}
		}
	}
}
