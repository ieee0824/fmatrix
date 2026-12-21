package main

import (
	"flag"
	fm "fmatrix"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"time"
)

var resident = flag.Bool("resident", true, "upload once to application v2 RAM")
var rounds = flag.Int("rounds", 8, "rounds per shape")
var shapes = flag.String("shapes", "32,64,128", "comma-separated square size or MxKxN")
var kind = flag.String("kind", "gain", "gain, random, repeat, noisy, int8, bytes, digits")
var seed = flag.Uint64("seed", 31, "input seed")
var vocab = flag.Int("vocab", 8, "templates per group")
var span = flag.Int("span", 64, "columns per group")
var methods = flag.String("only", "", "bench or large methods, separated by commas (run -help for details)")
var benchNames = []string{"ijk", "ikj", "panel", "joined", "literal", "scaled", "compact", "vfp", "compact32", "dsp", "fused", "stripe", "patch", "literal-fused", "wide", "adaptive", "packed"}

func selection(names []string, defaults string) ([]int, error) {
	value := *methods
	if value == "" {
		value = defaults
	}
	var ids []int
	for _, s := range strings.Split(value, ",") {
		i := slices.Index(names, s)
		if i < 0 || slices.Contains(ids, i) {
			return nil, fmt.Errorf("unknown or repeated method %q, choose from %v", s, names)
		}
		ids = append(ids, i)
	}
	return ids, nil
}

