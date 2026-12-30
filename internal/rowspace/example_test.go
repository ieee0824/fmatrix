package rowspace

import "fmt"

func ExampleBounds_Recover() {
	// The first four rows cover all words. The last could be 000 or 100.
	b := Bounds{Rank: 2, Columns: []Column{{Erased: 1}, {}, {}}}
	d, err := b.Recover([]int8{
		0, 0, 0,
		0, 1, 0,
		1, 0, 0,
		1, 1, 0,
		-1, 0, 0,
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(d.Basis)
	for u := range 1 << len(d.Basis) {
		for _, f := range d.Forms {
			fmt.Print(f.Bit(u))
		}
		fmt.Println()
	}
	// Output:
	// [0 1]
	// 000
	// 100
	// 010
	// 110
}
