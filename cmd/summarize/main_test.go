package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClockSensitivity(t *testing.T) {
	header := "utc,kind,m,k,n,round,order,method,reps,device_us,roundtrip_us,request_bytes,left_bytes,crc,version,max_error,cycles,l1d_access,l1d_miss,overflow,midr,cache_type\n"
	row := func(round int, method string, us, cycles, overflow int) string {
		position := 0
		if (method == "adaptive") != (round == 1) {
			position = 1
		}
		return fmt.Sprintf("t,test,2,2,2,%d,%d,%s,2,%d,600,56,16,ab,14,0,%d,400,100,%d,x,y\n", round, position, method, us, cycles, overflow)
	}
	warm := row(-1, "packed", 100, 0, 0) + row(-1, "adaptive", 100, 0, 0)
	first := row(0, "packed", 200, 140000, 0) + row(0, "adaptive", 100, 70000, 0)
	// A large clock change distorts the time ratio. Exclude only this
	// pair from matched_clock_ratio, retaining its cycle and time ratios.
	second := row(1, "adaptive", 100, 100000, 0) + row(1, "packed", 400, 280000, 0)
	// Overflow leaves the time measurement valid.
	third := row(2, "packed", 600, 420000, 0) + row(2, "adaptive", 100, 5000, 1)
	path := filepath.Join(t.TempDir(), "paired.csv")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(header+content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(warm + first + second + third)
	var out bytes.Buffer
	process(&out, path)
	table, err := csv.NewReader(&out).ReadAll()
	if err != nil || len(table) != 2 || len(table[0]) != 26 {
		t.Fatal(table, err)
	}
	r := table[0]
	if r[3] != "adaptive" || r[9] != "4.0000" || r[14] != "2" || r[20] != "2" || r[21] != "2.4000" || r[22] != "1" || r[23] != "2.0000" || r[24] != "2.0000" || r[25] != "6.0000" {
		t.Fatal(r)
	}
	// Preordered panels still carry FP32 coefficients. A compressed
	// panel must not be eligible as an uncompressed reference.
	for method, base := range map[string]string{"panel4": "panel4", "panel4-24": "packed"} {
		write(strings.ReplaceAll(warm+first+second, "adaptive", method))
		out.Reset()
		process(&out, path)
		rows, err := csv.NewReader(&out).ReadAll()
		if err != nil || len(rows) != 2 || rows[0][8] != base || rows[1][8] != base {
			t.Fatal(rows, err)
		}
	}
	sameOrder := strings.ReplaceAll(first, ",2,2,2,0,", ",2,2,2,1,")
	for _, bad := range []string{first, warm, warm + first + first, warm + second, warm + first + row(1, "packed", 100, 1000, 0), warm + strings.Replace(first, ",ab,", ",cd,", 1), warm + strings.Replace(first, ",14,", ",17,", 1),
		warm + first + sameOrder, warm + strings.Replace(first, ",1,adaptive,", ",0,adaptive,", 1),
		warm + strings.Replace(first, ",x,y", ",z,y", 1)} {
		write(bad)
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted bad measurements")
				}
			}()
			process(io.Discard, path)
		}()
	}
}
