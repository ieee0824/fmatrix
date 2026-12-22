package lowbit

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io"
	"math"
	"slices"
	"testing"
)

func record(t testing.TB, m, k int) (*SegmentedLeft, []byte) {
	t.Helper()
	a := make([]int8, m*k)
	for j := range a {
		a[j] = int8(j%15 - 7)
	}
	var segments []Segment
	for i := 0; i < m; i += 8 {
		for start := 0; start < k; {
			z := Segment{Width: 16 << (len(segments) % 4)}
			for j := range 8 {
				z.Scale[j] = float32((j+len(segments))%6) / 7
			}
			segments = append(segments, z)
			start += z.Width
		}
	}
	p, err := PackSegments(a, m, k, segments)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if n, err := p.WriteTo(&buf); err != nil || n != int64(buf.Len()) || n != p.Bytes()+20 {
		t.Fatal("write", err, n)
	}
	return p, buf.Bytes()
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestSegmentFile(t *testing.T) {
	for _, d := range [][2]int{{1, 1}, {8, 64}, {15, 61}, {64, 4480}} {
		m, k := d[0], d[1]
		p, buf := record(t, m, k)
		if _, err := ReadSegments(bytes.NewReader(buf), p.Bytes()-1); err != ErrEncoding {
			t.Fatal("ignored memory limit")
		}
		if n, err := p.WriteTo(shortWriter{}); n != 15 || err != io.ErrShortWrite {
			t.Fatal(n, err)
		}
		input := bytes.NewReader(bytes.Repeat(buf, 2))
		for range 2 {
			q, err := ReadSegments(input, p.Bytes())
			if err != nil || !slices.Equal(p.data, q.data) || q.Bytes() != p.Bytes() {
				t.Fatal("roundtrip", err)
			}
			for j, v := range p.scale {
				if math.Float32bits(q.scale[j]) != math.Float32bits(v) {
					t.Fatal("lost signed zero")
				}
			}
			x := make([]int8, k)
			for i := range x {
				x[i] = int8(i * 173)
			}
			y, z := make([]float32, m), make([]float32, m)
			if p.MulVec(y, x) != nil || q.MulVec(z, x) != nil || !slices.Equal(y, z) {
				t.Fatal("different product")
			}
		}
		if input.Len() != 0 {
			t.Fatal("record framing")
		}
	}
}

func TestSegmentCorruption(t *testing.T) {
	p, buf := record(t, 8, 64)
	limit := p.Bytes()
	for i := 0; i < len(buf); i++ {
		if _, err := ReadSegments(bytes.NewReader(buf[:i]), limit); err == nil {
			t.Fatal("truncated", i)
		}
		buf[i] ^= 1
		if _, err := ReadSegments(bytes.NewReader(buf), limit); err == nil {
			t.Fatal("flipped", i)
		}
		buf[i] ^= 1
	}
	// Valid checksum, malformed allocation, invalid signed digits,
	// nonfinite scale, redundant sign or inconsistent strip boundary.
	table := 16 + len(p.data)
	for _, test := range []struct {
		pos  int
		word uint32
	}{
		{0, 0}, {4, 0}, {8, math.MaxUint32}, {12, 0}, {12, math.MaxUint32},
		{16, 0x88}, {16, 0x08}, {table, 0x7fc00000}, {table + 16, 0x80000000}, {table + 4, 0x80000000},
	} {
		u := slices.Clone(buf)
		binary.LittleEndian.PutUint32(u[test.pos:], test.word)
		binary.LittleEndian.PutUint32(u[len(u)-4:], crc32.ChecksumIEEE(u[:len(u)-4]))
		if _, err := ReadSegments(bytes.NewReader(u), limit); err == nil {
			t.Fatal("semantic guard", test)
		}
	}
}

func FuzzSegmentFile(f *testing.F) {
	_, buf := record(f, 8, 64)
	f.Add(buf)
	f.Add([]byte("FMS1"))
	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) > 1<<16 {
			return
		}
		p, err := ReadSegments(bytes.NewReader(src), 1<<16)
		if err != nil {
			return
		}
		var out bytes.Buffer
		n, err := p.WriteTo(&out)
		if err != nil || n > int64(len(src)) || !bytes.Equal(out.Bytes(), src[:n]) {
			t.Fatal("unstable record")
		}
		if p.MulVec(make([]float32, p.m), make([]int8, p.k)) != nil {
			t.Fatal("invalid dimensions")
		}
	})
}
