//go:build !armprobe

package indexpanel

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"testing"
)

func TestTritSigns(t *testing.T) {
	for _, m := range []int{1, 2, 3, 17, 132} {
		a := make([]int8, m*128)
		b := make([]int8, 512)
		for j := range 128 {
			b[4*j], b[4*j+1] = -128, 127
			b[4*j+2], b[4*j+3] = int8(127-j*29), int8(j*59-128)
		}
		want := make([]int32, m*4)
		for i := range m {
			for j := range 128 {
				v := int8((i*3+j*23+i*j*13)>>(j%7)) & 1
				if i < 2 {
					v = int8(i)
				}
				x := 2*v - 1
				a[128*i+j] = x
				for l := range 4 {
					want[4*i+l] += int32(x) * int32(b[4*j+l])
				}
			}
		}
		originalA, originalB := slices.Clone(a), slices.Clone(b)
		for mode := range 4 {
			p, e := PackTritSigns(a, m, 128, mode)
			if e != nil || p.Bytes() != m*(16+4*(mode/2)) || p.BackingBytes() != p.Bytes() || p.WorkLen4() != 512<<(mode&1) {
				t.Fatal(m, mode, e)
			}
			original := slices.Clone(p.data)
			for offset := 1; offset <= 2; offset++ {
				dst := make([]int32, len(want)+offset+1)
				w := make([]uint32, p.WorkLen4()+offset+1)
				for i := range dst {
					dst[i] = 0x11112222
				}
				for i := range w {
					w[i] = 0x33445566
				}
				out := dst[offset : offset+len(want)]
				tmp := w[offset : offset+p.WorkLen4()]
				if e = p.Mul4(out, b, tmp); e != nil || !slices.Equal(out, want) {
					t.Fatal("product", m, mode, e)
				}
				if dst[offset-1] != 0x11112222 || dst[len(dst)-1] != 0x11112222 ||
					w[offset-1] != 0x33445566 || w[len(w)-1] != 0x33445566 ||
					!slices.Equal(original, p.data) || !slices.Equal(a, originalA) || !slices.Equal(b, originalB) {
					t.Fatal("guard", m, mode)
				}
				if m == 17 && testing.AllocsPerRun(3, func() {
					if p.Mul4(out, b, tmp) != nil {
						t.Fatal("repeat")
					}
				}) != 0 {
					t.Fatal("unexpected product allocation")
				}
			}
		}
	}
}

func TestTritSignsReject(t *testing.T) {
	var a [128]int8
	for i := range a {
		a[i] = 1
	}
	for _, mode := range []int{-1, 4, 99} {
		if _, err := PackTritSigns(a[:], 1, 128, mode); err != ErrShape {
			t.Fatal("mode", mode)
		}
	}
	if _, err := PackTritSigns(a[:], 0, 128, 0); err != ErrShape {
		t.Fatal("m=0")
	}
	if _, err := PackTritSigns(a[:], 4097, 128, 0); err != ErrShape {
		t.Fatal("m>4096")
	}
	if _, err := PackTritSigns(a[:], 1, 127, 0); err != ErrShape {
		t.Fatal("k")
	}
	if _, err := PackTritSigns(a[:127], 1, 128, 0); err != ErrShape {
		t.Fatal("length")
	}
	for mode := range 4 {
		for i := range 128 {
			for _, bad := range []int8{-128, -2, 0, 2, 127} {
				a[i] = bad
				if _, e := PackTritSigns(a[:], 1, 128, mode); e != ErrShape {
					t.Fatal("trit", mode, i, bad)
				}
			}
			a[i] = 1
		}
		p, e := PackTritSigns(a[:], 1, 128, mode)
		if e != nil {
			t.Fatal(e)
		}
		var dst [4]int32
		var b [512]int8
		w := make([]uint32, p.WorkLen4())
		if p.Mul4(dst[:3], b[:], w) != ErrShape || p.Mul4(dst[:], b[:511], w) != ErrShape ||
			p.Mul4(dst[:], b[:], w[:len(w)-1]) != ErrShape {
			t.Fatal("short buffer", mode)
		}
	}
	if (*TritSigns)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}

func TestTritSignsDigest(t *testing.T) {
	if os.Getenv("FMATRIX_SIGNS_AUDIT") != "1" {
		t.Skip("local development sign frames")
	}
	const binaryDigest = "3ab7a13da6b1e1cc6cb9a64fd92968325ef8a65a266aa4c41c8410cf6f22db3a"
	for mode, hash := range [...]string{binaryDigest, binaryDigest,
		"a75a4f971f8b1686b72158bb96b489d2ae070286a31103ba775a9b05e9035f8e",
		"5d6cae4f23b1a2d8067d5845a0721bfea11601fdf338ee35cc13300ead59b24e"} {
		h := sha256.New()
		for _, c := range []struct {
			m     int
			frame string
		}{
			{509, "3ccb0c4c0b3f0a18d8bb901cf214a88f9b68efaf122b28fe077d53abd10fa304"},
			{4093, "29f3d3fb52d50b53581121d6774034bdac6be2e6c062a95a26b8430a76cfdb31"},
		} {
			f, err := os.ReadFile(fmt.Sprintf("../../build/row-groups-inputs/book-sign-%d.pmm1", c.m))
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(f)) != c.frame {
				t.Fatal(c.m, err)
			}
			a, b := make([]int8, 128*c.m), make([]int8, 512)
			for i := range a {
				a[i] = int8(f[64+i])
			}
			for i := range b {
				b[i] = int8(f[64+len(a)+i])
			}
			p, err := PackTritSigns(a, c.m, 128, mode)
			if err != nil {
				t.Fatal(c.m, mode, err)
			}
			h.Write(p.data)
			z := make([]int32, 4*c.m)
			if err = p.Mul4(z, b, make([]uint32, p.WorkLen4())); err != nil {
				t.Fatal(c.m, mode, err)
			}
			for i, x := range z {
				if int32(binary.LittleEndian.Uint32(f[64+len(a)+len(b)+4*i:])) != x {
					t.Fatal("answer", mode, c.m, i)
				}
			}
		}
		if got := fmt.Sprintf("%x", h.Sum(nil)); got != hash {
			t.Fatal(mode, got, hash)
		}
	}
}
