// Package lookup multiplies a prepared low-bit integer matrix by a
// fresh signed-byte matrix. It uses portable Go and 32-bit table
// entries. All inputs are row-major. No input is rounded.
//
// These are experimental alternatives to fmatrix/lowbit. The best
// layout depends on the values, the number of right columns and the
// number of times the prepared left matrix will be reused.
package lookup

import "fmatrix/internal/worddot"

// Errors returned by Pack and Mul.
var (
	ErrShape  = worddot.ErrShape  // nonpositive dimension, size or length mismatch
	ErrWidth  = worddot.ErrWidth  // width is not 1, 2 or 4
	ErrValue  = worddot.ErrValue  // a left value is outside the signed range
	ErrRange  = worddot.ErrRange  // cannot guarantee an int32 product
	ErrLayout = worddot.ErrLayout // incompatible options or insufficient workspace
)

// Method specifies the computation to perform on each fresh right matrix.
type Method uint8

const (
	Pairs       Method = iota // two 16-bit results per word, one on an odd tail
	DirectFour                // try four independent 8-bit results, fall back to Pairs
	BudgetFour                // also use left row sums and separate positive and negative bounds
	RankedFour                // tighten BudgetFour using the ranks of the largest coefficients
	ExceptFour                // also try computing one exceptional row separately
	SignedTree                // predict from another column with either sign
	DyadicTree                // also remove common powers of two
	FirstTree                 // also subtract the first residual, using left row sums
	MedianTree                // use a median residual instead of the first
	SparsePairs               // use a variable number of masks per block
	SparseDual                // use two adjacent words per entry for four outputs in one pass
)

// Options uses zero values for the ordinary dense two-column lookup.
// Unsupported combinations return ErrLayout instead of changing methods.
type Options struct {
	Method Method
	// Group is the number of positions in a subset table. With Pairs
	// choose 4 or 8 (default 8). Sparse methods accept 1 (positions
	// only), 4 (default) or 8. All remaining methods use 8.
	Group int
	// MaxTableBytes limits the reusable lookup workspace only. Zero
	// uses the full panel. Smaller valid limits shorten the panels.
	// Allow for the output, stack and retained left arrays separately.
	MaxTableBytes int
	// Banded lays out the bit planes in panel order. Only for Pairs.
	Banded bool
	// CachePatterns uses an extra 8 KiB during sparse preparation,
	// for Group 4 with four-bit values. Useful for repeated blocks.
	CachePatterns bool
}

// Plan owns its retained arrays. Calls to Mul can run concurrently
// when they have independent destination and work slices.
type Plan struct {
	m, k, w int
	method  Method
	group   int
	planes  *worddot.Planes
	sparse  *worddot.Masks
}

// Pack validates and prepares an m by k matrix. Each value must be
// in [-2^(width-1), 2^(width-1)-1]. Width 1 means -1 or 0. The left
// input may be discarded on success. The final dot is guaranteed to
// fit for every signed-byte right input by checking k*2^(width+6).
func Pack(a []int8, m, k, width int, opt Options) (*Plan, error) {
	q := worddot.PanelLen(width)
	if q == 0 {
		return nil, ErrWidth
	}
	if opt.Method > SparseDual || opt.MaxTableBytes < 0 || (opt.Banded && opt.Method != Pairs) {
		return nil, ErrLayout
	}
	p := &Plan{m: m, k: k, w: width, method: opt.Method, group: opt.Group}
	var err error
	if opt.Method == SparsePairs || opt.Method == SparseDual {
		if p.group == 0 {
			p.group = 4
		}
		entry := 4
		if opt.Method == SparseDual {
			entry = 8
		}
		slots := 4096
		if opt.MaxTableBytes != 0 {
			slots = min(slots, opt.MaxTableBytes/entry)
		}
		if opt.CachePatterns {
			if p.group != 4 || width != 4 {
				return nil, ErrLayout
			}
			p.sparse, err = worddot.PackCached(a, m, k, slots)
		} else {
			p.sparse, err = worddot.PackMasksLimit(a, m, k, width, p.group, true, slots)
		}
	} else {
		if opt.CachePatterns {
			return nil, ErrLayout
		}
		if p.group == 0 {
			p.group = 8
		}
		block := 1024 // one 256-entry table for every eight positions
		if p.group == 4 && opt.Method == Pairs {
			block = 128 // two 16-entry tables
		} else if p.group != 8 {
			return nil, ErrLayout
		}
		if opt.MaxTableBytes != 0 {
			q = min(q/8, opt.MaxTableBytes/block) * 8
			if q == 0 {
				return nil, ErrLayout
			}
		}
		switch opt.Method {
		case BudgetFour:
			p.planes, err = worddot.PackBudget(a, m, k, width, q)
		case RankedFour:
			p.planes, err = worddot.PackLevels(a, m, k, width, q)
		case ExceptFour:
			p.planes, err = worddot.PackExcept(a, m, k, width, q)
		case FirstTree, MedianTree:
			p.planes, err = worddot.PackCentered(a, m, k, width, q)
		default:
			p.planes, err = worddot.PackPanel(a, m, k, width, q, opt.Banded)
		}
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Dims returns the left row count, inner dimension and signed digit width.
func (p *Plan) Dims() (m, k, width int) { return p.m, p.k, p.w }

// Bytes reports retained backing arrays, excluding headers, temporary
// packing data and the work and output slices supplied to Mul.
func (p *Plan) Bytes() int64 {
	if p == nil || p.m == 0 {
		return 0
	}
	if p.sparse != nil {
		return int64(p.sparse.Bytes())
	}
	return int64(p.planes.Bytes())
}

// WorkLen returns the required number of uint32 words, not bytes.
func (p *Plan) WorkLen() int {
	if p == nil || p.m == 0 {
		return 0
	}
	if p.method == SparseDual {
		return 2 * p.sparse.WorkLen()
	}
	if p.sparse != nil {
		return p.sparse.WorkLen()
	}
	return p.planes.WorkLen(p.group)
}

// Mul overwrites the m by n destination with A*X. X must be k by n.
// Work may be dirty. The three slices must be disjoint. No heap
// allocations are needed, including for right-dependent planning.
func (p *Plan) Mul(dst []int32, x []int8, n int, work []uint32) error {
	if p == nil || p.m == 0 {
		return ErrShape
	}
	var err error
	switch p.method {
	case Pairs:
		return p.planes.Mul(dst, x, n, p.group, 2, work)
	case DirectFour:
		_, err = p.planes.MulFour(dst, x, n, worddot.Direct, work)
	case BudgetFour, RankedFour, ExceptFour:
		_, err = p.planes.MulFour(dst, x, n, worddot.Budget, work)
	case SignedTree, DyadicTree, FirstTree, MedianTree:
		mode := [...]worddot.Mode{worddot.Signed, worddot.Dyadic, worddot.First, worddot.Median}[p.method-SignedTree]
		_, err = p.planes.MulTree(dst, x, n, 4, mode, false, work)
	case SparsePairs:
		return p.sparse.Mul(dst, x, n, work)
	case SparseDual:
		return p.sparse.MulTwoPairs(dst, x, n, work)
	}
	return err
}
