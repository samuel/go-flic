package flic

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// TestBadSubChunks verifies that a bad subchunk costs only itself: the rest of
// its frame and the frames after it are still decoded.
func TestBadSubChunks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame []byte
		want  []byte
		err   string
	}{
		{"PaletteOverrun", frame(chunk(ChunkColor256, 1, 0, 200, 100), fill(2)), solid(2), "overruns 256 color palette"},
		{"ShortPalette", frame(chunk(ChunkColor256, 1, 0, 0, 1, 9), fill(2)), solid(2), "Color256 chunk premature end"},
		{"ShortFLICopy", frame(chunk(ChunkFLICopy, 2, 2, 2)), []byte{2, 2, 2, 1}, "FLI copy chunk has 3 bytes"},
		{"ShortPostageStamp", frame(chunk(ChunkPostageStamp, 1), fill(2)), solid(2), "postage stamp premature end"},
		{"SubChunkCountTooHigh", frameN(3, fill(2)), solid(2), "frame ends after 1 of 3 subchunks"},
		{"SubChunkSizeInvalid", frame(fill(2), setSize(fill(3), 5)), solid(2), "chunk size invalid"},
		{"SubChunkPastFrame", frame(setSize(fill(2), 50)), solid(2), "runs past the end of its frame"},
		{"ByteRun", frame(chunk(ChunkByteRun, 1, 2, 7, 1)), []byte{7, 7, 1, 1}, "rle data premature end"},
		{"DeltaFLI", frame(chunk(ChunkDeltaFLI, 0, 0, 2, 0, 1, 0, 2, 5, 6)), []byte{5, 6, 1, 1}, "delta fli premature end"},
		{"DeltaFLC", frame(chunk(ChunkDeltaFLC, 2, 0, 1, 0, 0, 1, 5, 6)), []byte{5, 6, 1, 1}, "delta flc premature end"},
		{"NestedFrame", frame(frame(fill(3)), fill(2)), solid(2), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := flcFile(t, Header{Frames: 3}, frame(fill(1)), tc.frame, frame(fill(3)))
			for _, resync := range []bool{false, true} {
				// Resync takes a frame with an implausible header for damage and skips it.
				if resync && !plausibleChunk(tc.frame, false) {
					continue
				}
				g, err := RenderGIF(bytes.NewReader(data), &Options{Resync: resync})
				checkPix(t, g, solid(1), tc.want, solid(3))
				if tc.err == "" {
					if err != nil {
						t.Errorf("unexpected error %v", err)
					}
					continue
				}
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Errorf("expected an error containing %q, got %v", tc.err, err)
				}
				if errors.Is(err, io.ErrUnexpectedEOF) {
					t.Errorf("the file isn't truncated, but got %v", err)
				}
			}
		})
	}
}

// TestColorChunkPartial verifies that updates before a bad one are kept.
func TestColorChunkPartial(t *testing.T) {
	c, err := decodeColorData([]byte{2, 0, 0, 1, 1, 2, 3, 200, 100}, ChunkColor256)
	if err == nil {
		t.Error("expected an error")
	}
	if c == nil || len(c.Updates) != 1 {
		t.Fatalf("expected 1 update, got %+v", c)
	}
}

// TestSubChunkErrorsKept verifies that every error in a frame is reported.
func TestSubChunkErrorsKept(t *testing.T) {
	data := flcFile(t, Header{}, frameN(2, chunk(ChunkByteRun, 1)))
	_, err := Decode(bytes.NewReader(data), nil)
	for _, want := range []string{"rle data premature end", "frame ends after 1 of 2 subchunks"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected an error containing %q, got %v", want, err)
		}
	}
}

// TestTruncated cuts files short at every possible place. Any cut other than one
// between top-level chunks must be reported as io.ErrUnexpectedEOF.
func TestTruncated(t *testing.T) {
	prefix := chunk(ChunkPrefix, make([]byte, 10)...)
	first := frame(
		chunk(ChunkColor256, 1, 0, 0, 1, 7, 8, 9),
		chunk(ChunkPostageStamp, append([]byte{1, 0, 1, 0, 0, 0}, chunk(ChunkFLICopy, 5)...)...),
		chunk(ChunkByteRun, 1, 2, 7, 1, 2, 8),
		chunk(ChunkLabel, 1, 2, 3),
		chunk(ChunkBlack),
	)
	padded := setSize(append(frame(fill(1)), make([]byte, 5)...), uint32(len(frame(fill(1)))+5))
	data := flcFile(t, Header{}, prefix, first, padded)
	boundaries := map[int]bool{
		headerSize:                            true,
		headerSize + len(prefix):              true,
		headerSize + len(prefix) + len(first): true,
		len(data):                             true,
	}
	for n := headerSize; n <= len(data); n++ {
		_, err := Decode(bytes.NewReader(data[:n]), nil)
		if boundaries[n] {
			if err != nil {
				t.Errorf("cut at %d: unexpected error %v", n, err)
			}
		} else if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("cut at %d: expected io.ErrUnexpectedEOF, got %v", n, err)
		}
	}
}

