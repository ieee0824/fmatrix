// Command weightaudit treats the published lambda-M classifier as a small
// matrix product. See docs/WEIGHT_PROGRAMS.md for input provenance and scope.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"

	"fmatrix/internal/single"
)

func verified(path, digest string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		panic("content mismatch: " + path)
	}
	return data
}
func idx(path, digest string, header ...int) []byte {
	z, err := gzip.NewReader(bytes.NewReader(verified(path, digest)))
	if err != nil {
		panic(err)
	}
	buf, err := io.ReadAll(z)
	if err != nil {
		panic(err)
	}
	if err = z.Close(); err != nil {
		panic(err)
	}
	size := 1
	for i, v := range header {
		if int(binary.BigEndian.Uint32(buf)) != v {
			panic("IDX header")
		}
		buf = buf[4:]
		if i > 0 {
			size *= v
		}
	}
	if len(buf) != size {
		panic("IDX size")
	}
	return buf
}

type sample struct {
	x []byte
	y []byte
	b alphabet
}

func load() sample {
	images := idx("build/t10k-images-idx3-ubyte.gz", "8d422c7b0a1c1c79245a5bcf07fe86e33eeafee792b84584aec276f5a2dbc4e6", 2051, 10000, 28, 28)
	labels := idx("build/lambda-t10k.gz", "f7ae60f92e00ec6debd23a6088c31dbd2371eca3ffa0defaefb259924204aec6", 2049, 10000)
	model := verified("build/lambda-printable.lm", "c50f16eeadc4df030700e36df933f43fe728f16a76f4ab6aaa279537e8d7463b")
	if len(model) != features+1 || model[0] != 'M' {
		panic("program")
	}
	return sample{images, labels, alphabet(model[1:])}
}

func (s sample) transform() []input {
	x := make([]input, len(s.y))
	for j := range x {
		x[j] = encode(s.x[j*pixels : (j+1)*pixels])
	}
	return x
}

func audit(out io.Writer, data sample, x []input) {
	plan := compile(&data.b)
	d := expand(&data.b)
	var hits, flips, changed int
	var largest float64
	smallest := math.Inf(1)
	ids := make([]byte, len(x))
	alt := make([]byte, len(x))
	for i := range x {
		r := d.dot(&x[i])
		if data.b.streamed(&x[i]) != r || plan.indexed(&x[i]) != r {
			panic("reference order")
		}
		v := plan.grouped(&x[i])
		if plan.compact(&x[i]) != v {
			panic("grouped order")
		}
		a, b := r.decision(), v.decision()
		ids[i], alt[i] = byte(a), byte(b)
		if ids[i] == data.y[i] {
			hits++
		}
		if a != b {
			flips++
		}
		if v != r {
			changed++
		}
		for j := range r {
			largest = max(largest, math.Abs(r[j]-v[j]))
			if j != a {
				smallest = min(smallest, r[j]-r[a])
			}
		}
	}
	fmt.Fprintf(out, "images=%d symbols=%d distinct=%d correct=%d different_scores=%d different_predictions=%d\n", len(x), len(data.b), len(plan.code), hits, changed, flips)
	fmt.Fprintf(out, "max_absolute_score_delta=%.17g min_winning_gap=%.17g\n", largest, smallest)
	fmt.Fprintf(out, "reference_prediction_sha256=%x\ngrouped_prediction_sha256=%x\n", sha256.Sum256(ids), sha256.Sum256(alt))
	if hits != 9535 || flips != 0 {
		panic("accuracy or decision mismatch")
	}
}
func main() {
	seed := flag.Uint64("bench", 0, "nonzero order seed for balanced single-thread measurements")
	long := flag.Bool("long", false, "12 pairs with 50 ms probes")
	flag.Parse()
	defer single.Start()()
	data := load()
	x := data.transform()
	if *seed == 0 {
		audit(os.Stdout, data, x)
		return
	}
	audit(os.Stderr, data, x)
	measure(data, x, *seed, *long)
}
