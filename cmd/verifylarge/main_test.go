package main

import (
	"strings"
	"testing"
)

func TestHostReference(t *testing.T) {
	for n, want := range map[int]uint32{8: 0x3c4f0000, 512: 0x0a375200} {
		if got := (fixture{n, 8, 64, 271}).checksum(); got != want {
			t.Fatalf("n=%d got %08x, expected %08x", n, got, want)
		}
	}
}

func TestRejectInvalidLogs(t *testing.T) {
	const header = "utc,n,vocab,span,seed,round,order,method,generate_us,encode_us,multiply_us,roundtrip_us,left_bytes,checksum,version\n"
	const good = "t,8,8,64,271,0,0,scaled,10,8,13,234,232,3c4f0000,7\n"
	for _, x := range []string{"", header, header + "bad", header + strings.Replace(good, ",8,8,", ",8,3,", 1), header + good + strings.Replace(good, "3c4f", "3caf", 1)} {
		if err := collect(map[fixture]record{}, strings.NewReader(x)); err == nil {
			t.Fatal("unexpectedly accepted", x)
		}
	}
	data := map[fixture]record{}
	if err := collect(data, strings.NewReader(header+good+good)); err != nil || data[fixture{8, 8, 64, 271}].samples != 2 {
		t.Fatal(err, data)
	}
}
