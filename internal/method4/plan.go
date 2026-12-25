//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

// Package method4 gives the same experimental plans to the A32 guest
// and the native harness. No method is chosen by measuring its output.
package method4

import (
	"fmatrix/internal/blockdot"
	"fmatrix/panel"
)

type Plan interface {
	Bytes() int
	WorkLen4() int
	Mul4([]int32, []int8, []uint32) error
}

// One numbered list is shared by the guest protocol and the host.
// The shorter guest sweep still includes controls for all five ideas.
var Names = [...]string{
	"dense", "csr", "words-8", "right-paired-8", "gather-paired",
	"partial", "refpack", "route-star", "route-hamming", "route-bytes", "route-compact-hamming", "route-compact",
	"palette", "palette-direct", "spacing-control", "spacing-min",
	"local-chain", "base-8", "paired-8", "walk-8", "factor-paired",
	"gather-words", "spacing-390", "spacing-1030",
}

const GuestCount = 16

var ScanNames = [...]string{
	"dense", "csr", "right-paired-8", "gather-paired", "partial", "refpack",
	"scan-forward", "scan-both", "scan-go", "spacing-control", "spacing-min", "inline-262", "inline-1030",
}
var RebaseNames = [...]string{"dense", "csr", "right-paired-8", "route-compact", "route-rebase"}

var RawNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
	"gather-paired", "scan-both", "palette",
	"modal-direct", "modal-min", "modal-four", "modal-go",
	"flex-single", "flex-fixed", "flex-four", "flex-run", "flex-go",
	"base-8", "local-chain",
}

const RawGuestCount = 17

var JointNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
	"gather-paired", "scan-both", "palette",
	"modal-min", "modal-four", "flex-four", "flex-run",
	"joint-windows", "joint-mode", "joint-rest", "joint-exact", "joint-go",
	"base-8", "local-chain",
}

const JointGuestCount = 17

var ScaleNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
	"gather-paired", "scan-both", "palette",
	"modal-min", "modal-four", "flex-four", "flex-run",
	"joint-mode", "joint-exact", "scale-pos", "scale-lut", "scale-gpr",
	"base-8", "local-chain",
}

const ScaleGuestCount = 17

var CutNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
	"gather-paired", "scan-both", "palette",
	"modal-min", "modal-four", "flex-four", "flex-run",
	"joint-mode", "joint-exact", "scale-pos", "scale-lut", "scale-gpr",
	"cut-inc", "cut-4", "cut-16", "cut-64", "cut-256", "cut-dp64", "cut-dp256", "cut-sorted",
	"base-8", "local-chain",
}

const CutGuestCount = 25

var ShareNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8",
	"gather-paired", "scan-both", "palette",
	"modal-min", "modal-four", "flex-four", "flex-run",
	"joint-mode", "joint-exact", "scale-pos", "scale-lut", "scale-gpr",
	"cut-inc", "cut-4", "cut-16", "cut-64", "cut-256", "cut-dp64", "cut-dp256", "cut-sorted",
	"share-direct", "share-4", "share-after", "share-64", "share-256", "share-sorted", "share-traffic", "share-ordered-traffic",
	"base-8", "local-chain",
}

const ShareGuestCount = 33

var PriceNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "gather-paired", "scan-both",
	"scale-pos", "cut-16", "cut-256", "cut-dp256",
	"share-direct", "share-256", "share-traffic", "share-balanced", "share-a32", "share-choice",
	"base-8", "local-chain",
}

const PriceGuestCount = 17

var CursorNames = [...]string{
	"dense", "csr", "ones-or-csr", "scale-pos", "right-paired-8", "share-direct", "prune-choice",
	"cursor-merge", "cursor-reg", "cursor-reg-raw",
}

const CursorCommonCount = 8

var GuardNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos",
	"share-direct", "share-256", "share-traffic", "share-balanced", "share-a32", "prune-choice",
	"share-guard", "guard-choice", "base-8", "local-chain",
}

const GuardGuestCount = 14

var MixBagNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos", "modal-min", "share-direct",
	"bag-sorted", "bag-runs", "mix-inline", "mix-literal", "mix-steps", "mix-split", "mix-bytes",
	"cut-dp256", "prune-choice", "base-8", "local-chain",
}

const MixBagGuestCount = 15

var BagNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos", "modal-min", "share-direct",
	"bag-input", "bag-degree", "bag-sequence", "bag-sorted", "bag-runs",
	"base-8", "local-chain",
}

const BagGuestCount = 13

