//go:build arm.6 && !purego

package tritdenseone

import "testing"

func TestARM(t *testing.T) {
	if !CheckARM() {
		t.Fatal("ARM output or paired right bytes")
	}
}
