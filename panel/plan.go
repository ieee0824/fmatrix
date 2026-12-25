// Package panel multiplies row-major signed byte matrices exactly in
// four-column panels. It can keep one left operand for many fresh right
// operands. All formats use the same mathematical product and return
// signed 32-bit integers. No floating-point quantization is performed.
package panel

import (
	"math"

	"fmatrix/colpair"
	"fmatrix/internal/blockdot"
)

// ErrShape reports incompatible dimensions, buffers or formats.
var ErrShape = blockdot.ErrShape

// MaxInner is the largest inner dimension for which the worst-case
// sum of absolute products, 128*128*k, always fits in an int32.
const MaxInner = math.MaxInt32 / (128 * 128)

// Format selects the left representation, independent of the right.
type Format uint8

const (
	Dense            Format = iota // Pad to 16, or borrow a complete aligned input.
	CSR                            // One position and one signed coefficient per nonzero, no right table.
	Indexed                        // CSR with sign-extended right values.
	Direct                         // Pair adjacent nonzeros, read right directly.
	Near1                          // Adjacent pairs with a right table.
	Near2                          // Pairs at distance one or two.
	Shared                         // Pair columns in one order shared across all rows.
	LocalOps                       // Choose indexed pairs or dense slices in original order by loop cost.
	LocalBytes                     // Same as LocalOps, favoring left storage.
	SharedOps                      // Same choice as LocalOps after grouping active columns.
	SharedBytes                    // Same as SharedOps, favoring left storage.
	WideNear                       // Like Near1, with a larger table segment and shifted indices.
	WideShared                     // Like Shared, with a larger table segment and shifted indices.
	LocalPatch                     // Original order, dense interval plus exceptions, favor loop cost.
	LocalPatchBytes                // Same, favoring left storage.
	SharedPatch                    // Reordered pairs, dense interval plus exceptions, favor loop cost.
	SharedPatchBytes               // Same, favoring left storage.
	LocalTwo                       // Original order, up to two intervals plus exceptions, favor loop cost.
	LocalTwoBytes                  // Same, favoring left storage.
	SharedTwo                      // Reordered pairs, up to two intervals plus exceptions, favor loop cost.
	SharedTwoBytes                 // Same, favoring left storage.
	LocalChain                     // Any number of ranges, favor ARM stream instructions.
	LocalChainBytes                // Same, favoring left storage.
	SharedChain                    // Same as LocalChain after pairing active columns.
	SharedChainBytes               // Same, favoring left storage.
	LocalCover                     // Cover every nonzero with whole dense blocks, minimizing left bytes.
	LocalPairs                     // Keep LocalChain cuts and choose the smallest of four cell pair layouts.
)

// Plan is a read-only left operand. Concurrent calls can share a plan
// if output and scratch buffers are disjoint.
type Plan struct {
	m, k   int
	format Format
	dense  *blockdot.Dense4
	csr    *blockdot.CSR
	direct *blockdot.Direct
	offset *blockdot.Offset4
	slice  *blockdot.Slice4
	near   *blockdot.Near
	shared *blockdot.Shared
	patch  *blockdot.Patch4
	cells  *blockdot.Cell4
}

