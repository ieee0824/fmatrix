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
	if n, e := port.Write(append(h, data...)); e != nil {
		return nil, e
	} else if n != len(h)+len(data) {
		return nil, io.ErrShortWrite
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

type deviceState struct {
	sd, generation, size, checksum uint32
	slot                           int32
}

func status(p io.ReadWriter) (deviceState, error) {
	b, e := call(p, 1, nil)
	if e != nil {
		return deviceState{}, e
	}
	if len(b) != 32 || word(b, 0) != 0x314d5a46 || word(b, 1) > 1 || int32(word(b, 2)) < -1 || int32(word(b, 2)) > 1 {
		return deviceState{}, fmt.Errorf("unexpected device status")
	}
	s := deviceState{word(b, 1), word(b, 3), word(b, 4), word(b, 5), int32(word(b, 2))}
	fmt.Fprintf(os.Stderr, "SD=%d slot=%d generation=%d app=%d CRC=%08x sd_error=%08x USB=%d\n", s.sd, s.slot, s.generation, s.size, s.checksum, word(b, 6), word(b, 7))
	return s, nil
}
func check(p io.ReadWriter) error {
	var version uint32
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
		if word(r, 1) != 10 || mode > 0 && word(r, 3) != version {
			return fmt.Errorf("mismatched repetition count or app version")
		}
		version = word(r, 3)
		fmt.Printf("mode=%d app=%d round trip %s device=%d us C=", mode, version, time.Since(t), word(r, 0))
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
func update(p io.ReadWriter, op uint32, before deviceState) error {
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
	return sendUpdate(p, op, before, k, data)
}

func sendUpdate(p io.ReadWriter, op uint32, before deviceState, key, data []byte) error {
	want := before
	want.size, want.checksum = uint32(len(data)), crc32.ChecksumIEEE(data)
	switch op {
	case 3:
		if before.sd != 1 || before.generation == math.MaxUint32 {
			return fmt.Errorf("SD not mounted or generation exhausted")
		}
		want.generation++
		want.slot = 0
		if before.slot == 0 {
			want.slot = 1
		}
	case 4:
		// RAM-only activation must leave the SD slot and generation intact.
	default:
		return fmt.Errorf("unknown update operation")
	}
	// Send the update exactly once. A lost response may mean it committed.
	r, e := call(p, op, append(key, data...))
	if e != nil {
		return fmt.Errorf("update response: %w. Check status before another update", e)
	}
	if len(r) != 8 || word(r, 0) != want.generation || word(r, 1) != want.checksum {
		return fmt.Errorf("update acknowledgement mismatch. Check status before another update")
	}
	after, e := status(p)
	if e != nil {
		return fmt.Errorf("update acknowledged but status failed: %w", e)
	}
	if after != want {
		return fmt.Errorf("unexpected state after update, wanted slot=%d generation=%d app=%d CRC=%08x", want.slot, want.generation, want.size, want.checksum)
	}
	return nil
}

var image = flag.String("image", "build/app.bin", "application image")

func start() error {
	path := flag.String("port", "", "serial device")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "fmctl [options] status | check | ram | install | reboot | plan | mul | bench-plan | bench | large | wm | wm-plan | wm-bench | wm-bench-plan")
		fmt.Fprintln(os.Stderr, "bench -only choices:", benchNames)
		fmt.Fprintln(os.Stderr, "large -only choices: vfp literal scaled fused stripe literal-fused packed row16 literal-row16 scalar4 vector4 vector4-w16 vector4-w32 vector4-w64 vector4-w32h16 vector4-w32h128 scalar4-w32")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		return fmt.Errorf("put all options before the operation")
	}
	if flag.Arg(0) == "wm-plan" {
		return wmOne(nil)
	}
	if flag.Arg(0) == "wm-bench-plan" {
		return wmBench(nil)
	}
	if flag.Arg(0) == "plan" {
		return plan()
	}
	if flag.Arg(0) == "bench-plan" {
		return bench(nil)
	}
	if *path == "" {
		paths, _ := filepath.Glob("/dev/cu.usbmodemFMZERO1*")
		if len(paths) != 1 {
			return fmt.Errorf("expected one FMZERO1 port, found %d", len(paths))
		}
		*path = paths[0]
	}
	return withPort(*path, func(p io.ReadWriter) error {
		before, e := status(p)
		if e != nil {
			return e
		}
		switch flag.Arg(0) {
		case "", "status":
			return nil
		case "large":
			return large(p)
		case "wm":
			return wmOne(p)
		case "wm-bench":
			return wmBench(p)
		case "mul":
			return product(p)
		case "bench":
			return bench(p)
		case "check":
			return check(p)
		case "reboot":
			*image = "build/reboot.bin"
			if err := update(p, 4, before); err != nil {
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
			return update(p, 3, before)
		case "ram":
			return update(p, 4, before)
		}
		return fmt.Errorf("expected status, check, install, ram, reboot, plan, bench-plan, bench, large or mul")
	})
}
func main() {
	if e := start(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
