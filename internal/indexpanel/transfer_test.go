//go:build !armprobe

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"

	"fmatrix/internal/arbor"
	publishedpanel "fmatrix/panel"
)

type transferredProduct interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

type transferDense struct{ *publishedpanel.Plan }

func (p transferDense) Bytes() int    { return p.Storage().Bytes }
func (p transferDense) WorkLen4() int { return p.TableLen() }

// Independent of the ARM dispatch chain. Never select a method using
// elapsed time or the known answer.
func transferPack(name string, a []int8, m int, h []byte) (transferredProduct, error) {
	r := (*arbor.Recipe)(h[arbor.Center*arbor.Size:])
	before := int(binary.LittleEndian.Uint32(h))
	after := int(binary.LittleEndian.Uint32(h[4:]))
	n := int(binary.LittleEndian.Uint16(h[8:]))
	if n > 256 {
		return nil, ErrShape
	}
	extra := h[10 : 10+2*n]
	switch name {
	case "dense":
		p, e := publishedpanel.Prepare(a, m, 128, publishedpanel.Dense)
		return transferDense{p}, e
	case "index":
		return PackAlternating(a, m, 128, AltIndex)
	case "word4":
		return PackWordTwins(a, m, 128, 4, false)
	case "sized":
		return PackSprout(a, m, 128, SproutSized, r, before)
	case "bridge":
		return PackThreadFast(a, m, 128, r, before)
	case "expand":
		return PackRibbon(a, m, 128, RibbonExpand, r, before)
	case "bank":
		return PackUnfoldBank(a, m, 128, r, before)
	case "round8":
		return PackUnfoldPriced(a, m, 128, r, before, 7)
	case "round":
		return PackUnfoldPriced(a, m, 128, r, before, 123)
	case "pad7":
		return PackUnfoldPad(a, m, 128, r, before, 7)
	case "pad":
		return PackUnfoldPad(a, m, 128, r, before, 123)
	case "fast-half":
		return PackCompact512(a, m, 128, PairsHalf, r, extra, after)
	case "fast-top":
		return PackCompact512(a, m, 128, PairsBatch, r, extra, after)
	case "global":
		return PackEmitGlobal(a, m, 128, r, extra, after)
	}
	at := 1104
	for j, k := range []string{"single", "fixed", "drop", "advance"} {
		size := int(binary.LittleEndian.Uint32(h[1088+4*j:]))
		if size < 2 || size > len(h)-at {
			return nil, ErrShape
		}
		if name == k+"-a" || name == k+"-c" {
			return PackEmit(a, m, 128, r, h[at:at+size], name == k+"-c")
		}
		at += size
	}
	return nil, ErrShape
}

func TestTransferAudit(t *testing.T) {
	mode := os.Getenv("FMATRIX_TRANSFER_AUDIT")
	if mode != "1" && mode != "record" {
		t.Skip("optional local transfer frames")
	}
	root := "../../results/row-order/transfer/"
	f, err := os.Open(root + "cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	list, err := csv.NewReader(f).ReadAll()
	if err != nil || len(list) != 24 {
		t.Fatal("cases", err)
	}
	var out bytes.Buffer
	fmt.Fprintln(&out, "case,method,left_B,backing_B,work_B,left_sha")
	digest := func(v []byte) string { return fmt.Sprintf("%x", sha256.Sum256(v)) }
	total := 0
	for _, row := range list[1:] {
		c := row[0]
		m, err := strconv.Atoi(row[2])
		if err != nil || m < 272 || m > 16384 {
			t.Fatal(c)
		}
		frame, err := os.ReadFile("../../build/row-groups-inputs/" + c + ".pmm1")
		if err != nil || digest(frame) != row[len(row)-2] {
			t.Fatal(c, err)
		}
		cv := func(b []byte) []int8 {
			v := make([]int8, len(b))
			for i := range b {
				v[i] = int8(b[i])
			}
			return v
		}
		end := 64 + 128*m
		a, b := cv(frame[64:end]), cv(frame[end:end+512])
		end += 512
		off := end + ((16*m + 31) &^ 31)
		aux := frame[off : off+int(binary.LittleEndian.Uint32(frame[48:]))]
		for _, name := range []string{"dense", "index", "word4", "sized", "bridge", "expand", "bank", "round8", "round", "pad7", "pad", "fast-half", "fast-top", "global", "single-a", "fixed-a", "drop-a", "drop-c", "advance-a", "advance-c"} {
			p, e := transferPack(name, a, m, aux)
			if e != nil {
				t.Fatal(c, name, e)
			}
			var data []byte
			var sha string
			switch v := p.(type) {
			case transferDense: // A is its own left representation.
				sha = digest(frame[64 : end-512])
			case *Alternating:
				data = v.data
			case *TwinPlan:
				data = v.full.rows
			case *Quads:
				data = v.data
			case *Ribbon:
				data = v.data
			case *Pairs512:
				data = v.data
			case *Emit:
				data = v.data
			default:
				t.Fatal("no layout", name)
			}
			capBytes := p.Bytes()
			if data != nil {
				if p.Bytes() != len(data) {
					t.Fatal("layout", name)
				}
				capBytes = cap(data)
				sha = digest(data)
			}
			w := make([]uint32, p.WorkLen4()+1)
			w[len(w)-1] = 0xfeedface
			dst := make([]int32, 4*m+1)
			if p.Mul4(dst[:len(dst)-1], b, w[:len(w)-1]) != nil || dst[4*m] != 0 || w[len(w)-1] != 0xfeedface {
				t.Fatal("write", name)
			}
			for j, v := range dst[:4*m] {
				want := int32(binary.LittleEndian.Uint32(frame[end+4*j:]))
				if v != want {
					t.Fatalf("%s %s[%d] got %d want %d", c, name, j, v, want)
				}
			}
			total += 4 * m
			work := 4 * p.WorkLen4()
			if name == "dense" {
				// The ARM1176 SMLAD path expands the right panel to int16.
				// Host verification uses this machine's own table size above.
				work = 1024
			}
			fmt.Fprintf(&out, "%s,%s,%d,%d,%d,%s\n", c, name, p.Bytes(), capBytes, work, sha)
		}
		if digest(frame) != row[len(row)-2] {
			t.Fatal("frame changed", c)
		}
	}
	if total != 5528240 {
		t.Fatal(total)
	}
	t.Log(total, "values checked")
	if mode == "record" {
		if err := os.WriteFile("../../build/transfer-layouts.csv", out.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		return
	}
	expected, err := os.ReadFile(root + "layouts.csv")
	if err != nil || !bytes.Equal(out.Bytes(), expected) {
		t.Fatal("layouts", err)
	}
}
