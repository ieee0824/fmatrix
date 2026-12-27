//go:build arm.6 && armprobe && zeroprobe && !largeframeprobe

package main

const (
	frameBytes = 4 << 20
	maxRows    = 16384
)
