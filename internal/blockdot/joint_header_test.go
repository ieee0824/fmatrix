//go:build armprobe || chainbench

package blockdot

import (
	"os"
	"slices"
	"testing"
)

func TestJointCode(t *testing.T) {
	full := os.Getenv("FMATRIX_JOINT_EXHAUSTIVE") == "1"
	n := 0
	for c := 0; c <= 65545/2; c++ {
		top := (65545 - 2*c) / 3
		for e := 0; e <= top; e++ {
			span := (c+e)&1 == 1
			v := int8(uint8((c*317+e)%255 + 1))
			h := jointCode(c, e, v, span)
			if c > 256 || c == 0 {
				v = 0
			}
			u, w, a := jointParse(h)
			if u != c || w != e || a != v || (h&jointWindows != 0) != span {
				t.Fatalf("decode %d %d %d => %08x => %d %d %d", c, e, v, h, u, w, a)
			}
			n++
			if !full && e == 1 && top >= 4 {
				e = top - 2
			}
		}
	}
	if full && n != 358045025 {
		t.Fatal(n)
	}
	t.Log(n, "header pairs")
}

func TestJointFold(t *testing.T) {
	// Make every possible first short gap the only short one.
	for pos := range 256 {
		in := make([]uint16, 257)
		for i := range 256 {
			d := 256
			if i == pos {
				d--
			}
			in[i+1] = in[i] + uint16(d)
		}
		for b := 1; b < 256; b++ {
			tmp := slices.Clone(in)
			jointFold(tmp, int8(b))
			a, z, v := jointUnfold(tmp[0], tmp[1])
			if int8(b) != v || a != in[pos] || z != in[pos+1] ||
				!slices.Equal(tmp[2:pos+2], in[:pos]) || !slices.Equal(tmp[pos+2:], in[pos+2:]) {
				t.Fatal(pos, b, a, z, v)
			}
		}
	}
	if os.Getenv("FMATRIX_JOINT_EXHAUSTIVE") != "1" {
		return
	}
	n := 0
	for a := 0; a < 65535; a++ {
		for b := a + 1; b <= min(a+255, 65535); b++ {
			v := int8(uint8((a+b)%255 + 1))
			x, y, value := jointUnfold(uint16(a), uint16(b-a)|uint16(uint8(v))<<8)
			if int(x) != a || int(y) != b || v != value {
				t.Fatal(a, b, v)
			}
			n++
		}
	}
	if n != 16679040 {
		t.Fatal(n)
	}
	t.Log(n, "short pairs")
}
