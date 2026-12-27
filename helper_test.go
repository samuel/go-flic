package flic

import (
	"bytes"
	"encoding/binary"
	"image/gif"
	"testing"
)

// chunk returns an encoded chunk with a correct size.
func chunk(typ ChunkType, body ...byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(chunkHeaderSize+len(body)))
	b = binary.LittleEndian.AppendUint16(b, uint16(typ))
	return append(b, body...)
}

// frame returns an encoded frame holding the given subchunks.
func frame(subs ...[]byte) []byte {
	return frameN(len(subs), subs...)
}

// frameN is like frame but claims n subchunks.
func frameN(n int, subs ...[]byte) []byte {
	body := binary.LittleEndian.AppendUint16(nil, uint16(n))
	body = append(body, make([]byte, 8)...)
	return chunk(ChunkFrame, append(body, bytes.Join(subs, nil)...)...)
}

// setSize returns chunk c with its size field changed.
func setSize(c []byte, size uint32) []byte {
	c = bytes.Clone(c)
	binary.LittleEndian.PutUint32(c, size)
	return c
}

// fill returns a FLICopy chunk that sets every pixel of a 2x2 image to v.
func fill(v byte) []byte {
	return chunk(ChunkFLICopy, v, v, v, v)
}

// flcFile returns a file with the given header and chunks. It fills in the size,
// the type if it's zero, and 2x2 dimensions if they are zero.
func flcFile(t testing.TB, h Header, chunks ...[]byte) []byte {
	t.Helper()
	body := bytes.Join(chunks, nil)
	h.Size = uint32(headerSize + len(body))
	if h.Type == 0 {
		h.Type = FileTypeFLC
	}
	if h.Width == 0 && h.Height == 0 {
		h.Width, h.Height = 2, 2
	}
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.LittleEndian, &h); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != headerSize {
		t.Fatalf("header is %d bytes, expected %d", buf.Len(), headerSize)
	}
	buf.Write(body)
	return buf.Bytes()
}

// checkPix compares the pixels of every frame of g, which may be nil.
func checkPix(t *testing.T, g *gif.GIF, want ...[]byte) {
	t.Helper()
	var got [][]byte
	if g != nil {
		for _, im := range g.Image {
			got = append(got, im.Pix)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d frames, got %d", len(want), len(got))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("frame %d: want %v, got %v", i, want[i], got[i])
		}
	}
}

// solid returns the pixels of a 2x2 image filled with v.
func solid(v byte) []byte {
	return []byte{v, v, v, v}
}
