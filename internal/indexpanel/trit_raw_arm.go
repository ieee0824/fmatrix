//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// tritRawARM computes m>0 signed four-lane products without a right table.
// b points to 128 aligned four-byte rows and dst to 4*m aligned int32s.
// Each trusted src record is [128-u,128-v, u negative IDs, v positive IDs].
// IDs are distinct within each row and in 0..127. The two skip bytes are
// checked before either computed branch. A bad skip stops before this row.
//
//go:noescape
func tritRawARM(dst *int32, b *int8, src *byte, m int)