// Prepare consumes a row-major m by k matrix, with m,k > 0 and k <=
// MaxInner. Dense may borrow src: do not change it while the plan is in
// use. Every other format owns its data and releases the input.
func Prepare(src []int8, m, k int, format Format) (*Plan, error) {
	if m < 1 || k < 1 || k > MaxInner || m > math.MaxInt/16 || len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	p := &Plan{m: m, k: k, format: format}
	var err error
	switch format {
	case Dense:
		p.dense, err = blockdot.BindDense4(src, m, k)
	case CSR:
		p.csr, err = blockdot.PackCSR(src, m, k)
	case Direct:
		p.direct, err = blockdot.PackDirect(src, m, k)
	case Indexed, Near1, Near2, Shared:
		kind := blockdot.OffsetCSR
		switch format {
		case Near1:
			kind = blockdot.OffsetNear1
		case Near2:
			kind = blockdot.OffsetNear2
		case Shared:
			kind = blockdot.OffsetShared
		}
		p.offset, err = blockdot.PackOffset4(src, m, k, kind)
	case LocalOps, LocalBytes, SharedOps, SharedBytes:
		p.slice, err = blockdot.PackSlice4(src, m, k, format == SharedOps || format == SharedBytes, format == LocalBytes || format == SharedBytes)
	case LocalPatch, LocalPatchBytes, SharedPatch, SharedPatchBytes:
		p.patch, err = blockdot.PackPatch4(src, m, k, format == SharedPatch || format == SharedPatchBytes, format == LocalPatchBytes || format == SharedPatchBytes)
	case LocalTwo, LocalTwoBytes, SharedTwo, SharedTwoBytes:
		p.patch, err = blockdot.PackTwo4(src, m, k, format == SharedTwo || format == SharedTwoBytes, format == LocalTwoBytes || format == SharedTwoBytes)
		// The packing objective does not affect how the words are read.
		// Share the exact same path as the corresponding one-range plan.
		p.format = LocalPatch + (format - LocalTwo)
	case LocalChain, LocalChainBytes, SharedChain, SharedChainBytes:
		p.patch, err = blockdot.PackChain4(src, m, k, format == SharedChain || format == SharedChainBytes, format == LocalChainBytes || format == SharedChainBytes)
		p.format = LocalPatch + (format - LocalChain)
	case LocalCover:
		p.patch, err = blockdot.PackCover4(src, m, k)
	case LocalPairs:
		p.cells, err = blockdot.PackCell4(src, m, k)
	case WideNear:
		p.near, err = blockdot.PackNear(src, m, k, 1)
	case WideShared:
		p.shared, err = blockdot.PackShared(src, m, k, colpair.Refine)
	default:
		return nil, ErrShape
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Storage describes the retained left arrays and the two kinds of
// coefficient data. Bytes includes indices, descriptors, padding and
// borrowed data. It excludes the Go object headers, input backing-array
// slack, temporary allocations during Prepare, the result and workspace.
type Storage struct {
	Bytes          int
	Records        int // Number of position-bearing 32-bit words.
	DensePairs     int // Number of two-coefficient slots with implicit positions.
	DenseSegments  int // Segments containing dense data, including all rows for Dense.
	MixedSegments  int // Segments containing dense data and indexed exceptions.
	SecondSegments int // Segments with a second dense interval.
	ExtraRanges    int // Total intervals after the first, including second intervals.
	OrderBytes     int // Cell matching codes in LocalPairs, already included in Bytes.
}

// Storage returns the plan's representation. For mixed formats it
// scans one descriptor per row segment to count the dense ranges.
func (p *Plan) Storage() Storage {
	if p == nil || p.k == 0 {
		return Storage{}
	}
	switch p.format {
	case Dense:
		return Storage{Bytes: p.dense.Bytes(), DensePairs: p.dense.Bytes() / 2, DenseSegments: p.m}
	case CSR:
		return Storage{Bytes: p.csr.Bytes(), Records: p.csr.Nonzeros()}
	case Direct:
		return Storage{Bytes: p.direct.Bytes(), Records: p.direct.Records()}
	case Indexed, Near1, Near2, Shared:
		return Storage{Bytes: p.offset.Bytes(), Records: p.offset.Records()}
	case WideNear:
		return Storage{Bytes: p.near.Bytes(), Records: p.near.Records()}
	case WideShared:
		return Storage{Bytes: p.shared.Bytes(), Records: p.shared.Records()}
	case LocalPatch, LocalPatchBytes, SharedPatch, SharedPatchBytes, LocalCover:
		return Storage{Bytes: p.patch.Bytes(), Records: p.patch.SparseRecords(), DensePairs: p.patch.DensePairs(), DenseSegments: p.patch.DenseSegments(), MixedSegments: p.patch.MixedSegments(), SecondSegments: p.patch.SecondSegments(), ExtraRanges: p.patch.ExtraRanges()}
	case LocalPairs:
		c := p.cells
		return Storage{Bytes: c.Bytes(), Records: c.SparseRecords(), DensePairs: c.DensePairs(),
			DenseSegments: c.DenseSegments(), MixedSegments: c.MixedSegments(), SecondSegments: c.SecondSegments(),
			ExtraRanges: c.ExtraRanges(), OrderBytes: c.OrderBytes()}
	default:
		return Storage{Bytes: p.slice.Bytes(), Records: p.slice.SparseRecords(), DensePairs: p.slice.DensePairs(), DenseSegments: p.slice.DenseSegments()}
	}
}

// TableLen returns the number of uint32 words needed by Mul4.
func (p *Plan) TableLen() int {
	if p == nil || p.k == 0 {
		return 0
	}
	switch p.format {
	case Dense:
		return p.dense.WorkLen4()
	case CSR, Direct:
		return 0
	case Indexed, Near1, Near2, Shared:
		return p.offset.WorkLen4()
	case WideNear:
		return p.near.WorkLen4()
	case WideShared:
		return p.shared.WorkLen4()
	case LocalPatch, LocalPatchBytes, SharedPatch, SharedPatchBytes, LocalCover:
		return p.patch.WorkLen4()
	case LocalPairs:
		return p.cells.WorkLen4()
	default:
		return p.slice.WorkLen4()
	}
}

// Mul4 multiplies the prepared matrix by a row-major k by 4 panel b,
// replacing the row-major m by 4 destination. table needs at least
// TableLen words. It may hold arbitrary data on entry. No allocation.
func (p *Plan) Mul4(dst []int32, b []int8, table []uint32) error {
	if p == nil || p.k == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	switch p.format {
	case Dense:
		if err := p.dense.Right4(b, table); err != nil {
			return err
		}
		return p.dense.Mul4(dst, table)
	case CSR:
		return p.csr.Mul4(dst, b)
	case Direct:
		return p.direct.Mul4(dst, b)
	case Indexed, Near1, Near2, Shared:
		if err := p.offset.Right4(b, table); err != nil {
			return err
		}
		return p.offset.Mul4(dst, table)
	case WideNear:
		if err := p.near.Right4(b, table); err != nil {
			return err
		}
		return p.near.Mul4(dst, table)
	case WideShared:
		if err := p.shared.Right4(b, table); err != nil {
			return err
		}
		return p.shared.Mul4(dst, table)
	case LocalCover:
		return p.patch.MulCover4(dst, b, table)
	case LocalPairs:
		return p.cells.Mul4(dst, b, table)
	case LocalPatch, LocalPatchBytes, SharedPatch, SharedPatchBytes:
		if err := p.patch.Right4(b, table); err != nil {
			return err
		}
		return p.patch.Mul4(dst, table)
	default:
		if err := p.slice.Right4(b, table); err != nil {
			return err
		}
		return p.slice.Mul4(dst, table)
	}
}