var OfferNames = [...]string{
	"dense", "csr", "ones-or-csr", "words-8", "right-paired-8", "scale-pos", "cut-dp256",
	"share-direct", "share-256", "share-traffic", "share-balanced", "share-a32", "prune-choice",
	"row-whole", "row-pair", "row-chord", "row-choice", "cap-min", "cap-near",
	"base-8", "local-chain",
}

const OfferGuestCount = 19

var ScreenNames = [...]string{
	"prune-256", "share-256", "prune-a32", "share-a32",
	"prune-choice", "share-choice", "share-cert",
}

var LatticeNames = [...]string{
	"lattice-cut", "cut-dp256", "lattice-cut-sorted", "cut-sorted",
	"lattice-store", "share-256", "lattice-sorted", "share-sorted",
	"lattice-traffic", "share-traffic", "lattice-ordered-traffic", "share-ordered-traffic",
}

var StateNames = [...]string{"joint-exact", "joint-state", "joint-auto"}

type goJoint struct{ *blockdot.Joint4 }

func (p goJoint) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

type goModal struct{ *blockdot.Modal4 }

func (p goModal) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

type goFlex struct{ *blockdot.FlexSpan4 }

func (p goFlex) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

type goScan struct{ *blockdot.ScanRefs4 }

func (p goScan) Mul4(dst []int32, b []int8, w []uint32) error { return p.MulGo4(dst, b, w) }

type rebase struct{ *blockdot.CompactRoute4 }

func (p rebase) WorkLen4() int                                { return 0 }
func (p rebase) Mul4(dst []int32, b []int8, _ []uint32) error { return p.MulRebased4(dst, b) }

type published struct{ *panel.Plan }

func (p published) Bytes() int    { return p.Storage().Bytes }
func (p published) WorkLen4() int { return p.TableLen() }

type gather struct{ *blockdot.Factors4 }

func (p gather) Mul4(dst []int32, b []int8, work []uint32) error {
	return p.MulFast4(dst, b, work)
}

type directPalette struct{ *blockdot.Palette4 }

func (p directPalette) WorkLen4() int { return 0 }
func (p directPalette) Mul4(dst []int32, b []int8, work []uint32) error {
	return p.MulDirect4(dst, b)
}

