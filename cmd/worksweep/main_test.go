package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestReadTrace(t *testing.T) {
	var in, out bytes.Buffer
	stop := ^uint32(0)
	if err := binary.Write(&in, binary.LittleEndian, []uint32{stop, start, 0, 128, 256, 384, store | start, stop}); err != nil {
		t.Fatal(err)
	}
	if err := run(&in, &out, true); err != nil {
		t.Fatal(err)
	}
	r := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(r) != 2 || !strings.HasPrefix(r[0], "0,0,0,0,0,0,") || !strings.HasPrefix(r[1], "1,6,5,0,5,1,5,0,") {
		t.Fatal(out.String())
	}
	for _, v := range [][]byte{nil, {0}, {0, 0, 0, 0}, {255, 255, 255, 127, 255, 255, 255, 255}} {
		if err := run(bytes.NewReader(v), &out, false); err == nil {
			t.Fatal("invalid trace accepted", v)
		}
	}
}
