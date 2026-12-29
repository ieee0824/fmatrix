package factorgrid

import "slices"

// Radial is a recovered labeling and primitive distance profile.
// Rows and columns may be permuted, copied and scaled independently.
// It owns the labels and does not retain the source matrix.
type Radial struct {
	l       *layer
	profile []uint64
}

// RecognizeRadial accepts A[i,j]=u[i]*v[j]*w[d(X[i],Y[j])] where
// d(X,Y)=r-|X intersect Y|. Both label families must cover every
// r-subset of a k-set (1<=r<=k/2), the scales are nonzero integers,
// and the positive integer weights must be pairwise distinct.
// No label, order, monotonicity or dimension is supplied. An exact
// explanation is returned even when the labeling is not unique.
// The search takes O(m*n) fixed-word operations and O(m+n) words.
func RecognizeRadial(a []int64, m, n int) (*Radial, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	l, profile, err := identifyRadial(v)
	if err != nil {
		return nil, err
	}
	return &Radial{l, profile}, nil
}

func (s *Radial) GroundSize() int { return s.l.k }
func (s *Radial) Weight() int     { return s.l.r }

// Profile returns a copy in order of increasing distance. Its gcd is one.
// Absolute value 2^63 is possible for a negative physical entry.
func (s *Radial) Profile() []uint64 { return slices.Clone(s.profile) }

// Compile builds a circuit for the matrix that was recognized.
func (s *Radial) Compile(method JohnsonMethod) (*Johnson, error) {
	if s == nil || s.l == nil {
		return nil, ErrShape
	}
	w := make([]int64, len(s.profile))
	for i, z := range s.profile {
		w[i] = int64(z)
	}
	return s.CompileProfile(w, method)
}

// CompileProfile substitutes weights for distances 0 through r, keeping
// the recovered labeling and scales. Here zero, repeated and negative
// entries are all allowed. Results use the same wraparound as Matrix.Mul.
// Use the recovered orientation, which can differ from another labeling.
// DualSums and the three pair methods cover the middle layer. PrunedPairs (r>=3)
// accepts every profile. SplitPairs (r>=2) requires matching parity
// of w[i] and w[r-i] for 0<i<r and returns ErrLayerMethod otherwise.
func (s *Radial) CompileProfile(weights []int64, method JohnsonMethod) (*Johnson, error) {
	if s == nil || s.l == nil || len(weights) != s.l.r+1 {
		return nil, ErrShape
	}
	l := *s.l
	l.rows = slices.Clone(l.rows)
	l.cols = slices.Clone(l.cols)
	if method == DualSums {
		return dualSums(&l, weights)
	}
	if method != SubsetSums {
		return profilePairs(&l, weights, method)
	}
	diag := slices.Clone(weights)
	slices.Reverse(diag)
	differences(diag)
	return &Johnson{rows: l.rows, cols: l.cols, k: l.k, r: l.r, n: l.at(l.k, l.r), f: l.inclusion(), diag: diag}, nil
}

// For k=2r, d(X,Y)=|X intersect complement(Y)|. In particular
// w[d]=2^d becomes a binomial expansion with every coefficient one.
func dualSums(l *layer, w []int64) (*Johnson, error) {
	if l.k != 2*l.r {
		return nil, ErrLayerMethod
	}
	n := l.at(l.k, l.r)
	for i, x := range l.cols {
		z := n - 1 - x.index()
		if x.word < 0 {
			z = ^z
		}
		l.cols[i].word = z
	}
	diag := slices.Clone(w)
	differences(diag)
	return &Johnson{rows: l.rows, cols: l.cols, k: l.k, r: l.r, n: n, q: l.base, diag: diag, f: l.inclusion()}, nil
}

// Replace f(i) by the coefficients of f(t)=sum_j d[j]*C(t,j).
func differences(f []int64) {
	for j := 1; j < len(f); j++ {
		for i := len(f) - 1; i >= j; i-- {
			f[i] -= f[i-1]
		}
	}
}

func (p *Johnson) profileMultiplies() int {
	end := p.f.size
	count := 0
	for j, start := range p.f.offset {
		if p.diag[j] != 1 {
			count += end - start
		}
		end = start
	}
	return count
}
