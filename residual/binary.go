package residual

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"math"
)

const magic = 0x31524d46 // FMR1, little endian
const header = 32

var ErrEncoding = errors.New("residual: invalid FMR1 file")

// The last header word is excluded from the CRC. Rebuild the run
// bitmaps at load time, as they are determined by the parent vectors.
func checksum(data []byte) uint32 {
	return crc32.Update(crc32.ChecksumIEEE(data[:28]), crc32.IEEETable, data[header:])
}

func (p *Plan) fileSize() int64 {
	return header + p.left.bytes() + p.right.bytes()
}

// MarshalBinary records the two sparse matrices, parents and any custom
// dependency order. No dense matrix, source-dependent cache or answer
// is needed to recover the inputs or perform the product.
func (p *Plan) MarshalBinary() ([]byte, error) {
	if p == nil || p.m == 0 || p.fileSize() > math.MaxInt {
		return nil, ErrEncoding
	}
	data := make([]byte, 0, int(p.fileSize()))
	put := func(x uint32) { data = binary.LittleEndian.AppendUint32(data, x) }
	var flags uint32
	if len(p.left.order) != 0 {
		flags |= 1
	}
	if len(p.right.order) != 0 {
		flags |= 2
	}
	put(magic)
	put(uint32(p.m))
	put(uint32(p.k))
	put(uint32(p.n))
	put(uint32(len(p.left.value)))
	put(uint32(len(p.right.value)))
	put(flags)
	put(0)
	for _, s := range []*side{&p.left, &p.right} {
		for _, v := range s.parent {
			put(uint32(v))
		}
		for _, a := range [][]uint32{s.order, s.offset, s.index} {
			for _, v := range a {
				put(v)
			}
		}
		for _, v := range s.value {
			put(math.Float32bits(v))
		}
	}
	binary.LittleEndian.PutUint32(data[28:32], checksum(data))
	return data, nil
}

type decoder struct{ buf []byte }

func (d *decoder) word() uint32 {
	x := binary.LittleEndian.Uint32(d.buf)
	d.buf = d.buf[4:]
	return x
}

func (d *decoder) side(vertices, rows, width, nz int, custom bool) (side, bool) {
	var s side
	s.parent = make([]int32, vertices)
	for i := range s.parent {
		s.parent[i] = int32(d.word())
	}
	if custom {
		s.order = make([]uint32, vertices)
		for i := range s.order {
			s.order[i] = d.word()
		}
	}
	seen := make([]bool, vertices)
	for p := range vertices {
		j := s.vertex(p)
		if j < 0 || j >= vertices || seen[j] {
			return side{}, false
		}
		v := int(s.parent[j])
		if v < -vertices || v > vertices || v != 0 && !seen[max(v, -v)-1] {
			return side{}, false
		}
		seen[j] = true
	}
	s.offset = make([]uint32, rows+1)
	for i := range s.offset {
		v := d.word()
		if v > uint32(nz) || i > 0 && v < s.offset[i-1] {
			return side{}, false
		}
		s.offset[i] = v
	}
	if s.offset[0] != 0 || s.offset[rows] != uint32(nz) {
		return side{}, false
	}
	s.index = make([]uint32, nz)
	for i := range rows {
		for j := s.offset[i]; j < s.offset[i+1]; j++ {
			v := d.word()
			if v >= uint32(width) || j > s.offset[i] && v <= s.index[j-1] {
				return side{}, false
			}
			s.index[j] = v
		}
	}
	s.value = make([]float32, nz)
	for i := range s.value {
		u := d.word()
		if u&0x7fffffff == 0 || u&0x7fffffff >= 0x7f800000 {
			return side{}, false
		}
		s.value[i] = math.Float32frombits(u)
	}
	return s, true
}

// Parse validates lengths, checksum, sparse structure and parent order
// before returning an independent copy. A CRC only detects accidental
// damage. File structure alone does not certify numerical accuracy.
func Parse(data []byte) (*Plan, error) {
	if len(data) < header {
		return nil, ErrEncoding
	}
	d := decoder{buf: data}
	if d.word() != magic {
		return nil, ErrEncoding
	}
	m, k, n := int(d.word()), int(d.word()), int(d.word())
	a, b, flags, crc := int(d.word()), int(d.word()), d.word(), d.word()
	if !size(m, k) || !size(k, n) || !size(m, n) || a < 0 || b < 0 || a > m*k || b > k*n || flags > 3 {
		return nil, ErrEncoding
	}
	words := 2*int64(m) + int64(n) + int64(k) + 2 + 2*(int64(a)+int64(b))
	if flags&1 != 0 {
		words += int64(m)
	}
	if flags&2 != 0 {
		words += int64(n)
	}
	if int64(len(data)) != header+4*words || crc != checksum(data) {
		return nil, ErrEncoding
	}
	left, ok := d.side(m, m, k, a, flags&1 != 0)
	if !ok {
		return nil, ErrEncoding
	}
	right, ok := d.side(n, k, n, b, flags&2 != 0)
	if !ok {
		return nil, ErrEncoding
	}
	return assemble(left, right, m, k, n), nil
}
