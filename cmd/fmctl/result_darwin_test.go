package main

import (
	"bytes"
	"hash/crc32"
	"math"
	"testing"
	"time"
)

func TestDecodeResult(t *testing.T) {
	const n = 256
	in := words(7, 64, 4*5*n, 1)
	var expected []byte
	for w := 0; w <= 4; w++ {
		e := byte(0)
		if 1 <= w && w <= 3 {
			e = 125
		}
		in = append(in, byte(w), e)
		for i := range n {
			var u uint32
			switch w {
			case 1, 2, 3:
				v := int32(i) - 1<<uint(8*w-1)
				if i == n-1 {
					v = 1<<uint(8*w-1) - 1
				}
				u = math.Float32bits(float32(v) * .25)
				in = append(in, words(uint32(v))[:w]...)
			case 4:
				u = []uint32{0x80000000, 0x7fc00375, 1, 0x7f800000}[i%4]
				in = le.AppendUint32(in, u)
			}
			expected = le.AppendUint32(expected, u)
		}
	}
	out := bytes.Repeat([]byte{0xff}, len(expected))
	if err := decodeResult(out, in, 7, 64); err != nil || !bytes.Equal(out, expected) {
		t.Fatal(err)
	}
	for _, off := range []int{0, 4, 8, 12, 16, 17, 18, 19} {
		b := bytes.Clone(in)
		b[off] = 255
		if decodeResult(out, b, 7, 64) == nil {
			t.Fatalf("accepted damage at byte %d", off)
		}
	}
	for _, b := range [][]byte{in[:13], in[:19], in[:len(in)-1], append(bytes.Clone(in), 1), append(words(7, 64, 16, 1), 1, 254, 127, 1, 2, 3)} {
		dst := out
		if len(b) == 22 {
			dst = dst[:16]
		}
		if decodeResult(dst, b, 7, 64) == nil {
			t.Fatal("accepted malformed frame")
		}
	}
	raw := append(words(7, 64, uint32(len(expected)), 0), expected...)
	if err := decodeResult(out, raw, 7, 64); err != nil || !bytes.Equal(out, expected) {
		t.Fatal(err)
	}
}

func TestReturnMode(t *testing.T) {
	old := *packOutput
	defer func() { *packOutput = old }()
	const count = 8
	req := words(13, 1, 1, count, 1, 0)
	id := crc32.ChecksumIEEE(req)
	for _, app := range []uint32{14, 19, 20} {
		for _, compact := range []bool{false, true} {
			*packOutput = compact
			var b []byte
			respond := func(r []byte) {
				b = append(b, words(0x31584d46, 0, uint32(len(r)), crc32.ChecksumIEEE(r))...)
				b = append(b, r...)
			}
			respond(words(id, uint32(len(req))))
			respond(words(1, 1, 0, app, count*4, id))
			op, received, chunks := uint32(20), 32, 0
			if compact && app >= 20 {
				op, received, chunks = 28, 2, 1
				respond(append(words(id, 0, count*4, 1), 0, 0))
			} else {
				respond(append(words(id, 0), make([]byte, 32)...))
			}
			p := &fakePort{Reader: bytes.NewReader(b)}
			var m transferTimes
			r, err := m.bulkProduct(p, req, count, time.Second)
			if err != nil || word(p.request.Bytes()[p.request.Len()-16:], 0) != op || m.PackedChunks != chunks || m.Returned != received || !bytes.Equal(r[16:], make([]byte, 32)) {
				t.Fatal(app, compact, err, m)
			}
		}
	}
}
