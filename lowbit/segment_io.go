package lowbit

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
)

const (
	segmentMagic  = 0x31534d46 // FMS1, little endian
	segmentHeader = 16
	segmentFooter = 4
)

var ErrEncoding = errors.New("lowbit: invalid FMS1 record or size limit exceeded")

// WriteTo writes one FMS1 record: the shape and interval count,
// balanced quad bytes, raw signed scales, then CRC32/IEEE of all
// preceding bytes. All multi-byte values are little endian.
// The output length is Bytes()+20. No dense staging buffer is used.
func (p *SegmentedLeft) WriteTo(w io.Writer) (int64, error) {
	if p == nil || p.m == 0 {
		return 0, ErrEncoding
	}
	var count int64
	var check uint32
	write := func(b []byte) error {
		check = crc32.Update(check, crc32.IEEETable, b)
		n, err := w.Write(b)
		count += int64(n)
		if err == nil && n != len(b) {
			return io.ErrShortWrite
		}
		return err
	}
	var buf [4096]byte
	le := binary.LittleEndian
	le.PutUint32(buf[0:], segmentMagic)
	le.PutUint32(buf[4:], uint32(p.m))
	le.PutUint32(buf[8:], uint32(p.k))
	le.PutUint32(buf[12:], uint32(len(p.scale)/8))
	if err := write(buf[:segmentHeader]); err != nil {
		return count, err
	}
	for data := p.data; len(data) > 0; {
		n := min(len(data), len(buf))
		for i, v := range data[:n] {
			buf[i] = byte(v)
		}
		if err := write(buf[:n]); err != nil {
			return count, err
		}
		data = data[n:]
	}
	for s := p.scale; len(s) > 0; {
		n := min(len(s), len(buf)/4)
		for i, v := range s[:n] {
			le.PutUint32(buf[4*i:], math.Float32bits(v))
		}
		if err := write(buf[:4*n]); err != nil {
			return count, err
		}
		s = s[n:]
	}
	le.PutUint32(buf[:], check)
	err := write(buf[:segmentFooter])
	return count, err
}

// ReadSegments consumes one FMS1 record, leaving any following
// records unread. limit bounds the retained payload in bytes before
// allocation. In addition to the result, decoding uses a small fixed
// buffer. The checksum detects corruption, not untrusted provenance.
func ReadSegments(r io.Reader, limit int64) (*SegmentedLeft, error) {
	var buf [4096]byte
	var check uint32
	read := func(b []byte) error {
		_, err := io.ReadFull(r, b)
		if err == nil {
			check = crc32.Update(check, crc32.IEEETable, b)
		}
		return err
	}
	le := binary.LittleEndian
	if err := read(buf[:segmentHeader]); err != nil {
		return nil, err
	}
	if le.Uint32(buf[:]) != segmentMagic {
		return nil, ErrEncoding
	}
	m, k, n := int64(le.Uint32(buf[4:])), int64(le.Uint32(buf[8:])), int64(le.Uint32(buf[12:]))
	if k == 0 || m == 0 || m > math.MaxInt32/k {
		return nil, ErrEncoding
	}
	rows, pitch := (m+7)/8, (k+15)&^15
	size := rows * 4 * pitch
	if size > math.MaxInt32 || n < rows || n > size/64 || size+32*n > limit || size+32*n > math.MaxInt {
		return nil, ErrEncoding
	}
	p := &SegmentedLeft{m: int(m), k: int(k), pitch: int(pitch), data: make([]int8, size), scale: make([]float32, n*8)}
	for data := p.data; len(data) > 0; {
		count := min(len(data), len(buf))
		if err := read(buf[:count]); err != nil {
			return nil, err
		}
		for j, b := range buf[:count] {
			v := int32(int8(b))
			hi := (v + 8) >> 4
			if hi < -7 || hi > 7 || v-16*hi == -8 {
				return nil, ErrEncoding
			}
			data[j] = int8(b)
		}
		data = data[count:]
	}
	remaining, strips := p.k, 0
	for s := p.scale; len(s) > 0; {
		count := min(len(s), len(buf)/4)
		if err := read(buf[:count*4]); err != nil {
			return nil, err
		}
		for j := range count {
			word := le.Uint32(buf[4*j:])
			if word&0x7f800000 == 0x7f800000 || j%8 >= 4 && word>>31 != 0 {
				return nil, ErrEncoding
			}
			s[j] = math.Float32frombits(word)
		}
		for j := 0; j < count; j += 8 {
			remaining -= min(remaining, 16<<signCode(s[j:]))
			if remaining == 0 {
				strips++
				remaining = p.k
			}
		}
		s = s[count:]
	}
	if int64(strips) != rows || remaining != p.k {
		return nil, ErrEncoding
	}
	if _, err := io.ReadFull(r, buf[:segmentFooter]); err != nil {
		return nil, err
	}
	if check != le.Uint32(buf[:]) {
		return nil, ErrEncoding
	}
	return p, nil
}
