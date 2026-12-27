package flic

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"iter"
	"math"
	"slices"
	"time"
)

var (
	// ErrNoFrames is returned by RenderGIF for a file with no frames.
	ErrNoFrames = errors.New("flic: no frames rendered")
	// ErrPixelLimit is wrapped by the error RenderGIF returns when the frames
	// would exceed Options.MaxPixels.
	ErrPixelLimit = errors.New("flic: pixel limit exceeded")
	// ErrUnsupportedChunk is wrapped by the error for image chunks that were
	// left out because their type can't be rendered.
	ErrUnsupportedChunk = errors.New("flic: unsupported image chunk")
)

// maxGIFDelay is the longest delay a GIF can store, in centiseconds.
const maxGIFDelay = math.MaxUint16

// RenderGIF renders each frame of a FLIC as a full image. The result can be encoded
// with gif.EncodeAll, but full frames make a large file, so running it through a GIF
// optimizer first is worthwhile. For damaged input, the frames that could be
// rendered are returned along with the error. Image chunks that can't be rendered
// are left out and reported once per type with an error wrapping
// ErrUnsupportedChunk. Other unknown chunks are ignored. Once the frames would exceed
// Options.MaxPixels, rendering stops with an error wrapping ErrPixelLimit.
func RenderGIF(r io.Reader, opts *Options) (*gif.GIF, error) {
	d, err := NewDecoder(r, opts)
	if err != nil {
		return nil, err
	}

	var maxPixels int64
	if opts != nil {
		maxPixels = int64(opts.MaxPixels)
	}
	framePixels := int64(d.Header.Width) * int64(d.Header.Height)
	if maxPixels > 0 && framePixels > maxPixels {
		return nil, fmt.Errorf("%w: a %dx%d frame is more than %d pixels",
			ErrPixelLimit, d.Header.Width, d.Header.Height, maxPixels)
	}

	g := &gif.GIF{
		LoopCount: 0,
	}

	var errs []error
	for im, err := range d.Frames() {
		if err != nil {
			errs = append(errs, err)
		}
		if im == nil {
			continue
		}
		if maxPixels > 0 && int64(len(g.Image)+1)*framePixels > maxPixels {
			errs = append(errs, fmt.Errorf("%w: frame %d would bring the total over %d pixels",
				ErrPixelLimit, len(g.Image)+1, maxPixels))
			break
		}
		im2 := *im
		im2.Pix = slices.Clone(im.Pix)
		im2.Palette = slices.Clone(im.Palette)
		g.Image = append(g.Image, &im2)
		g.Delay = append(g.Delay, gifDelay(d.Header.FrameDelay(), len(g.Delay)))
	}
	dropRingFrame(g, int(d.Header.Frames))
	if len(errs) != 0 {
		if len(g.Image) == 0 {
			g = nil
		}
		return g, errors.Join(errs...)
	}
	if len(g.Image) == 0 {
		return nil, ErrNoFrames
	}
	return g, nil
}

// Frames returns an iterator that renders the remaining frames one at a time. Each
// is shown for Header.FrameDelay. The per-frame delay override is ignored because
// it doesn't look reliable.
//
// The image is reused, so it's only valid until the next iteration and must not be
// changed. Copy its pixels and palette to keep it.
//
// A frame with damage is yielded along with its error. An error that doesn't belong
// to a frame comes with a nil image. In both cases iteration continues if the
// decoder can read on, and otherwise ends by itself. Image chunks that can't be
// rendered are left out and reported once per type with an error wrapping
// ErrUnsupportedChunk.
//
// A file usually ends with a ring frame, which repeats the first frame to make a
// loop. It's yielded like any other frame. Options.MaxPixels is ignored.
//
// Ranging over Frames again resumes with the next frame. Frames read through Chunks
// or ReadChunk are not applied to the image, so don't mix them with Frames.
func (d *Decoder) Frames() iter.Seq2[*image.Paletted, error] {
	return func(yield func(*image.Paletted, error) bool) {
		if d.canvas == nil {
			width, height := int(d.Header.Width), int(d.Header.Height)
			if int64(width)*int64(height) > math.MaxInt {
				yield(nil, fmt.Errorf("flic: a %dx%d frame is too large for this platform", width, height))
				return
			}
			pal := make(color.Palette, 256)
			for i := range pal {
				pal[i] = color.NRGBA{A: 255}
			}
			d.canvas = image.NewPaletted(image.Rect(0, 0, width, height), pal)
			d.unsupported = make(map[ChunkType]bool)
		}
		for c, err := range d.Chunks() {
			fc, ok := c.(*FrameChunk)
			if !ok {
				if err != nil && !yield(nil, err) {
					return
				}
				continue
			}
			if !yield(d.canvas, errors.Join(err, d.applyFrame(fc))) {
				return
			}
		}
	}
}

