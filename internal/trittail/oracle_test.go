package trittail

import (
	"crypto/sha256"
	"encoding/binary"
	"io"
	"os"
	"strconv"
	"testing"
)

// The audit stream is synthesized by tools/trit_variable_tail.py. It
// never contains a serialized Plan or executable code.
func TestOracle(t *testing.T) {
	flag := os.Getenv("FMATRIX_TAIL")
	if flag == "" {
		t.Skip("optional Python comparison")
	}
	records, e := strconv.Atoi(flag)
	if e != nil || records < 1 || records > 4096 {
		t.Fatal("records")
	}
	read := func(dst any) {
		t.Helper()
		if e := binary.Read(os.Stdin, binary.LittleEndian, dst); e != nil {
			t.Fatal(e)
		}
	}
	for i := range records {
		var header [6]uint32
		var digest [32]byte
		read(&header)
		read(&digest)
		m, k, capB := int(header[0]), int(header[1]), int(header[2])
		if m < 1 || m > 4096 || k < 1 || k > 127 {
			t.Fatal("dimensions")
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		read(a)
		read(b)
		p, e := Pack(a, m, k, capB)
		if e != nil || int(p.mode) != int(header[3]) || p.WorkLen4()*4 != int(header[4]) ||
			p.cost(m, k) != int(header[5]) || sha256.Sum256(p.data) != digest {
			t.Fatalf("mismatch #%d m=%d k=%d cap=%d", i, m, k, capB)
		}
		checkProduct(t, p, a, b, capB)
	}
	if n, e := os.Stdin.Read(make([]byte, 1)); n != 0 || e != io.EOF {
		t.Fatal("extra bytes")
	}
}
