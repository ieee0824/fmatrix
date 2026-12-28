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
		if e := run(bytes.NewReader(bytes.Repeat(frame, 2)), &out, x.s, x.e, false); e != nil || out.Len() != 2*x.size {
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
		if e := run(bytes.NewReader(frame[:len(frame)-1]), io.Discard, x.s, x.e, false); e == nil {
			t.Fatal("truncated matrix")
		}
	}
	if e := run(bytes.NewReader(frame), io.Discard, true, true, false); e == nil {
		t.Fatal("exclusive modes")
	}
	if e := run(bytes.NewReader(frame), shortWriter{}, false, false, false); e != io.ErrShortWrite {
		t.Fatal(e)
	}
}

func TestReclaimStream(t *testing.T) {
	frame := make([]byte, 8+128*3)
	frame[0], frame[4] = 3, 128
	frame[8], frame[137] = 1, 1
	var out bytes.Buffer
	if err := run(bytes.NewReader(bytes.Repeat(frame, 2)), &out, false, false, true); err != nil {
		t.Fatal(err)
	}
	size := 10 + arbor.Size + 6
	p := out.Bytes()
	if out.Len() != 2*size || !bytes.Equal(p[:size], p[size:]) || binary.LittleEndian.Uint32(p) != 2 ||
		binary.LittleEndian.Uint32(p[4:]) != 2 || binary.LittleEndian.Uint32(p[size-6:]) != 2 || binary.LittleEndian.Uint16(p[size-2:]) != 0 {
		t.Fatal("packet")
	}
	for _, flags := range [][2]bool{{true, false}, {false, true}} {
		if run(bytes.NewReader(frame), io.Discard, flags[0], flags[1], true) == nil {
			t.Fatal("exclusive")
		}
	}
	frame[4] = 127
	if run(bytes.NewReader(frame), io.Discard, false, false, true) == nil {
		t.Fatal("width")
	}
}
