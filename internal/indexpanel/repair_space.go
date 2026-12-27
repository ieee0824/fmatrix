//go:build !armprobe || repairprobe

package indexpanel

// A candidate over the small field. All pivots are kept in reduced
// form. Coordinates 0..n-1 are active columns, n is homogeneous.
const repairLimit = 96

type sampleRow [repairLimit + 1]uint16

type sampleSpace struct {
	n, rank int
	basis   [repairLimit + 1]sampleRow
}

// A pivot at j is stored in row j. No allocation per input row.
func (s *sampleSpace) add(v *sampleRow) {
	for j := 0; j <= s.n; j++ {
		if v[j] != 0 && s.basis[j][j] != 0 {
			s.reduce(v, j)
		}
	}
	for j := 0; j <= s.n; j++ {
		if v[j] == 0 {
			continue
		}
		inv := smallInverse(v[j])
		row := &s.basis[j]
		for h := j; h <= s.n; h++ {
			row[h] = uint16(uint32(v[h]) * inv % smallPrime)
		}
		for p := 0; p < j; p++ {
			if s.basis[p][j] != 0 {
				s.reduce(&s.basis[p], j)
			}
		}
		s.rank++
		return
	}
}

func (s *sampleSpace) reduce(v *sampleRow, j int) {
	a := uint32(smallPrime - v[j])
	r := &s.basis[j]
	for h := j; h <= s.n; h++ {
		v[h] = uint16((uint32(v[h]) + a*uint32(r[h])) % smallPrime)
	}
}

// The equations valid on two samples span the orthogonal complement
// of the intersection of their row spaces. A clean sample isn't
// needed if both cover the core and their extra directions differ.
func (s *sampleSpace) constrain(sample *sampleSpace) {
	for j := 0; j <= s.n; j++ {
		if sample.basis[j][j] != 0 {
			continue
		}
		var v sampleRow
		v[j] = 1
		for p := 0; p < j; p++ {
			if h := sample.basis[p][j]; h != 0 {
				v[p] = smallPrime - h
			}
		}
		s.add(&v)
	}
}

// Anchor the inferred affine equations at an actual row. Failure
// only declines a candidate. No whole-matrix decision relies on
// this test or on a residue modulo the proposal prime.
func (s *sampleSpace) anchor(row []byte, index *[256]byte) bool {
	for p := 0; p < s.n; p++ {
		if s.basis[p][p] == 0 {
			continue
		}
		eq := &s.basis[p]
		sum := uint32(eq[s.n])
		for _, j := range row {
			sum += uint32(eq[index[j]])
		}
		if sum%smallPrime != 0 {
			return false
		}
	}
	return true
}

func (s *sampleSpace) propose(active, first []byte) (*smallChart, bool) {
	if s.basis[s.n][s.n] != 0 || s.n-s.rank > 32 {
		return nil, false
	}
	c := &smallChart{active: active}
	for _, col := range first {
		c.first[col] = true
	}
	for j, col := range active {
		if s.basis[j][j] != 0 {
			continue
		}
		c.free[c.q] = col
		c.basis[c.q][col] = 1
		for i := 0; i < j; i++ {
			if v := s.basis[i][j]; v != 0 {
				c.basis[c.q][active[i]] = smallPrime - v
			}
		}
		c.q++
	}
	return c, c.orient()
}
