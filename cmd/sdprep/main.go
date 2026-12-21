// Command sdprep makes slot files locally. It never opens a disk device.
package main

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	must(os.MkdirAll(".local", 0700))
	must(os.MkdirAll("build", 0755))
	k, err := os.ReadFile(".local/update.key")
	if os.IsNotExist(err) {
		k = make([]byte, 16)
		_, err = rand.Read(k)
		must(err)
		f, e := os.OpenFile(".local/update.key", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(e)
		_, e = f.Write(k)
		must(e)
		must(f.Close())
	} else {
		must(err)
	}
	if len(k) != 16 {
		panic("invalid local update key")
	}
	if len(os.Args) == 2 && os.Args[1] == "key" {
		return
	}
	app, e := os.ReadFile("build/app.bin")
	must(e)
	put := binary.LittleEndian.PutUint32
	if len(app) < 16 || len(app) > 511*1024 || binary.LittleEndian.Uint32(app[4:]) != 0x31414d46 {
		panic("bad image")
	}
	for i := 0; i < 2; i++ {
		buf := make([]byte, 512*1024)
		put(buf, 0x31534d46)
		put(buf[4:], uint32(i))
		put(buf[8:], 0xceacb2b9)
		copy(buf[16:], k)
		if i == 0 {
			h := buf[512:]
			put(h, 0x31414d46)
			put(h[4:], 1)
			put(h[8:], uint32(len(app)))
			put(h[12:], crc32.ChecksumIEEE(app))
			put(h[16:], crc32.ChecksumIEEE(h[:16]))
			copy(buf[1024:], app)
		}
		must(os.WriteFile(fmt.Sprintf("build/FMATRIX%d.BIN", i), buf, 0600))
	}
}
