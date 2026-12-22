package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmatrix/internal/wm"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	wmPhases     = flag.Bool("wm-phases", false, "include Zero stage timings on tiled W2 schedules (v42 or later)")
	wmCheckpoint = flag.String("checkpoint", "", "Pixel A W2 second-qv checkpoint prefix (no suffix)")
	wmProfile    = flag.String("profile", "fp32", "scalar, fp32, w8-dual, w8, w4, w4g32, w8g32 mixed, w4-l2, w4-fit, w8-fit, w4-16, w8-16, w4-fit16, w8-fit16 or w4g32-fit. Append /original for all visits or /decode for v36 tiled attention and short exp. Use /stream with row-scaled w4 and w8, or /wide with w8-16 on v39, or /shared for v40 compact W2 histories. v41 supports w6-16 or w6-fit16")
	wmPrompt     = flag.String("prompt", "", "nonempty UTF-8 prefix for wm or wm-plan")
	wmGenerate   = flag.Int("generate", 1, "greedy tokens to generate, within the 64-position context")
	wmCorpus     = flag.String("wm-input", "", "one prefix per line for wm-bench, wm-bench-plan or wm-plan")
	wmStart      = flag.Int("wm-start", 0, "first line, zero based")
	wmDocs       = flag.Int("wm-docs", 1, "number of lines to benchmark")
	wmSteps      = flag.Int("wm-steps", 16, "teacher-forced steps from each line (1..64)")
	wmOracle     = flag.String("wm-oracle", "", "directory of local reference outputs, checked before timing")
	wmDump       = flag.String("wm-dump", "", "new private directory in which to keep warm-up logits")
)

func writePrivate(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	closed := f.Close()
	if e != nil {
		return e
	}
	return closed
}

func wmProbe(p io.ReadWriter, names string) error {
	if p == nil {
		return nil
	}
	version, err := appVersion(p, "auto")
	if err != nil {
		return err
	}
	if *wmPhases && version < 42 {
		return fmt.Errorf("W2 phase timing needs application v42")
	}
	for _, name := range strings.Split(names, ",") {
		if spec, e := wm.Select(name); e == nil && spec.Kernel[wm.Embedding] >= 111 && version < 41 {
			return fmt.Errorf("profile %s needs application v41, current v%d", name, version)
		}
		if spec, e := wm.Select(name); e == nil && spec.Flags&^wm.Decode != 0 && version < 40 {
			return fmt.Errorf("profile %s needs application v40, current v%d", name, version)
		}
		if spec, e := wm.Select(name); e == nil && spec.Kernel[wm.Embedding] >= 105 && version < 39 {
			return fmt.Errorf("profile %s needs application v39, current v%d", name, version)
		}
		if spec, e := wm.Select(name); e == nil && spec.Kernel[wm.Embedding] >= 103 && version < 38 {
			return fmt.Errorf("profile %s needs application v38, current v%d", name, version)
		}
		if spec, e := wm.Select(name); e == nil && (spec.Flags&^wm.Optimized) != 0 && version < 36 {
			return fmt.Errorf("profile %s needs application v36, current v%d", name, version)
		}
	}
	if version < 33 {
		return fmt.Errorf("Pixel W2 requires application v33, current v%d", version)
	}
	return nil
}

