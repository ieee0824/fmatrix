//go:build !armprobe || (signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

// TritSignBands restricts each sign reader to a contiguous range of rows.
// No per-band pointer table or temporary partial sum allocation is needed.
type TritSignBands struct {
	data          []byte
	m, mode, rows int
	planes        bool
}

// PackTritSignBands encodes modes 2 and 3 of PackTritSigns. A planes
// layout puts the groups for one pass next to each other over the rows
// of a single band. Otherwise each row occupies 20 consecutive bytes.
func PackTritSignBands(a []int8, m, k, mode, rows int, planes bool) (*TritSignBands, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m || (mode != 2 && mode != 3) || rows < 1 || rows > 4096 {
		return nil, ErrShape
	}
	p := &TritSignBands{data: make([]byte, 20*m), m: m, mode: mode, rows: rows, planes: planes}
	for lo := 0; lo < m; lo += rows {
		hi := min(m, lo+rows)
		b := p.band(lo, hi)
		if !b.writeDisplacements(a[128*lo:128*hi], planes) {
			return nil, ErrShape
		}
	}
	return p, nil
}
func (p *TritSignBands) band(lo, hi int) TritSigns {
	return TritSigns{data: p.data[lo*20 : hi*20 : hi*20], m: hi - lo, mode: p.mode}
}
func (p *TritSignBands) Bytes() int        { return len(p.data) }
func (p *TritSignBands) BackingBytes() int { return cap(p.data) }
func (p *TritSignBands) WorkLen4() int     { return 512 << (p.mode & 1) }

func (p *TritSignBands) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || p.rows < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	for lo := 0; lo < p.m; lo += p.rows {
		hi := min(p.m, lo+p.rows)
		t := p.band(lo, hi)
		out := dst[lo*4 : hi*4 : hi*4]
		if p.planes {
			if !t.nativePlanes(out, b, w) {
				t.signsGoLayout(out, b, w, true)
			}
		} else if !t.nativeSigns(out, b, w) {
			t.signsGo(out, b, w)
		}
	}
	return nil
}
