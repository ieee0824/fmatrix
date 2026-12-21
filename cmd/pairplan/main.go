// Command pairplan audits MNIST mask counts and the host-only reordering
// against the bytes sent to the device. It never opens a serial port.
package main

import (
	fm "fmatrix"
	"fmatrix/internal/fixture"
	"fmt"
	"hash/crc32"
	"slices"
)

func compare(name string, size int) error {
	source := fixture.MNIST
	if name == "mnist-cross" {
		source = fixture.MNISTCross
	}
	if name == "mnist-tail" {
		source = fixture.MNISTTail
	}
	const k = 784
	a, b, err := source(size, k, size)
	if err != nil {
		return err
	}
	work, ok := fm.EstimateByteWork(a, b, size, k, size, true)
	initial, aOK := fm.PackPairedBytes(a, b, size, k, size, true)
	matched, bOK := fm.PackMatchedBytes(a, b, size, k, size, true)
	if !ok || !aOK || !bOK {
		return fmt.Errorf("unsupported fixture %s %d", name, size)
	}
	u, v := initial.Updates()
	x, y := matched.Updates()
	if work.Paired != u || x > u || matched.Bytes() > initial.Bytes() || initial.Shared() != matched.Shared() {
		return fmt.Errorf("mask count or cost mismatch %s %d", name, size)
	}
	left, right := make([]float32, len(a)), make([]float32, len(b))
	matched.Unpack(left, right)
	if !slices.Equal(a, left) || !slices.Equal(b, right) {
		return fmt.Errorf("unpack mismatch %s %d", name, size)
	}
	crc := func(p *fm.PairedBytes) uint32 { return crc32.ChecksumIEEE(p.AppendTo(nil)) }
	fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%08x,%08x\n",
		name, size, k, size, work.Dense, work.CSR, initial.Shared(), v, u, y, x,
		initial.Bytes(), matched.Bytes(), matched.OrderBytes(), matched.WireDepth(), crc(initial), crc(matched))
	return nil
}

func main() {
	fmt.Println("kind,m,k,n,dense_terms,sparse_updates,shared_stripes,pair_full_updates,pair_updates,match_full_updates,match_updates,pair_bytes,match_bytes,order_bytes,wire_k,pair_crc,match_crc")
	for _, name := range []string{"mnist", "mnist-cross", "mnist-tail"} {
		for _, size := range []int{256, 512, 1024, 4096} {
			if name == "mnist-tail" && size != 512 {
				continue
			}
			if err := compare(name, size); err != nil {
				panic(err)
			}
		}
	}
}
