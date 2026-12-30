//go:build arm && armprobe && !columns && !factorprobe

package main

const hasFactorCases = false

func factorCases([]uint32) bool { return false }
