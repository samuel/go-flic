package flic

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func addSeeds(f *testing.F) {
	files, err := filepath.Glob("testdata/*.fl?")
	if err != nil {
		f.Fatal(err)
	}
	for _, path := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
}

// maxStampPixels bounds the size of the postage stamps FuzzDecode renders.
const maxStampPixels = 1 << 20

// FuzzDecode checks that decoding never panics, with and without resync, that draw
// operations stay inside the image, and that small postage stamps can be rendered.
func FuzzDecode(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, resync := range []bool{false, true} {
			file, _ := Decode(bytes.NewReader(data), &Options{Resync: resync})
			if file == nil {
				continue
			}
			checkChunks(t, file.Chunks, int(file.Header.Width), int(file.Header.Height))
		}
	})
}

func checkChunks(t *testing.T, chunks []Chunk, width, height int) {
	for _, c := range chunks {
		switch c := c.(type) {
		case *FrameChunk:
			checkChunks(t, c.Chunks, width, height)
		case *PostageStampChunk:
			w, h := int(c.Width), int(c.Height)
			checkChunks(t, c.SubChunks(), w, h)
			if w*h <= maxStampPixels {
				_, _ = RenderPostageStamp(c)
			}
		case *DrawChunk:
			for _, op := range c.Ops {
				// A repeated word can go one pixel past the end of the line.
				if op.X < 0 || op.X >= width || op.Y < 0 || op.Y >= height || op.X+op.Count*len(op.Value) > width+1 {
					t.Fatalf("%v op at %d,%d of %d*%d pixels is outside the %dx%d image", c.Type, op.X, op.Y, op.Count, len(op.Value), width, height)
				}
			}
		}
	}
}

// maxRenderPixels bounds the pixel memory a fuzz input can make RenderGIF use.
const maxRenderPixels = 64 << 20

// FuzzRenderGIF checks that rendering never panics, with and without resync.
func FuzzRenderGIF(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = RenderGIF(bytes.NewReader(data), &Options{MaxPixels: maxRenderPixels})
		_, _ = RenderGIF(bytes.NewReader(data), &Options{Resync: true, MaxPixels: maxRenderPixels})
	})
}
