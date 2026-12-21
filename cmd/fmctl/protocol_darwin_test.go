package main

import (
	"bytes"
	"hash/crc32"
	"testing"
)

type fakePort struct {
	*bytes.Reader
	request bytes.Buffer
}

func (f *fakePort) Write(b []byte) (int, error) { return f.request.Write(b) }
func TestFrame(t *testing.T) {
	payload := []byte{1, 4, 3, 7}
	for i := 0; i < 4; i++ {
		r := append(words(0x31584d46, 0, 4, crc32.ChecksumIEEE(payload)), payload...)
		if i > 0 {
			r[(i-1)*8] ^= 1
		}
		f := &fakePort{Reader: bytes.NewReader(r)}
		out, e := call(f, 2, payload)
		if i == 0 {
			if e != nil || !bytes.Equal(out, payload) || word(f.request.Bytes(), 1) != 2 {
				t.Fatal(e)
			}
		} else if e == nil {
			t.Fatal("accepted corrupted frame")
		}
	}
}
