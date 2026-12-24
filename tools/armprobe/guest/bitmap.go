//go:build arm && armprobe && !columns

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/internal/worddot"
	"fmatrix/tools/armprobe/wire"
)

const maskMode = 1 << 14

// Use one independent result per location of a single set bit. Odd
// signed right values exercise both halves of every SMLAD operand.
func maskDomain() bool {
	const k = 2048
	a := region[int8](workAddr+1<<20, k*k)
	b := region[int8](workAddr+1<<19, k)
	dst := region[int32](outputAddr, k)
	clear(a)
	for i := range k {
		a[i*(k+1)] = -8
		b[i] = int8((53*i + 3) | 1)
	}
	for kind := blockdot.View8; kind <= blockdot.Blocks4; kind++ {
		reset()
		q, err := blockdot.PackBitmap(a, k, k, kind)
		if err != nil || q.Used() != k {
			return false
		}
		buf := region[uint32](workAddr, q.WorkLen())
		clear(dst)
		if q.Right(b, buf) != nil || q.Mul(dst, buf) != nil {
			return false
		}
		for i, v := range dst {
			if v != -8*int32(b[i]) {
				return false
			}
		}
	}
	return true
}

func maskedProduct(a, b []int8, want []int32, mode uint32) bool {
	if mode > 4 {
		return false
	}
	reset()
	m, k := len(want), len(b)
	var mask *blockdot.Bitmap
	var csr *worddot.Sparse
	var arm *blockdot.CSR
	var err error
	var size, work, used, addr int
	if mode == 4 {
		start()
		arm, err = blockdot.PackCSR(a, m, k)
		end()
		if err != nil {
			return false
		}
		size, used = arm.Bytes(), arm.Nonzeros()
	} else if mode == 3 {
		start()
		csr = worddot.SparseRows(a, m, k)
		end()
		size = csr.Bytes()
		used = size/4 - m
	} else {
		start()
		mask, err = blockdot.PackBitmap(a, m, k, blockdot.BitKind(mode))
		end()
		if err != nil {
			return false
		}
		size, work, used, addr = mask.Bytes(), mask.WorkLen(), mask.Used(), mask.Offset()
	}
	if (work+1)*4 > wire.MaxWork {
		return false
	}
	put(uint32(size))
	put(uint32(work * 4))
	put(uint32(used))
	put(uint32(addr))
	put(0xffffffff)
	put(allocated())
	dst := region[int32](outputAddr, m+1)
	for i := range dst {
		dst[i] = 0x5aa55aa5
	}
	buf := region[uint32](workAddr, work+1)
	for i := range buf {
		buf[i] = 0xa5a5a5a5
	}
	before := allocated()
	if mask != nil {
		start()
		err = mask.Right(b, buf[:work:work])
		end()
		if err != nil {
			return false
		}
		start()
		err = mask.Mul(dst[:m:m], buf[:work:work])
		end()
	} else if arm != nil {
		start()
		end()
		start()
		err = arm.Mul(dst[:m:m], b)
		end()
	} else {
		start()
		end()
		start()
		err = csr.Mul(dst[:m:m], b, 1)
		end()
	}
	if err != nil || before != allocated() || dst[m] != 0x5aa55aa5 || buf[work] != 0xa5a5a5a5 {
		return false
	}
	for i, v := range want {
		if dst[i] != v {
			put(uint32(i + 1))
			put(uint32(dst[i]))
			return false
		}
	}
	put(0)
	return true
}

// Every byte value at every lane in the count loop, with the other
// lanes zero. The count and the independent signed products must agree.
func csrDomain() bool {
	const k, m = 32, 32 * 256
	a := region[int8](workAddr+1<<20, m*k)
	x := region[int8](workAddr, k)
	dst := region[int32](outputAddr, m)
	clear(a)
	clear(dst)
	for j := range x {
		x[j] = int8(3*j + 1)
		for i := range 256 {
			a[(j*256+i)*k+j] = int8(i)
		}
	}
	reset()
	q, err := blockdot.PackCSR(a, m, k)
	if err != nil || q.Nonzeros() != 255*k || q.Mul(dst, x) != nil {
		return false
	}
	for i, v := range dst {
		if v != int32(int8(i))*int32(x[i/256]) {
			return false
		}
	}
	return true
}
