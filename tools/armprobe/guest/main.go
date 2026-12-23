//go:build arm && armprobe

// This ELF is exclusively for qemu-system-arm -M raspi0, not Linux.
package main

import (
	"unsafe"

	"fmatrix/corner"
)

func put(x uint32)
func boot()
func start()
func end()
func calibrate()

func main() { boot() }

const (
	cursor     = 0x01000000
	arena      = 0x02000000
	inputAddr  = 0x06000000
	outputAddr = 0x0c000000
	workAddr   = 0x0e000000
)

func region[T any](base uintptr, count int) []T {
	return unsafe.Slice((*T)(unsafe.Pointer(base)), count)
}

func reset()            { *(*uintptr)(unsafe.Pointer(uintptr(cursor))) = arena }
func allocated() uint32 { return uint32(*(*uintptr)(unsafe.Pointer(uintptr(cursor))) - arena) }

func run() {
	put(0x31504d46) // FMP1
	reset()
	start()
	end()
	calibrate()
	if !smoke() || !cases() {
		put(0)
		return
	}
	put(0x314b4f51) // QOK1
}

// Exercise the unmodified library, including growing slices, sorting,
// preparing a plan and multiplying with no allocations in the product.
func smoke() bool {
	a, err := corner.New(3, 3, []corner.Entry{
		{Row: 0, Col: 0, Value: 2}, {Row: 2, Col: 1, Value: 4}, {Row: 1, Col: 1, Value: 3},
	})
	if err != nil {
		return false
	}
	p, err := corner.Prepare(a, a)
	if err != nil {
		return false
	}
	var got [9]int64
	before := allocated()
	start()
	err = p.Mul(got[:])
	end()
	return before > 0 && allocated() == before && err == nil &&
		got == [9]int64{12, 32, 32, 24, 74, 74, 40, 130, 130}
}