// Prepare builds just one representation. Plans used by the two
// machines have identical operand semantics; their right tables differ.
func Prepare(name string, a []int8, m, k int) (Plan, error) {
	switch name {
	case "dense", "csr", "local-chain":
		mode := panel.Dense
		if name == "csr" {
			mode = panel.CSR
		} else if name == "local-chain" {
			mode = panel.LocalChain
		}
		p, err := panel.Prepare(a, m, k, mode)
		if err != nil {
			return nil, err
		}
		return published{p}, nil
	case "lattice-cut", "lattice-cut-sorted":
		if p := blockdot.TryLatticeCut4(a, m, k, name == "lattice-cut-sorted"); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "lattice-store", "lattice-sorted", "lattice-traffic", "lattice-ordered-traffic":
		rule := blockdot.Share256
		switch name {
		case "lattice-sorted":
			rule = blockdot.ShareSorted
		case "lattice-traffic":
			rule = blockdot.ShareTraffic
		case "lattice-ordered-traffic":
			rule = blockdot.ShareOrderedTraffic
		}
		if p := blockdot.TryLatticeShare4(a, m, k, rule); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "cut-inc", "cut-4", "cut-16", "cut-64", "cut-256", "cut-dp64", "cut-dp256", "cut-sorted":
		var p *blockdot.Cut4
		switch name {
		case "cut-inc", "cut-sorted":
			p = blockdot.TryOrderedCut4(a, m, k, name == "cut-sorted")
		default:
			limit := 256
			switch name {
			case "cut-4":
				limit = 4
			case "cut-16":
				limit = 16
			case "cut-64", "cut-dp64":
				limit = 64
			}
			p = blockdot.TryCut4(a, m, k, limit, name == "cut-dp64" || name == "cut-dp256")
		}
		if p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "mix-inline", "mix-literal", "mix-steps", "mix-split", "mix-bytes":
		rule := blockdot.MixBagBytes
		switch name {
		case "mix-inline":
			rule = blockdot.MixBagRuns
		case "mix-literal":
			rule = blockdot.MixBagLiteral
		case "mix-steps":
			rule = blockdot.MixBagSteps
		case "mix-split":
			rule = blockdot.MixBagSplit
		}
		if p := blockdot.TryMixBag4(a, m, k, rule); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "bag-input", "bag-degree", "bag-sequence", "bag-sorted", "bag-runs":
		rule := blockdot.BagInput
		switch name {
		case "bag-degree":
			rule = blockdot.BagDegree
		case "bag-sequence":
			rule = blockdot.BagSequence
		case "bag-sorted":
			rule = blockdot.BagSorted
		case "bag-runs":
			rule = blockdot.BagRuns
		}
		if p := blockdot.TryBag4(a, m, k, rule); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "row-whole", "row-pair", "row-chord":
		rule := blockdot.RowDuplicate
		if name == "row-pair" {
			rule = blockdot.RowPair
		} else if name == "row-chord" {
			rule = blockdot.RowDisjoint
		}
		if q := blockdot.TryRowShare4(a, m, k, rule); q != nil {
			return q.Plan, nil
		}
		return Prepare("csr", a, m, k)
	case "row-choice":
		if p := blockdot.PickRowShare4(a, m, k); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "cap-min", "cap-near":
		if p := blockdot.TryTradeShare4(a, m, k, 196608, name == "cap-near"); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "prune-256", "prune-a32":
		r := blockdot.Share256
		if name == "prune-a32" {
			r = blockdot.ShareA32
		}
		if p := blockdot.TryPrunedShare4(a, m, k, r); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "cursor-merge", "cursor-reg", "cursor-reg-raw", "cursor-auto":
		var original *blockdot.Share4
		if name == "cursor-reg-raw" {
			original = blockdot.TryShare4(a, m, k, blockdot.ShareDirect)
		} else {
			original, _ = blockdot.PickPrunedShare4(a, m, k)
		}
		if original == nil {
			return Prepare("csr", a, m, k)
		}
		p := blockdot.NewCursor4(original)
		if name == "cursor-merge" {
			return p, nil
		}
		if name == "cursor-auto" {
			return autoCursor(p)
		}
		return registerCursor(p)
	case "share-guard":
		if p := blockdot.TryPrunedShare4(a, m, k, blockdot.ShareGuarded); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "guard-choice":
		if p, _ := blockdot.PickGuardedShare4(a, m, k); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "prune-choice":
		if p, _ := blockdot.PickPrunedShare4(a, m, k); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "share-cert":
		if d := blockdot.CertifyShare4(a, m, k); d != nil {
			return d.Plan, nil
		}
		return Prepare("csr", a, m, k)
	case "share-choice":
		if p, _ := blockdot.PickShare4(a, m, k); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "share-balanced", "share-a32", "share-direct", "share-4", "share-after", "share-64", "share-256", "share-sorted", "share-traffic", "share-ordered-traffic":
		rule := blockdot.ShareDirect
		switch name {
		case "share-balanced":
			rule = blockdot.ShareBalanced
		case "share-a32":
			rule = blockdot.ShareA32
		case "share-4":
			rule = blockdot.ShareFixed4
		case "share-after":
			rule = blockdot.ShareAfter
		case "share-64":
			rule = blockdot.Share64
		case "share-256":
			rule = blockdot.Share256
		case "share-sorted":
			rule = blockdot.ShareSorted
		case "share-traffic":
			rule = blockdot.ShareTraffic
		case "share-ordered-traffic":
			rule = blockdot.ShareOrderedTraffic
		}
		if p := blockdot.TryShare4(a, m, k, rule); p != nil {
			return p, nil
		}
		return Prepare("csr", a, m, k)
	case "scale-pos", "scale-lut", "scale-gpr":
		rule := blockdot.ScalePositions
		if name == "scale-lut" {
			rule = blockdot.ScaleLookup
		} else if name == "scale-gpr" {
			rule = blockdot.ScaleMultiply
		}
		if p := blockdot.TryScale4(a, m, k, rule); p != nil {
			return p, nil
		}
		p, err := panel.Prepare(a, m, k, panel.CSR)
		if err != nil {
			return nil, err
		}
		return published{p}, nil
	case "ones-or-csr":
		if p := blockdot.TryOnes4(a, m, k); p != nil {
			return p, nil
		}
		p, err := panel.Prepare(a, m, k, panel.CSR)
		if err != nil {
			return nil, err
		}
		return published{p}, nil
	case "joint-windows", "joint-mode", "joint-rest", "joint-exact", "joint-go", "joint-state", "joint-auto":
		rule := blockdot.JointExact
		switch name {
		case "joint-windows":
			rule = blockdot.JointWindows
		case "joint-mode":
			rule = blockdot.JointMode
		case "joint-rest":
			rule = blockdot.JointResidual
		case "joint-state":
			rule = blockdot.JointState
		case "joint-auto":
			rule = blockdot.JointAuto
		}
		p, err := blockdot.PackJoint4(a, m, k, rule)
		if err != nil {
			return nil, err
		}
		if name == "joint-go" {
			return goJoint{p}, nil
		}
		return p, nil
	case "modal-direct", "modal-min", "modal-four", "modal-go":
		mode := blockdot.ModalBytes
		if name == "modal-direct" {
			mode = blockdot.ModalDirect
		} else if name == "modal-four" {
			mode = blockdot.ModalFour
		}
		p, err := blockdot.PackModal4(a, m, k, mode)
		if err != nil {
			return nil, err
		}
		if name == "modal-go" {
			return goModal{p}, nil
		}
		return p, nil
	case "flex-single", "flex-fixed", "flex-four", "flex-run", "flex-go":
		mode := blockdot.FlexFreeRun
		switch name {
		case "flex-single":
			mode = blockdot.FlexSingles
		case "flex-fixed":
			mode = blockdot.FlexFixed4
		case "flex-four":
			mode = blockdot.FlexFree4
		}
		p, err := blockdot.PackFlexSpan4(a, m, k, mode)
		if err != nil {
			return nil, err
		}
		if name == "flex-go" {
			return goFlex{p}, nil
		}
		return p, nil
	case "words-8":
		return blockdot.PackOctets4(a, m, k, blockdot.Words8)
	case "base-8":
		return blockdot.PackOctets4(a, m, k, blockdot.Base8)
	case "paired-8":
		return blockdot.PackOctets4(a, m, k, blockdot.Paired8)
	case "right-paired-8":
		return blockdot.PackOctets4(a, m, k, blockdot.RightPaired8)
	case "walk-8":
		return blockdot.PackOctets4(a, m, k, blockdot.Walk8)
	case "factor-paired", "gather-words", "gather-paired", "refpack":
		mode := blockdot.RightPaired8
		if name == "gather-words" {
			mode = blockdot.Words8
		}
		p, err := blockdot.PackFactors4(a, m, k, mode)
		if err != nil {
			return nil, err
		}
		if name == "refpack" {
			return p.PackReferences(), nil
		}
		if name == "factor-paired" {
			return p, nil
		}
		return gather{p}, nil
	case "scan-forward", "scan-both", "scan-go":
		q, err := blockdot.PackFactors4(a, m, k, blockdot.RightPaired8)
		if err != nil {
			return nil, err
		}
		p, err := q.ScanReferences(name != "scan-forward")
		if err != nil {
			return nil, err
		}
		if name == "scan-go" {
			return goScan{p}, nil
		}
		return p, nil
	case "route-rebase":
		q, err := blockdot.PackCompactRoute4(a, m, k, 4, blockdot.RowRouteBytes)
		if err != nil {
			return nil, err
		}
		return rebase{q}, nil
	case "inline-262", "inline-1030":
		return blockdot.PackSpacingInline4(a, m, k, name == "inline-1030")
	case "partial":
		return blockdot.PackPartialDict4(a, m, k)
	case "route-star":
		return blockdot.PackRowRoute4(a, m, k, 0, blockdot.RowRouteStar)
	case "route-hamming":
		return blockdot.PackRowRoute4(a, m, k, 4, blockdot.RowRouteHamming)
	case "route-bytes":
		return blockdot.PackRowRoute4(a, m, k, 4, blockdot.RowRouteBytes)
	case "route-compact-hamming":
		return blockdot.PackCompactRoute4(a, m, k, 4, blockdot.RowRouteHamming)
	case "route-compact":
		return blockdot.PackCompactRoute4(a, m, k, 4, blockdot.RowRouteBytes)
	case "palette", "palette-direct":
		p, err := blockdot.PackPalette4(a, m, k)
		if err != nil {
			return nil, err
		}
		if name == "palette-direct" {
			return directPalette{p}, nil
		}
		return p, nil
	case "spacing-control":
		return blockdot.PackSpacing4(a, m, k, blockdot.SpacingControl)
	case "spacing-390":
		return blockdot.PackSpacing4(a, m, k, blockdot.Spacing390)
	case "spacing-1030":
		return blockdot.PackSpacing4(a, m, k, blockdot.Spacing1030)
	case "spacing-min":
		return blockdot.PackSpacing4(a, m, k, blockdot.SpacingMin)
	}
	return nil, blockdot.ErrShape
}
