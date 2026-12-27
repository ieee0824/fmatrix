//go:build arm.6 && armprobe && zeroprobe && largeframeprobe

package main

const (
	frameBytes = 10 << 20
	maxRows    = 65536
)
