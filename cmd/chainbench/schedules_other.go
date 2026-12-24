//go:build !chainbench || !arm64 || purego

package main

func schedules(*problem, []int32) []trial { panic("core requires arm64 with -tags chainbench") }