// applyFrame draws a frame on the canvas. It returns an error for image chunks of
// unsupported types that haven't been reported yet.
func (d *Decoder) applyFrame(c *FrameChunk) error {
	var errs []error
	for _, sc := range c.Chunks {
		switch sc := sc.(type) {
		case *ColorChunk:
			ApplyColorChunk(d.canvas, sc)
		case *DrawChunk:
			ApplyDrawChunk(d.canvas, sc)
		case *FLICopyChunk:
			ApplyFLICopyChunk(d.canvas, sc)
		case *BlackChunk:
			ApplyBlackChunk(d.canvas)
		case *UnknownChunk:
			switch sc.Type {
			case ChunkDTAByteRun, ChunkDTACopy, ChunkDTADelta:
				if !d.unsupported[sc.Type] {
					d.unsupported[sc.Type] = true
					errs = append(errs, fmt.Errorf("%w: %v", ErrUnsupportedChunk, sc.Type))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// gifDelay returns the delay of frame i in centiseconds, given the exact delay
// between frames. It rounds the time each frame starts rather than the delay, so
// that rounding errors don't add up over the animation.
func gifDelay(delay time.Duration, i int) int {
	const cs = 10 * time.Millisecond
	delay = min(delay, maxGIFDelay*cs)
	start := (time.Duration(i)*delay + cs/2) / cs
	end := (time.Duration(i+1)*delay + cs/2) / cs
	return int(end - start)
}

// dropRingFrame removes the ring frame, the extra last frame that returns the
// animation to its first frame. It must match the first frame, since a file with a
// wrong header frame count can have a real frame in that position.
func dropRingFrame(g *gif.GIF, frames int) {
	if frames < 1 || len(g.Image) != frames+1 {
		return
	}
	first, last := g.Image[0], g.Image[frames]
	if !slices.Equal(first.Pix, last.Pix) || !slices.Equal(first.Palette, last.Palette) {
		return
	}
	g.Image = g.Image[:frames]
	g.Delay = g.Delay[:frames]
}

// RenderPostageStamp returns a rendered version of a postage stamp chunk. It
// returns an error for a stamp that holds a *PostageStampTableChunk, since that
// needs the first frame.
func RenderPostageStamp(c *PostageStampChunk) (*image.Paletted, error) {
	// Paletted pixels are 8-bit indices but the six-cube palette only covers 216
	// entries, so pad it to keep any out-of-cube index in range.
	pal := make(color.Palette, 256)
	n := copy(pal, PostageStampPalette())
	for i := n; i < len(pal); i++ {
		pal[i] = color.NRGBA{A: 255}
	}
	if int64(c.Width)*int64(c.Height) > math.MaxInt {
		return nil, fmt.Errorf("flic: a %dx%d postage stamp is too large for this platform", c.Width, c.Height)
	}
	im := image.NewPaletted(image.Rect(0, 0, int(c.Width), int(c.Height)), pal)
	switch sc := c.Chunk.(type) {
	case *DrawChunk:
		ApplyDrawOps(im, sc.Ops)
	case *FLICopyChunk:
		ApplyFLICopyChunk(im, sc)
	case *PostageStampTableChunk:
		return nil, errors.New("flic: postage stamp has a color table instead of an image")
	case nil:
		return nil, errors.New("flic: postage stamp has no subchunk")
	default:
		return nil, fmt.Errorf("flic: unhandled postage stamp subchunk %v", sc.ChunkType())
	}
	return im, nil
}

// ApplyDrawOps applies a set of draw operations to an image. Operations that fall
// outside the image are dropped and writes are clipped to the end of their scanline.
func ApplyDrawOps(im *image.Paletted, ops []DrawOp) {
	b := im.Bounds()
	width, height := b.Dx(), b.Dy()
	for _, o := range ops {
		if o.X < 0 || o.X >= width || o.Y < 0 || o.Y >= height || len(o.Value) == 0 {
			continue
		}
		off := o.Y*im.Stride + o.X
		rowEnd := o.Y*im.Stride + width
		for range o.Count {
			if off >= rowEnd {
				break
			}
			off += copy(im.Pix[off:rowEnd], o.Value)
		}
	}
}

// ApplyDrawChunk applies the ops from a DrawChunk to im.
func ApplyDrawChunk(im *image.Paletted, c *DrawChunk) {
	ApplyDrawOps(im, c.Ops)
}

// ApplyFLICopyChunk copies the bitmap from a FLICopyChunk into the top-left of
// im. The parts of the bitmap that fall outside im are dropped.
func ApplyFLICopyChunk(im *image.Paletted, c *FLICopyChunk) {
	b := im.Bounds()
	width := min(c.Width, b.Dx())
	for y := range min(c.Height, b.Dy()) {
		src := c.Bitmap[min(y*c.Width, len(c.Bitmap)):]
		copy(im.Pix[y*im.Stride:y*im.Stride+width], src)
	}
}

// ApplyBlackChunk sets all pixels in the image to palette index 0.
func ApplyBlackChunk(im *image.Paletted) {
	width := im.Bounds().Dx()
	for y := range im.Bounds().Dy() {
		clear(im.Pix[y*im.Stride : y*im.Stride+width])
	}
}

// ApplyColorChunk applies the palette updates from a ColorChunk to im. If the
// palette is too short for an update, it is extended with opaque black.
func ApplyColorChunk(im *image.Paletted, c *ColorChunk) {
	for _, u := range c.Updates {
		for len(im.Palette) < u.Offset+len(u.Colors) {
			im.Palette = append(im.Palette, color.NRGBA{A: 255})
		}
		for i, c := range u.Colors {
			im.Palette[u.Offset+i] = c
		}
	}
}
