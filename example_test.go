package flic_test

import (
	"bytes"
	"fmt"
	"log"
	"os"

	"samuelks.com/flic"
)

func ExampleDecoder_Frames() {
	b, err := os.ReadFile("testdata/alex.flc")
	if err != nil {
		log.Fatal(err)
	}
	d, err := flic.NewDecoder(bytes.NewReader(b), nil)
	if err != nil {
		log.Fatal(err)
	}
	for im, err := range d.Frames() {
		if err != nil {
			log.Print(err)
		}
		if im == nil {
			continue
		}
		// im is only valid until the next iteration.
		fmt.Println(im.Bounds().Size(), d.Header.FrameDelay())
	}
	// Output:
	// (128,100) 71ms
	// (128,100) 71ms
	// (128,100) 71ms
}
