//go:build chainbench && !purego

package blockdot

import "golang.org/x/sys/cpu"

func modalFastOK(_ []int8) bool { return cpu.ARM64.HasASIMDDP }
