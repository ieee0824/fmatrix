package fixture

// ScaleMatrix returns centred test images or a rectangular public
// BF16 slice. It verifies content through the underlying reader.
func ScaleMatrix(label string, k int) ([]float32, int, error) {
	if label == "mnist" {
		a, _, err := MNISTCross(1024, k, 1)
		for i := range a {
			a[i] -= 128
		}
		return a, 1024, err
	}
	w, err := WeightSample(label, k)
	return w, 384, err
}
