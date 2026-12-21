// Command fmctl communicates with the FMatrix bare-metal monitor on macOS.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"
)

var le = binary.LittleEndian

func words(v ...uint32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		le.PutUint32(b[4*i:], x)
	}
	return b
}
func word(b []byte, i int) uint32 { return le.Uint32(b[i*4:]) }
func call(port io.ReadWriter, op uint32, data []byte) ([]byte, error) {
	const magic = 0x31584d46
	if len(data) > 64<<20 {
		return nil, fmt.Errorf("request too large")
	}
	h := words(magic, op, uint32(len(data)), crc32.ChecksumIEEE(data))
	if _, e := port.Write(append(h, data...)); e != nil {
		return nil, e
	}
	if _, e := io.ReadFull(port, h); e != nil {
		return nil, e
	}
	if word(h, 0) != magic || word(h, 2) > 64<<20 {
		return nil, fmt.Errorf("bad frame %x", h)
	}
	b := make([]byte, word(h, 2))
	if _, e := io.ReadFull(port, b); e != nil {
		return nil, e
	}
	if crc32.ChecksumIEEE(b) != word(h, 3) {
		return nil, fmt.Errorf("CRC mismatch")
	}
	if word(h, 1) != 0 {
		return nil, fmt.Errorf("device error %d", word(h, 1))
	}
	return b, nil
}
func status(p io.ReadWriter) error {
	b, e := call(p, 1, nil)
	if e != nil {
		return e
	}
	if len(b) != 32 || word(b, 0) != 0x314d5a46 {
		return fmt.Errorf("wrong device")
	}
	fmt.Fprintf(os.Stderr, "SD=%d slot=%d generation=%d app=%d CRC=%08x sd_error=%08x USB=%d\n", word(b, 1), int32(word(b, 2)), word(b, 3), word(b, 4), word(b, 5), word(b, 6), word(b, 7))
	return nil
}
func check(p io.ReadWriter) error {
	for mode := uint32(0); mode <= 3; mode++ {
		b := words(mode, 2, 2, 2, 10, 0)
		for _, v := range []float32{1, 2, 3, 4} {
			b = le.AppendUint32(b, math.Float32bits(v))
		}
		if mode == 3 {
			b = append(b, words(2, 2)...)
		}
		for _, v := range []float32{1, 2, 3, 4} {
			b = le.AppendUint32(b, math.Float32bits(v))
		}
		if mode == 3 {
			b = append(b, words(0x3f800000, 0x3f800001)...)
		}
		t := time.Now()
		r, e := call(p, 2, b)
		if e != nil {
			return e
		}
		if len(r) != 32 {
			return fmt.Errorf("unexpected length %d", len(r))
		}
		fmt.Printf("mode=%d USB round trip %s device=%d us C=", mode, time.Since(t), word(r, 0))
		for j, v := range []float32{7, 10, 15, 22} {
			x := math.Float32frombits(word(r, 4+j))
			fmt.Printf(" %g", x)
			if x != v {
				return fmt.Errorf("wrong output")
			}
		}
		fmt.Println()
	}
	return nil
}
func update(p io.ReadWriter, op uint32) error {
	k, e := os.ReadFile(".local/update.key")
	if e != nil {
		return e
	}
	data, e := os.ReadFile(*image)
	if e != nil {
		return e
	}
	if len(k) != 16 || len(data) < 16 || len(data) > 511*1024 || word(data, 1) != 0x31414d46 {
		return fmt.Errorf("bad key or app")
	}
	r, e := call(p, op, append(k, data...))
	if e != nil {
		return e
	}
	if len(r) != 8 || word(r, 1) != crc32.ChecksumIEEE(data) {
		return fmt.Errorf("update readback mismatch")
	}
	return status(p)
}

var image = flag.String("image", "build/app.bin", "application image")

func start() error {
	path := flag.String("port", "", "serial device")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "fmctl [options] status | check | ram | install | reboot | plan | mul | bench | large")
		fmt.Fprintln(os.Stderr, "bench -only choices:", benchNames)
		fmt.Fprintln(os.Stderr, "large -only choices: vfp literal scaled fused stripe literal-fused packed")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		return fmt.Errorf("put all options before the operation")
	}
	if flag.Arg(0) == "plan" {
		return plan()
	}
	if *path == "" {
		paths, _ := filepath.Glob("/dev/cu.usbmodemFMZERO1*")
		if len(paths) != 1 {
			return fmt.Errorf("expected one FMZERO1 port, found %d", len(paths))
		}
		*path = paths[0]
	}
	return withPort(*path, func(p io.ReadWriter) error {
		if e := status(p); e != nil {
			return e
		}
		switch flag.Arg(0) {
		case "", "status":
			return nil
		case "large":
			return large(p)
		case "mul":
			return product(p)
		case "bench":
			return bench(p)
		case "check":
			return check(p)
		case "reboot":
			*image = "build/reboot.bin"
			if err := update(p, 4); err != nil {
				return err
			}
			b, err := call(p, 2, []byte("BOOT"))
			if err != nil {
				return err
			}
			if string(b) != "BOOT" {
				return fmt.Errorf("reset not acknowledged")
			}
			fmt.Println("Pi watchdog reboot requested")
			return nil
		case "install":
			return update(p, 3)
		case "ram":
			return update(p, 4)
		}
		return fmt.Errorf("expected status, check, install, ram, reboot, plan, bench, large or mul")
	})
}
func main() {
	if e := start(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