func floats(b []byte, v []float32) []byte {
	for _, x := range v {
		b = le.AppendUint32(b, math.Float32bits(x))
	}
	return b
}
func fixture(m, k, n int, rng *rand.Rand) (a, b []float32) {
	a = make([]float32, m*k)
	b = make([]float32, k*n)
	book := make([]float32, *vocab*k)
	for i := range book {
		book[i] = rng.Float32()*2 - 1
	}
	for i := range b {
		b[i] = rng.Float32()*2 - 1
		if *kind == "bytes" {
			b[i] = float32(rng.IntN(256) - 128)
		}
	}
	for i := 0; i < m; i++ {
		for start := 0; start < k; start += *span {
			id := rng.IntN(*vocab)
			s := []float32{-4, -2, -1, -.5, .5, 1, 2, 4}[rng.IntN(8)]
			for j := start; j < min(start+*span, k); j++ {
				v := book[id*k+j]
				switch *kind {
				case "gain":
					v *= s
				case "repeat":
				case "random":
					v = rng.Float32()*2 - 1
				case "int8", "bytes":
					v = float32(rng.IntN(255) - 127)
				case "noisy":
					v *= s
					if rng.IntN(100) == 0 {
						v += .001
					}
				default:
					panic("bad kind")
				}
				a[i*k+j] = v
			}
		}
	}
	return
}
func verify(r []byte, a, b []float32, m, k, n int) (float64, error) {
	if len(r) != 16+4*m*n {
		return 0, fmt.Errorf("bad result length %d", len(r))
	}
	worst := 0.
	for i := 0; i < m; i++ {
		for j := 0; j < n; j++ {
			sum, norm := 0., 0.
			for l := 0; l < k; l++ {
				v := float64(a[i*k+l]) * float64(b[l*n+j])
				sum += v
				norm += math.Abs(v)
			}
			x := float64(math.Float32frombits(word(r, 4+i*n+j)))
			e := math.Abs(sum-x) / max(1e-30, norm)
			if !(e <= 2e-5) {
				return 0, fmt.Errorf("wrong product at %d,%d: %g vs %g", i, j, x, sum)
			}
			worst = max(worst, e)
		}
	}
	return worst, nil
}
func bench(p io.ReadWriter) error {
	fmt.Println("utc,kind,m,k,n,round,order,method,reps,device_us,roundtrip_us,request_bytes,left_bytes,crc,version,max_error")
	selected, err := selection(benchNames, "ijk,ikj,panel,joined,literal,compact,vfp,compact32")
	if err != nil {
		return err
	}
	if !slices.Contains([]string{"gain", "random", "repeat", "noisy", "int8", "bytes", "digits"}, *kind) {
		return fmt.Errorf("invalid -kind")
	}
	if *span < 1 || *span > 8192 || *vocab < 1 || *vocab > 8192 || *rounds < 1 {
		return fmt.Errorf("invalid flags")
	}
	for _, shape := range strings.Split(*shapes, ",") {
		var m, k, n int
		if ct, _ := fmt.Sscanf(shape, "%dx%dx%d", &m, &k, &n); ct != 3 {
			if ct != 1 {
				return fmt.Errorf("bad shape")
			}
			k = m
			n = m
		}
		if min(m, k, n) < 1 || max(m, k, n) > 8192 || m*k*n > 2000000000 || 4*m*n+16 > 64<<20 {
			return fmt.Errorf("invalid dimensions")
		}
		rng := rand.New(rand.NewPCG(*seed, uint64(m*k+n)))
		var a, b []float32
		if *kind == "digits" {
			var err error
			a, b, err = digits(m, k, n)
			if err != nil {
				return err
			}
		} else {
			a, b = fixture(m, k, n, rng)
		}
		reps := min(256, max(1, 500000/(m*k*n)))
		type method struct {
			slot    uint32
			left    int
			name    string
			payload []byte
			sum     uint32
			worst   float64
		}
		var list []method
		for mode, name := range benchNames {
			if !slices.Contains(selected, mode) {
				continue
			}
			req := words(uint32(min(3, mode)), uint32(m), uint32(k), uint32(n), uint32(reps), 0)
			left := 0
			if mode == 9 {
				le.PutUint32(req, 7)
				var ok bool
				req, ok = fm.AppendBytes(req, a, b, m, k, n)
				if !ok {
					continue
				}
				left = ((m + 1) &^ 1) * ((k + 3) &^ 3)
			} else if mode == 6 || mode == 8 || mode == 14 || mode == 15 {
				le.PutUint32(req, uint32(mode-2))
				packA, packB := fm.PackLeft, fm.PackRight
				if mode >= 14 {
					le.PutUint32(req, 12)
				}
				if mode == 15 {
					packA, packB = fm.PackLeftAdaptive, fm.PackRightAdaptive
				}
				ac, bc := packA(a, m, k), packB(b, k, n)
				req = le.AppendUint32(req, uint32(ac.Bytes()))
				req = ac.AppendTo(req)
				req = bc.AppendTo(req)
				left = ac.Bytes()
			} else {
				req = floats(req, b)
				if mode < 3 || mode == 7 || mode == 11 || mode == 16 {
					if mode == 16 {
						le.PutUint32(req, 13)
					}
					if mode == 11 {
						le.PutUint32(req, 10)
					}
					if mode == 7 {
						le.PutUint32(req, 5)
					}
					req = floats(req, a)
				} else {
					var d *fm.Dictionary
					switch mode {
					case 3, 10:
						if mode == 10 {
							le.PutUint32(req, 9)
						}
						d = fm.Compress(a, m, k, 32)
					case 12:
						le.PutUint32(req, 11)
						d = fm.Patch(a, m, k, *span)
					case 4, 13:
						if mode == 13 {
							le.PutUint32(req, 9)
						}
						d = fm.Literal(a, m, k, *span)
					case 5:
						d = fm.Scaled(a, m, k, *span)
					}
					var ok bool
					if mode == 12 {
						req, ok = d.AppendPiPatch(req)
					} else {
						req, ok = d.AppendPi(req)
					}
					if !ok {
						continue
					}
				}
				left = len(req) - 24 - 4*k*n
			}
			if len(list) >= 8 {
				return fmt.Errorf("select up to eight methods with -only")
			}
			if len(req) > 64<<20 || (*resident && len(req) > 0x7ffff8) {
				return fmt.Errorf("%s needs %d bytes, check RAM slot capacity or use -resident=false", name, len(req))
			}
			if *resident {
				readLimit = 4 * time.Second
				if err := store(p, uint32(len(list)), req); err != nil {
					return fmt.Errorf("uploading %s %s: %w", shape, name, err)
				}
			}
			list = append(list, method{name: name, payload: req, slot: uint32(len(list)), left: left})
		}
		if len(list) == 0 {
			return fmt.Errorf("no applicable methods")
		}
		for round := -1; round < *rounds; round++ {
			if round >= 0 {
				if round%2 == 0 {
					rng.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
				} else {
					slices.Reverse(list)
				}
			}
			for i := range list {
				f := &list[i]
				time.Sleep(6 * time.Millisecond)
				t := time.Now()
				readLimit = 4 * time.Second
				if m*k*n*reps > 25000000 {
					readLimit += time.Duration(m*k*n*reps) * 150 * time.Nanosecond
				}
				request := f.payload
				if *resident {
					request = words(17, f.slot, uint32(len(f.payload)), uint32(reps), word(f.payload, 5))
				}
				r, e := retryProduct(p, request)
				elapsed := time.Since(t)
				if e != nil {
					return fmt.Errorf("%s %s %d: %w", shape, f.name, round, e)
				}
				if round == -1 {
					f.worst, e = verify(r, a, b, m, k, n)
					if e != nil {
						return e
					}
					f.sum = word(r, 2)
					le.PutUint32(f.payload[20:], 1)
				} else if len(r) != 16 || word(r, 2) != f.sum {
					return fmt.Errorf("output changed: %s", f.name)
				}
				fmt.Printf("%s,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%08x,%d,%.3g\n", time.Now().UTC().Format(time.RFC3339Nano), *kind, m, k, n, round, i, f.name, word(r, 1), word(r, 0), elapsed.Microseconds(), len(f.payload), f.left, crc32.ChecksumIEEE(f.payload[24:]), word(r, 3), f.worst)
			}
		}
	}
	return nil
}

func store(p io.ReadWriter, slot uint32, data []byte) error {
	for pos := 0; pos < len(data); {
		end := min(len(data), pos+4064)
		req := append(words(16, slot, uint32(pos)), data[pos:end]...)
		r, err := retryProduct(p, req)
		if err != nil {
			return fmt.Errorf("at byte %d: %w", pos, err)
		}
		if len(r) != 4 || word(r, 0) != uint32(end) {
			return fmt.Errorf("wrong upload acknowledgement")
		}
		pos = end
	}
	return nil
}

// Repeating a matrix product or an absolute-offset RAM fragment is safe.
// Never automatically resend a flash commit.
func retryProduct(p io.ReadWriter, data []byte) ([]byte, error) {
	for retry := 0; ; retry++ {
		r, e := call(p, 2, data)
		if e != os.ErrDeadlineExceeded || retry >= 3 {
			return r, e
		}
		fmt.Fprintln(os.Stderr, time.Now().UTC(), "retry after serial timeout, op", word(data, 0), "index", word(data, 1))
		time.Sleep(30 * time.Millisecond)
	}
}