// TestReadError verifies that an error from the underlying reader is reported,
// including after skipped data.
func TestReadError(t *testing.T) {
	errDisk := errors.New("disk failure")
	junk := []byte{1, 2, 3}
	for _, tc := range []struct {
		name        string
		data        []byte
		wantSkipped bool
	}{
		{"AfterSkip", flcFile(t, Header{}, frame(fill(1)), junk), true},
		{"InSubChunk", flcFile(t, Header{}, setSize(frame(fill(1)), 100)), false},
		{"BetweenChunks", flcFile(t, Header{}, frame(fill(1))), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := io.MultiReader(bytes.NewReader(tc.data), iotest.ErrReader(errDisk))
			f, err := Decode(r, &Options{Resync: true})
			if !errors.Is(err, errDisk) {
				t.Errorf("expected the read error, got %v", err)
			}
			var skipped *SkippedDataError
			if got := errors.As(err, &skipped); got != tc.wantSkipped {
				t.Errorf("expected *SkippedDataError %v, got %v", tc.wantSkipped, err)
			}
			if len(f.Chunks) != 1 {
				t.Errorf("expected 1 chunk, got %d", len(f.Chunks))
			}
		})
	}
}

// TestCorruptDelta verifies that a delta that draws outside the image keeps the
// operations before that point, and that later frames are still rendered.
func TestCorruptDelta(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta []byte
		want  []byte
	}{
		{"FLIColumn", chunk(ChunkDeltaFLI, 0, 0, 2, 0, 1, 0, 2, 5, 6, 1, 9, 1, 7), []byte{5, 6, 1, 1}},
		{"FLCColumn", chunk(ChunkDeltaFLC, 2, 0, 1, 0, 0, 1, 5, 6, 1, 0, 9, 1, 7, 8), []byte{5, 6, 1, 1}},
		{"FLCLine", chunk(ChunkDeltaFLC, 2, 0, 1, 0, 0, 1, 5, 6, 0xfb, 0xff, 0, 0), []byte{5, 6, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := flcFile(t, Header{}, frame(fill(1)), frame(tc.delta), frame(fill(3)))
			g, err := RenderGIF(bytes.NewReader(data), nil)
			checkPix(t, g, solid(1), tc.want, solid(3))
			if !errors.Is(err, ErrCorruptDelta) {
				t.Errorf("expected ErrCorruptDelta, got %v", err)
			}
		})
	}
}

// TestFramesErrors verifies which errors Frames yields with an image, and that it
// continues after an error.
func TestFramesErrors(t *testing.T) {
	data := flcFile(t, Header{}, frame(fill(1)), frameN(2, fill(2)), frame(fill(3)), []byte{1, 2})
	d, err := NewDecoder(bytes.NewReader(data), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ image, err bool }{{true, false}, {true, true}, {true, false}, {false, true}}
	var i int
	for im, err := range d.Frames() {
		if i >= len(want) {
			t.Fatalf("expected %d iterations", len(want))
		}
		if (im != nil) != want[i].image || (err != nil) != want[i].err {
			t.Errorf("iteration %d: want image %v and error %v, got image %v and error %v", i, want[i].image, want[i].err, im != nil, err)
		}
		i++
	}
	if i != len(want) {
		t.Errorf("expected %d iterations, got %d", len(want), i)
	}
}

// TestDeltaFLCSkipToEnd verifies that skipping to the end of the image is valid if
// nothing is drawn there.
func TestDeltaFLCSkipToEnd(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		ok   bool
	}{
		{"NoPackets", []byte{1, 0, 0xfe, 0xff, 0, 0}, true},
		{"Packet", []byte{1, 0, 0xfe, 0xff, 1, 0, 0, 1, 5, 6}, false},
		{"LastPixel", []byte{1, 0, 0xfe, 0xff, 5, 0x80, 0, 0}, false},
		{"PastEnd", []byte{1, 0, 0xfd, 0xff, 0, 0}, false},
		{"LineAfterEnd", []byte{2, 0, 0xfe, 0xff, 0, 0, 0, 0}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ops, err := decodeDeltaFLC(tc.data, 2, 2)
			if len(ops) != 0 {
				t.Errorf("expected no ops, got %+v", ops)
			}
			if tc.ok && err != nil {
				t.Errorf("unexpected error %v", err)
			}
			if !tc.ok && !errors.Is(err, ErrCorruptDelta) {
				t.Errorf("expected ErrCorruptDelta, got %v", err)
			}
		})
	}
}

// TestFLICopyAnimatorSize verifies that a FLICopy chunk with the size Animator
// stores, which is 2 bytes too small, still gives the whole image.
func TestFLICopyAnimatorSize(t *testing.T) {
	even := setSize(chunk(ChunkFLICopy, 1, 2, 3, 4), 2*2+4)
	// Animator rounds the size of an odd image up and adds a pad byte.
	odd := setSize(chunk(ChunkFLICopy, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0), 3*3+5)
	for _, tc := range []struct {
		name  string
		h     Header
		frame []byte
		want  []byte
		err   string
	}{
		{"Even", Header{Width: 2, Height: 2}, frame(even), []byte{1, 2, 3, 4}, ""},
		{"Odd", Header{Width: 3, Height: 3}, frame(odd), []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}, ""},
		{"NoPixelsLeft", Header{Width: 2, Height: 2}, frame(even[:chunkHeaderSize+2]), []byte{1, 2, 0, 0}, "FLI copy chunk has 2 bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.h.Frames = 2
			next := frame()
			g, err := RenderGIF(bytes.NewReader(flcFile(t, tc.h, tc.frame, next)), nil)
			checkPix(t, g, tc.want, tc.want)
			if tc.err == "" && err != nil {
				t.Errorf("unexpected error %v", err)
			}
			if tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
				t.Errorf("expected an error containing %q, got %v", tc.err, err)
			}
		})
	}
}