func wmPrefix(model *wm.Checkpoint, fromFile bool) ([][]uint32, int, error) {
	if !fromFile {
		ids := model.Encode(*wmPrompt)
		if len(ids) < 1 || len(ids) > wm.Length || *wmGenerate < 1 || *wmGenerate > wm.Length-len(ids)+1 || !utf8.ValidString(*wmPrompt) {
			return nil, 0, fmt.Errorf("need a nonempty UTF-8 prompt and 1..%d generated tokens for this %d-token prompt", max(0, 65-len(ids)), len(ids))
		}
		return [][]uint32{ids}, len(ids) + *wmGenerate - 1, nil
	}
	if *wmPrompt != "" || *wmStart < 0 || *wmDocs < 1 || *wmSteps < 1 || *wmSteps > wm.Length || *wmCorpus == "" {
		return nil, 0, fmt.Errorf("provide -wm-input, -wm-steps 1..64 and a valid line range")
	}
	raw, err := os.ReadFile(*wmCorpus)
	if err != nil {
		return nil, 0, err
	}
	if !utf8.Valid(raw) {
		return nil, 0, fmt.Errorf("invalid UTF-8 input")
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if *wmStart > len(lines) || *wmDocs > len(lines)-*wmStart {
		return nil, 0, fmt.Errorf("line range outside input")
	}
	ids := make([][]uint32, *wmDocs)
	for j, line := range lines[*wmStart : *wmStart+*wmDocs] {
		tokens := model.Encode(strings.TrimSuffix(line, "\r"))
		if len(tokens) < *wmSteps {
			return nil, 0, fmt.Errorf("line %d has fewer than %d tokens", j+*wmStart, *wmSteps)
		}
		ids[j] = tokens[:*wmSteps]
	}
	return ids, *wmSteps, nil
}

// Parse in all modes, including no-reference generation. Verify the returned
// top index for every position, independently of the firmware checksum.
func wmReply(r []byte, steps int) (logits []byte, top []uint32, err error) {
	if steps < 1 || steps > wm.Length || len(r) != 16+4*steps*(wm.Vocab+1) || word(r, 1) != 1 || word(r, 3) < 33 {
		return nil, nil, fmt.Errorf("malformed W2 output")
	}
	logits = r[16 : 16+4*steps*wm.Vocab]
	top = make([]uint32, steps)
	var checksum uint32
	for j := range steps {
		largest := float32(-math.MaxFloat32)
		var best uint32
		for k := range wm.Vocab {
			bits := word(logits, j*wm.Vocab+k)
			checksum = 31*checksum + bits
			if bits&0x7f800000 == 0x7f800000 {
				return nil, nil, fmt.Errorf("nonfinite logit at %d,%d", j, k)
			}
			if v := math.Float32frombits(bits); v > largest {
				largest = v
				best = uint32(k)
			}
		}
		top[j] = word(r, 4+steps*wm.Vocab+j)
		if best != top[j] {
			return nil, nil, fmt.Errorf("wrong argmax at step %d", j)
		}
	}
	for _, v := range top {
		checksum = 31*checksum + v
	}
	if checksum != word(r, 2) {
		return nil, nil, fmt.Errorf("W2 checksum mismatch")
	}
	return logits, top, nil
}

func wmCall(p io.ReadWriter, slot, length, steps int, kind uint32) ([]byte, error) {
	readLimit = 10*time.Second + time.Duration(steps)*500*time.Millisecond
	return retryProduct(p, words(17, uint32(slot), uint32(length), 1, kind))
}

type wmRun struct {
	Profile   string `json:"profile"`
	Weights   int    `json:"weight_bytes"`
	Known     int    `json:"input_tokens"`
	Steps     int    `json:"steps"`
	InputSHA  string `json:"request_sha256"`
	OutputSHA string `json:"logits_sha256,omitempty"`
	Time      uint32 `json:"device_us,omitempty"`
	Generated string `json:"generated,omitempty"`
	Bytes     []byte `json:"generated_bytes,omitempty"`
}

func wmOne(p io.ReadWriter) error {
	if err := wmProbe(p, *wmProfile); err != nil {
		return err
	}
	if *wmDocs != 1 {
		return fmt.Errorf("wm and wm-plan take one input")
	}
	if *resultFile != "" {
		if _, e := os.Lstat(*resultFile); !os.IsNotExist(e) {
			return fmt.Errorf("refusing to replace %s", *resultFile)
		}
	}
	model, e := wm.Load(*wmCheckpoint)
	if e != nil {
		return e
	}
	lines, steps, e := wmPrefix(model, *wmCorpus != "")
	if e != nil {
		return e
	}
	profile, e := wm.Select(*wmProfile)
	if e != nil {
		return e
	}
	packed, e := model.Build(profile)
	if e != nil {
		return e
	}
	req, e := packed.Request(lines[0], steps)
	if e != nil {
		return e
	}
	record := wmRun{Profile: *wmProfile, Weights: packed.Bytes(), Known: len(lines[0]), Steps: steps, InputSHA: fmt.Sprintf("%x", sha256.Sum256(req))}
	if p == nil {
		if *resultFile != "" {
			if e := writePrivate(*resultFile, req); e != nil {
				return e
			}
		}
	} else {
		if e := store(p, 0, req); e != nil {
			return e
		}
		reply, e := wmCall(p, 0, len(req), steps, 0)
		if e != nil {
			return e
		}
		logits, top, e := wmReply(reply, steps)
		if e != nil {
			return e
		}
		record.Time = word(reply, 0)
		record.OutputSHA = fmt.Sprintf("%x", sha256.Sum256(logits))
		if *wmCorpus == "" {
			raw, e := model.Decode(top[record.Known-1:])
			if e != nil {
				return e
			}
			if utf8.Valid(raw) {
				record.Generated = string(raw)
			} else {
				record.Bytes = raw
			}
		}
		if *resultFile != "" {
			if e := writePrivate(*resultFile, logits); e != nil {
				return e
			}
		}
	}
	return json.NewEncoder(os.Stdout).Encode(record)
}

func wmRecipe(profile string) string {
	key, _, _ := strings.Cut(profile, "/")
	switch key {
	case "scalar", "fp32-nohint":
		return "fp32"
	case "w8-dual", "w8-pair":
		return "w8"
	case "w4-pair":
		return "w4"
	}
	return key
}
func wmCheckOutput(doc int, name string, logits []byte) error {
	if *wmDump != "" {
		path := filepath.Join(*wmDump, fmt.Sprintf("%s-%02d.logits", strings.ReplaceAll(name, "/", "-"), doc))
		if e := writePrivate(path, logits); e != nil {
			return e
		}
	}
	if *wmOracle != "" {
		path := filepath.Join(*wmOracle, fmt.Sprintf("%s-%02d.logits", wmRecipe(name), doc))
		want, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if len(want) < len(logits) || !bytes.Equal(want[:len(logits)], logits) {
			return fmt.Errorf("W2 score mismatch: %s, line %d, %d returned bytes, digest %x", name, doc, len(logits), sha256.Sum256(logits))
		}
	}
	return nil
}

type wmJob struct {
	name          string
	slot          int
	model         *wm.Packed
	n             int
	sum           uint32
	input, output string
}

const wmPhasesCSV = "other,pool,query,qk,softmax,pv,att_output,norm,up_gate,silu,down,head,choose"

func wmPhaseValues(r []byte, warmup bool) (string, error) {
	if !*wmPhases {
		return "", nil
	}
	count := strings.Count(wmPhasesCSV, ",") + 1
	if warmup {
		return strings.Repeat(",", count), nil
	}
	if len(r) != 40+4*count {
		return "", fmt.Errorf("invalid phase length")
	}
	var elapsed uint64
	var b strings.Builder
	for j := range count {
		t := word(r, 10+j)
		elapsed += uint64(t)
		fmt.Fprintf(&b, ",%d", t)
	}
	if elapsed != uint64(word(r, 0)) {
		return "", fmt.Errorf("phase sum mismatch")
	}
	return b.String(), nil
}

func wmBench(p io.ReadWriter) error {
	if e := wmProbe(p, *methods); e != nil {
		return e
	}
	model, e := wm.Load(*wmCheckpoint)
	if e != nil {
		return e
	}
	lines, steps, e := wmPrefix(model, true)
	if e != nil {
		return e
	}
	methodsCSV := *methods
	if methodsCSV == "" {
		methodsCSV = "fp32,w8,w4"
	}
	var jobs []*wmJob
	seen := map[string]bool{}
	for j, name := range strings.Split(methodsCSV, ",") {
		if seen[name] || j >= 8 {
			return fmt.Errorf("use 1..8 distinct W2 profiles")
		}
		seen[name] = true
		profile, e := wm.Select(name)
		if e != nil {
			return e
		}
		if *wmPhases && profile.Flags&wm.Tiles == 0 {
			return fmt.Errorf("W2 phases require tiled attention")
		}
		packed, e := model.Build(profile)
		if e != nil {
			return e
		}
		jobs = append(jobs, &wmJob{name: name, slot: j, model: packed})
	}
	if *rounds < 2 || *rounds%2 != 0 {
		return fmt.Errorf("use an even number of rounds >= 2")
	}
	if p != nil && *wmDump != "" {
		if err := os.Mkdir(*wmDump, 0700); err != nil {
			return err
		}
	}
	if p == nil {
		fmt.Println("doc,steps,profile,weight_bytes,request_sha256,model_sha256,metadata_sha256,seed,rounds")
	} else {
		header := "utc,doc,steps,round,order,profile,weight_bytes,version,device_us,cycles,l1d_access,l1d_miss,overflow,midr,cache_type,request_sha256,logits_sha256,oracle"
		if *wmPhases {
			header += "," + wmPhasesCSV
		}
		fmt.Println(header)
	}
	for j, ids := range lines {
		doc := *wmStart + j
		rng := rand.New(rand.NewPCG(*seed, uint64(doc+1)))
		for _, job := range jobs {
			req, e := job.model.Request(ids, steps)
			if e != nil {
				return e
			}
			job.n = len(req)
			job.input = fmt.Sprintf("%x", sha256.Sum256(req))
			if p == nil {
				fmt.Printf("%d,%d,%s,%d,%s,%x,%x,%d,%d\n", doc, steps, job.name, job.model.Bytes(), job.input, model.Digest, model.Metadata, *seed, *rounds)
				continue
			}
			readLimit = 8 * time.Second
			if j == 0 {
				if e := store(p, uint32(job.slot), req); e != nil {
					return e
				}
			} else {
				// Update just the fixed-size suffix. Slot lengths and all
				// weight, profile and angle bytes are unchanged between lines.
				offset := job.n - 4*len(ids)
				ack, e := retryProduct(p, append(words(16, uint32(job.slot), uint32(offset)), req[offset:]...))
				if e != nil {
					return e
				}
				if len(ack) != 4 || word(ack, 0) != uint32(job.n) {
					return fmt.Errorf("wrong input update acknowledgment")
				}
			}
		}
		if p == nil {
			continue
		}
		order := slices.Clone(jobs)
		hashes := map[string]string{}
		var version uint32
		for round := -1; round < *rounds; round++ {
			if round >= 0 && round%2 == 0 {
				rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			} else if round >= 0 {
				slices.Reverse(order)
			}
			for at, job := range order {
				kind := uint32(0)
				if round >= 0 {
					kind = 1
					if *pmu {
						kind = 2
					}
					if *wmPhases {
						if *pmu {
							kind = 3
						} else {
							kind = 4
						}
					}
				}
				r, e := wmCall(p, job.slot, job.n, steps, kind)
				if e != nil {
					return fmt.Errorf("%s doc %d round %d: %w", job.name, doc, round, e)
				}
				if len(r) < 16 || word(r, 1) != 1 || word(r, 3) < 33 || version != 0 && word(r, 3) != version {
					return fmt.Errorf("wrong model reply")
				}
				version = word(r, 3)
				extra := ",,,,,"
				if round < 0 {
					logits, _, e := wmReply(r, steps)
					if e != nil {
						return e
					}
					if e := wmCheckOutput(doc, job.name, logits); e != nil {
						return e
					}
					job.sum = word(r, 2)
					job.output = fmt.Sprintf("%x", sha256.Sum256(logits))
					recipe := wmRecipe(job.name)
					if old, ok := hashes[recipe]; ok && old != job.output {
						return fmt.Errorf("changed result within %s", recipe)
					}
					hashes[recipe] = job.output
				} else {
					size := 16
					if *pmu {
						size = 40
					}
					if *wmPhases {
						size = 40 + 4*(1+strings.Count(wmPhasesCSV, ","))
					}
					if len(r) != size || job.sum != word(r, 2) {
						return fmt.Errorf("unstable scores for %s", job.name)
					}
					if *pmu {
						extra = fmt.Sprintf("%d,%d,%d,%d,%08x,%08x", word(r, 4), word(r, 5), word(r, 6), word(r, 7), word(r, 8), word(r, 9))
					}
				}
				ph, e := wmPhaseValues(r, round < 0)
				if e != nil {
					return e
				}
				fmt.Printf("%s,%d,%d,%d,%d,%s,%d,%d,%d,%s,%s,%s,%t%s\n", time.Now().UTC().Format(time.RFC3339Nano), doc, steps, round, at, job.name, job.model.Bytes(), version, word(r, 0), extra, job.input, job.output, *wmOracle != "", ph)
			}
		}
	}
	return nil
}
