package tritvector

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

// tools/trit_vector_three.py computes this digest independently from
// emulated SMMLA lanes, including the crossed products of column 2.
func TestMul3Digest(t *testing.T) {
	h := sha256.New()
	for _, m := range []int{1, 2, 3, 4, 7, 8, 9, 13, 16, 17, 31, 33, 257} {
		a, b := threeInput(m)
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		h.Write(p.data)
		dst := make([]int32, 3*m)
		for pass := range 2 {
			if pass == 1 {
				for j := range b {
					b[j] = -128
				}
			}
			if err := p.Mul3(dst, b); err != nil {
				t.Fatal(err)
			}
			if err := binary.Write(h, binary.LittleEndian, dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	const want = "0d38cd801128ab08447dda04f89fc29e1488252e25e306122e613117e2323be1"
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
		t.Fatal(got)
	}
}
