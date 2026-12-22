//go:build !purego

package lowbit

import "golang.org/x/sys/cpu"

// HasDot reports whether the library can use AdvSIMD signed dot products.
func HasDot() bool { return cpu.ARM64.HasASIMDDP }

//go:noescape
func sum16(data *int8, blocks int) int32

//go:noescape
func dot4(dst *int32, data, x *int8, strips, blocks, step int, correction int32)

//go:noescape
func dot8(dst *int32, data, x *int8, strips, blocks, step int)

//go:noescape
func dot4tail(dst *int32, data, x *int8, strips, blocks int, tail *int8, correction int32)

//go:noescape
func dot8tail(dst *int32, data, x *int8, strips, blocks int, tail *int8)

func vectorSum(x []int8) int32 {
	full := len(x) &^ 15
	if !HasDot() || full == 0 {
		return scalarSum(x)
	}
	return sum16(&x[0], full/16) + scalarSum(x[full:])
}

func (a *Left) native(c []int32, b *Right) int {
	if HasDot() && a.m >= 8 && a.width == 4 && b.width == 4 {
		return a.both(c, b)
	}
	return a.nativeGroup(c, b, 3)
}

// Each pair needs the same four dot products as two ordinary
// columns but reads just one column of packed right-hand data.
func (a *Left) both(c []int32, b *Right) int {
	rows := a.m &^ 7
	panel := panelRows(rows, b.n, 4, a.pitch)
	for i := 0; i < rows; i += panel {
		data := &a.data[(i/8)*a.width*a.pitch]
		strips := min(rows-i, panel) / 8
		for j := 0; j < b.n; j += 2 {
			dst, x := &c[i*b.n+j], &b.data[j/2*b.pitch]
			if j+1 == b.n {
				dot4(dst, data, x, strips, a.pitch/16, 4*b.n, b.sum[j]<<3)
			} else {
				stripBoth2(dst, data, x, strips, a.pitch/16, 4*b.n, &b.sum[j], &a.sum[i])
			}
		}
	}
	return rows
}

func groupSize(remaining, limit int) int {
	if limit > 1 && remaining == 4 {
		return 2
	}
	return min(limit, remaining)
}

func (a *Left) nativeGroup(c []int32, b *Right, limit int) int {
	if !HasDot() || a.m < 8 || b.width != 8 || (a.width != 4 && a.width != 8) {
		return 0
	}
	rows := a.m &^ 7
	if b.pitch < a.pitch {
		// A short final x block is shared across all strips.
		blocks := a.k / 16
		var tail [16]int8
		copy(tail[:], b.data[blocks*16:])
		if a.width == 4 {
			dot4tail(&c[0], &a.data[0], &b.data[0], rows/8, blocks, &tail[0], b.sum[0]<<3)
		} else {
			dot8tail(&c[0], &a.data[0], &b.data[0], rows/8, blocks, &tail[0])
		}
		return rows
	}
	panel := panelRows(rows, b.n, a.width, a.pitch)
	for i := 0; i < rows; i += panel {
		data := &a.data[(i/8)*a.width*a.pitch]
		strips := min(rows-i, panel) / 8
		for j := 0; j < b.n; {
			cols := groupSize(b.n-j, limit)
			dst, x := &c[i*b.n+j], &b.data[j*b.pitch]
			blocks, step := a.pitch/16, 4*b.n
			if a.width == 4 {
				switch cols {
				case 3:
					stripPrefix3(dst, data, x, strips, blocks, step, &b.sum[j])
				case 2:
					stripPrefix2(dst, data, x, strips, blocks, step, &b.sum[j])
				default:
					dot4(dst, data, x, strips, blocks, step, b.sum[j]<<3)
				}
			} else {
				switch cols {
				case 3:
					stripByte3(dst, data, x, strips, blocks, step)
				case 2:
					stripByte2(dst, data, x, strips, blocks, step)
				default:
					dot8(dst, data, x, strips, blocks, step)
				}
			}
			j += cols
		}
	}
	return rows
}

// A single vector consumes a sequential stream. With several columns,
// reuse a panel of about 48 KiB (or one strip if it is larger).
func panelRows(rows, n, width, pitch int) int {
	if n == 1 {
		return rows
	}
	return min(rows, 8*max(1, (48<<10)/(width*pitch)))
}
