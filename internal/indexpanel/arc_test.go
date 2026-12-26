//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"slices"
	"testing"
	"unsafe"
)

func TestArcRank(t *testing.T) {
	var d arcIndex
	var e arcEncoder
	if d.init(&e) != 490816 || unsafe.Sizeof(d) != 2048 {
		t.Fatal("decoder size")
	}
	seen := make([]bool, 15<<15)
	for s := uint32(255); s < 1<<23; {
		mask := 0xffffff ^ (s << 1)
		v := e.rank(&d, mask)
		if seen[v] || d.mask(v) != mask {
			t.Fatal("rank", s, v)
		}
		seen[v] = true
		x := s & -s
		n := s + x
		s = n | (s^n)>>(2+bits.TrailingZeros32(x))
	}
}

func checkArc(t *testing.T, cols []byte, width, seed int) *ArcRows {
	t.Helper()
	m := len(cols) / 16
	p, err := PackArc(cols, m, 128, 16, width)
	if err != nil {
		t.Fatal(err)
	}
	q, err := PackOffsets(cols, m, 128, 16, Stride7)
	if err != nil {
		t.Fatal(err)
	}
	var words [16]uint32
	buf := p.data
	for i := 0; i < m; i += 16 {
		n := min(16, m-i)
		buf = buf[p.decode(buf, n, &words):]
		if !slices.Equal(words[:n], q.words[i:i+n]) {
			t.Fatal("arc", width, i, n, seed)
		}
	}
	if len(buf) != 0 || len(p.data) != cap(p.data) || p.Bytes() != 2048+len(p.data) {
		t.Fatal("left footprint")
	}
	checkLocalProduct(t, "arc", p, cols, seed)
	return p
}

func TestArcEverySupport(t *testing.T) {
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			for _, width := range []int{24, 25} {
				checkArc(t, cols, width, count+rot)
			}
		})
	}
}

func TestArcMixed(t *testing.T) {
	for origin := range 128 {
		var cols []byte
		for _, span := range []int{25, 24, 26, 1, 25, 24, 70} {
			for i := range 16 {
				x := origin + 1
				if i == origin%16 {
					x = origin
				}
				if i == (origin+3)%16 {
					x = origin + span - 1
				}
				if span == 1 {
					x = origin
				}
				row := make([]byte, 16)
				for j := range 16 {
					row[j] = byte((x + j) & 127)
				}
				row[15] = byte((x + 23) & 127)
				slices.Sort(row)
				cols = append(cols, row...)
			}
		}
		cols = append(cols, cols[:256]...)
		for _, width := range []int{24, 25} {
			size := 7*52 - 3*4
			if width == 25 {
				size -= 8
			}
			n := origin % 16
			q := checkArc(t, cols[:16*n+7*256], width, origin)
			if len(q.data) != size+(26*n+7)/8 {
				t.Fatal("size", len(q.data), n, size)
			}
			one := checkArc(t, cols[:16], width, origin)
			checkLocalInvalid(t, one, 1)
		}
	}
}

func TestArcInvalid(t *testing.T) {
	var p *ArcRows
	if p.Mul4(nil, nil, nil) != ErrShape || new(ArcRows).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	row := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if _, err := PackArc(row, 1, 128, 16, 26); err != ErrShape {
		t.Fatal("unsupported width")
	}
	row[15] = 24
	if _, err := PackArc(row, 1, 128, 16, 24); err != ErrShape {
		t.Fatal("unsupported row")
	}
}
