package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"fmatrix/internal/arbor"
)

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestPlanResponses(t *testing.T) {
	frame := []byte{3, 0, 0, 0, 2, 0, 0, 0, 1, 0, 0, 1, 1, 1}
	for _, x := range []struct {
		s, e bool
		size int
	}{{false, false, arbor.Size * 4}, {true, false, 4 + arbor.Size}, {false, true, 10 + arbor.Size}} {
		var out bytes.Buffer
		if e := run(bytes.NewReader(bytes.Repeat(frame, 2)), &out, x.s, x.e); e != nil || out.Len() != 2*x.size {
			t.Fatal(x, e, out.Len())
		}
		p := out.Bytes()
		if !bytes.Equal(p[:x.size], p[x.size:]) {
			t.Fatal("count framing")
		}
		if x.s || x.e {
			if binary.LittleEndian.Uint32(p) != 2 {
				t.Fatal("center residual count")
			}
			r := (*arbor.Recipe)(p[x.size-arbor.Size:])
			if !r.Valid(2, arbor.Center) || !r.Flipped(0) || !r.Flipped(1) {
				t.Fatal("recipe")
			}
			if x.e && (binary.LittleEndian.Uint32(p[4:]) != 2 || binary.LittleEndian.Uint16(p[8:]) != 0) {
				t.Fatal("unused extension")
			}
		}
		if e := run(bytes.NewReader(frame[:len(frame)-1]), io.Discard, x.s, x.e); e == nil {
			t.Fatal("truncated matrix")
		}
	}
	if e := run(bytes.NewReader(frame), io.Discard, true, true); e == nil {
		t.Fatal("exclusive modes")
	}
	if e := run(bytes.NewReader(frame), shortWriter{}, false, false); e != io.ErrShortWrite {
		t.Fatal(e)
	}
}
