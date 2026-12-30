package main

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestOffsetsStream(t *testing.T) {
	for _, table := range []string{
		`{"left":[1,1],"right":[1,1],"dense":[3,4,4,5]}`,
		`{"left":[1,1],"right":[1,1],"sparse":[[1,1,5],[1,0,4],[0,1,4],[0,0,3]]}`,
	} {
		var buf bytes.Buffer
		if err := stream(strings.NewReader(table), &buf); err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(&buf)
		var head struct {
			Row, Column               []int64
			Certificate, Method, Kind string
			Weight, Mass              uint64
		}
		if err := dec.Decode(&head); err != nil || head.Kind != "offsets" ||
			head.Certificate != "unique" || head.Method != "row-anchor" || head.Weight != 0 ||
			head.Mass != 4 || !slices.Equal(head.Row, []int64{0, 1}) || !slices.Equal(head.Column, []int64{3, 4}) {
			t.Fatal(err, head)
		}
		var end struct {
			Kind      string
			Residuals int
		}
		if err := dec.Decode(&end); err != nil || end.Kind != "done" || end.Residuals != 0 ||
			dec.Decode(new(any)) != io.EOF {
			t.Fatal(err, end)
		}
	}
	const table = `{"left":[1,1,1,1,1],"right":[1,1,1,1,1],"sparse":[[4,4,-9223372036854775808]]}`
	var buf bytes.Buffer
	if err := stream(strings.NewReader(table), &buf); err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(&buf)
	var h struct {
		Certificate, Method string
		Weight              uint64
		Fit                 map[string]uint64
	}
	if err := dec.Decode(&h); err != nil || h.Method != "keep" || h.Certificate != "unique" ||
		h.Weight != 1 || h.Fit["terms"] != 2 || h.Fit["keys"] != 0 {
		t.Fatal(err, h)
	}
	var triple []int64
	if err := dec.Decode(&triple); err != nil || !slices.Equal(triple, []int64{4, 4, -1 << 63}) {
		t.Fatal(err, triple)
	}
	var end struct{ Residuals int }
	if err := dec.Decode(&end); err != nil || end.Residuals != 1 || dec.Decode(new(any)) != io.EOF {
		t.Fatal(err, end)
	}
}

func TestOffsetsStreamRejectsInvalid(t *testing.T) {
	for _, table := range []string{
		`{}`,
		`{"left":[1],"right":[1],"dense":[0],"sparse":[]}`,
		`{"left":[1],"right":[0],"dense":[0]}`,
		`{"left":[1],"right":[1],"dense":[0]} {}`,
		`{"left":[1],"right":[1],"dense":[0],"unknown":1}`,
		`{"left":[1],"right":[1],"dense":[0,1]}`,
		`{"left":[1],"right":[1],"dense":[null]}`,
		`{"left":[1],"right":[1],"dense":[9223372036854775808]}`,
		`{"left":[1],"right":[1],"dense":[1.5]}`,
		`{"left":[1],"right":[1],"sparse":[[null,0,2]]}`,
		`{"left":[1],"right":[1],"sparse":[[0,0,1],[0,0,-1]]}`,
		`{"left":[1],"right":[1],"sparse":[[0,1,3]]}`,
		`{"left":[1],"right":[1],"sparse":[[0,0]]}`,
	} {
		if err := stream(strings.NewReader(table), io.Discard); err == nil {
			t.Fatalf("accepted invalid input %s", table)
		}
	}
}

func TestOffsetsTightFamily(t *testing.T) {
	for _, n := range []int{8, 16, 32, 64, 128, 256} {
		f := sample("tight", n)
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		x := uint64(n)
		k := x * x
		v := 2*k*k + 6*k - 2*x + 2
		main := 5*k*x + 4*k - 2*x + 2
		reverse := 3*k*x + 8*k - x + 2
		a := p.choose(true)
		b := p.balanced(a)
		if p.candidate("keep").weight != v || 8*v > p.total || a.weight != main || b.weight != reverse {
			t.Fatal(n, p.total, v, a, b)
		}
		checkCandidate(t, f, p, b)
		f = sample("balanced-tight", n)
		p, err = denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		b = p.balanced(p.choose(true))
		other := result{u: []int64{0, 0, 1}, v: []int64{0, 0, -1}}
		p.score(&other)
		checkCandidate(t, f, p, other)
		if b.weight != 2*x*(4*x-1) || other.weight != 2*x*(3*x+1) ||
			8*b.weight > p.total || b.weight <= other.weight {
			t.Fatal(x, b, other)
		}
	}
}

func TestOffsetsWorkCounts(t *testing.T) {
	for _, x := range []struct {
		family                                 string
		fullKeys, earlyKeys, fullOps, earlyOps uint64
	}{
		{"affine", 7023, 2337, 12576, 4192},
		{"fanout", 7023, 2337, 12576, 4192},
		{"spikes", 1078, 360, 1323, 441},
		{"single", 498, 0, 297, 0},
		{"product", 8909, 8909, 12480, 12480},
	} {
		f := sample(x.family, 32)
		p, err := denseProblem(f.left, f.right, f.dense)
		if err != nil {
			t.Fatal(err)
		}
		a, b := p.choose(false), p.choose(true)
		if a.work.keys != x.fullKeys || b.work.keys != x.earlyKeys ||
			a.work.ring != x.fullOps || b.work.ring != x.earlyOps {
			t.Fatal(x, a.work, b.work)
		}
	}
}
