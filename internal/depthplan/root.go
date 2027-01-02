package depthplan

import (
	"math"
	"math/big"
)

// RootBands is a direct construction for a long side and a long inner
// dimension. It uses O(sqrt(Rows/Cols)) bands, independent of Inner.
// It need not minimize the number of calls at a particular finite shape.
// All calls are sized using integer capacity checks.
func (s Shape) RootBands() []Band {
	if !s.possible() || s.Rows < s.Cols {
		return nil
	}
	m, l := int64(s.Rows), int64(s.Cols)
	spare := s.Words - m*l
	if spare < m*l {
		return nil
	}
	a, b := math.Sqrt(float64(s.Words))/float64(l), math.Sqrt(float64(spare))/float64(l)
	count := 1
	if spare <= (m*m-1)/4 {
		count = max(1, int(math.Round(math.Sqrt2*(a-b)+2*math.Log(a/b)/3)))
	}
	count = min(count, s.Rows)
	h := (a - b) / float64(count)
	out := make([]Band, 0, count+1)
	var done int64
	for i := 0; done < m; i++ {
		r := s.Words - done*l
		rest := m - done
		rows := rest
		if i+1 < count {
			// Choose a correction on the appropriate side of the
			// target. This keeps errors of successive cuts from adding.
			large := math.Sqrt(float64(r))/float64(l) >= a-float64(i)*h
			target := 2*h*math.Sqrt(float64(r)) + (1-h*h)*float64(l)
			c := int64(math.Floor(target))
			if large {
				c = int64(math.Ceil(target))
			}
			rows = rootCut(r, l, max(c, l+1), large) - l
			rows = min(rows, rest-int64(count-1-i))
		}
		// Even when a single band would have zero depth, at least the
		// final one-row band fits. Clamp only at small shapes.
		rows = max(int64(1), min(rows, rest, (r-l)/(l+1)))
		done += rows
		d := min(int64(s.Inner), (s.Words-done*l)/(rows+l))
		if d < 1 {
			panic("infeasible row cut")
		}
		out = append(out, s.band(int(rows), 1+(s.Inner-1)/int(d)))
	}
	return out
}

// For T=r+l*l, c=b+l and p=d+l the panel fits iff c*p <= T.
// On the line c+2p=s adjacent to the target, the two integral
// candidates bracketing c0 have an almost full product. The square
// root and congruence are rounded outwards, even for large capacities.
func rootCut(r, l, c0 int64, large bool) int64 {
	t := new(big.Int).Add(big.NewInt(r), big.NewInt(l*l))
	c := big.NewInt(c0)
	// If the target itself fills the rectangle, it is a candidate on
	// both sides. Taking the opposite root could move much farther.
	if new(big.Int).Mod(t, c).Sign() == 0 {
		return c0
	}
	t.Lsh(t, 1)
	s := new(big.Int).Add(t, big.NewInt(c0-1))
	s.Quo(s, c)
	s.Add(s, c)
	rad := new(big.Int).Mul(s, s)
	rad.Sub(rad, t.Lsh(t, 2))
	j := new(big.Int).Sqrt(rad)
	if new(big.Int).Mul(j, j).Cmp(rad) < 0 {
		j.Add(j, big.NewInt(1))
	}
	if !large {
		j.Neg(j)
	}
	// j has the sign of the desired side and j == s (mod 4).
	diff := new(big.Int).Sub(s, j)
	if !large {
		diff.Neg(diff)
	}
	diff.Mod(diff, big.NewInt(4))
	if large {
		j.Add(j, diff)
	} else {
		j.Sub(j, diff)
	}
	s.Add(s, j)
	s.Rsh(s, 1)
	if !s.IsInt64() {
		return math.MaxInt64
	}
	return s.Int64()
}
