package tritlane

// Rows puts four different rows at the same column into each packed byte.
// Complete blocks have sixteen rows. A tail uses the Plan format.
type Rows struct {
	data []byte
}

// PackRows uses exactly 32 bytes per row, including an incomplete block.
func PackRows(a []int8, m int) (*Rows, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	dst := make([]byte, 32*m)
	whole := m &^ 15
	if whole > 0 && !encodeTiles(dst[:32*whole], a[:128*whole], whole) {
		return nil, ErrTrit
	}
	if whole < m && !packRows(dst[32*whole:], a[128*whole:], m-whole) {
		return nil, ErrTrit
	}
	return &Rows{data: dst}, nil
}

func (p *Rows) Bytes() int        { return len(p.data) }
func (p *Rows) BackingBytes() int { return cap(p.data) }
func (p *Rows) WorkLen4() int     { return 0 }

// Mul1 writes all output rows without allocating. The same 128-byte
// column is read by both the main and tail readers when both are present.
func (p *Rows) Mul1(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/32 || len(b) != 128 {
		return ErrShape
	}
	m := len(dst)
	whole := m &^ 15
	if whole > 0 {
		multiplyTiles(dst[:whole], p.data[:32*whole], b, whole)
	}
	if whole < m {
		multiply(dst[whole:], p.data[32*whole:], b, m-whole)
	}
	return nil
}

func encodeTilesGo(dst []byte, a []int8, m int) bool {
	for i := 0; i < m; i += 16 {
		for r := range 4 {
			rows := a[128*(i+r):][:1664]
			for k := range 128 {
				x, y, z, h := rows[k], rows[512+k], rows[1024+k], rows[1536+k]
				if uint8(x+1) > 2 || uint8(y+1) > 2 || uint8(z+1) > 2 || uint8(h+1) > 2 {
					return false
				}
				dst[32*i+(k/4)*16+4*r+k%4] = byte(x+1) | byte(y+1)<<2 | byte(z+1)<<4 | byte(h)<<6
			}
		}
	}
	return true
}

func multiplyTilesGo(dst []int32, a []byte, b []int8, m int) {
	for i := 0; i < m; i += 16 {
		for r := range 4 {
			var x, y, z, h int32
			for k, v := range b {
				p := a[32*i+(k/4)*16+4*r+k%4]
				x += (int32(p&3) - 1) * int32(v)
				y += (int32(p>>2&3) - 1) * int32(v)
				z += (int32(p>>4&3) - 1) * int32(v)
				h += int32(int8(p)>>6) * int32(v)
			}
			dst[i+r], dst[i+r+4], dst[i+r+8], dst[i+r+12] = x, y, z, h
		}
	}
}
