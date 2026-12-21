package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPaired(t *testing.T) {
	h := "utc,n,vocab,span,seed,round,order,method,generate_us,encode_us,multiply_us,roundtrip_us,left_bytes,checksum,version\n"
	a := "t,8,8,64,271,0,0,vfp,4,0,10,40,256,abc,5\n"
	b := "t,8,8,64,271,0,1,literal,4,3,5,40,200,abc,5\n"
	c := "t,8,8,64,271,0,2,scaled,4,1,3,40,192,abc,5\n"
	file := filepath.Join(t.TempDir(), "pi.csv")
	write := func(s string) {
		t.Helper()
		if e := os.WriteFile(file, []byte(h+s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(a + b + c)
	r, cfg := read([]string{file})
	if cfg != "8/64/271/5" || len(r) != 1 || r[0].ratio != 2.5 || r[0].litRatio != 2 || r[0].cold != 4 {
		t.Fatal(cfg, r)
	}
	for _, s := range []string{a + b, a + b + c + c, a + b + "t,8,8,64,271,0,2,scaled,4,1,3,40,192,def,5\n", a + b + "t,8,8,32,271,0,2,scaled,4,1,3,40,192,abc,5\n"} {
		write(s)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted incompatible CSV")
				}
			}()
			read([]string{file})
		}()
	}
}
