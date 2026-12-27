# The FLIC file format

This describes FLI and FLC files in full, and the extensions that other programs made to them. It
draws on three kinds of sources, which don't always agree:

- The source code of Autodesk Animator and Animator Pro, which defined the format. This is used where
  sources differ.
- The files in [testdata](testdata/README.md).
- The [CompuPhase description](https://www.compuphase.com/flic.htm) and the
  [FFmpeg](https://github.com/FFmpeg/FFmpeg/blob/n7.1/libavcodec/flicvideo.c) decoder. The sections on
  DTA, EGI, and other variants rely on these alone and haven't been checked against files.

[Differences from other descriptions](#differences-from-other-descriptions) lists where this document
disagrees with the public documentation.

Integers are little-endian. Offsets and sizes are in bytes, and offsets in tables start at the
beginning of the structure or chunk, including its header.

## Structure

A file is a 128-byte header followed by chunks:

```
File header
Prefix chunk            optional, FLC only
  Settings, cel data, or path
Frame chunk             first frame, a full image
  Postage stamp         optional, FLC only
  Palette
  Image
Frame chunk             one per frame, the changes since the frame before
  Palette               only if it changed
  Image                 only if it changed
...
Frame chunk             ring frame, the changes from the last frame to the first
```

The ring frame lets a player loop without decoding the full first frame again. The frame count in the
header doesn't include it. After the ring frame, playback continues with the second frame.

## File header

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 0 | uint32 | size | Size of the file including this header |
| 4 | uint16 | type | See below |
| 6 | uint16 | frames | Number of frames without the ring frame. Animator allows at most 4000. |
| 8 | uint16 | width | Width in pixels. 320 for files from the original Animator. |
| 10 | uint16 | height | Height in pixels. 200 for files from the original Animator. |
| 12 | uint16 | depth | Bits per pixel, 8 for FLI and FLC. Zero also means 8. |
| 14 | uint16 | flags | Bit 0: the file was finished. Bit 1: it has a ring frame. Animator sets both, giving 3. Many other programs write zero, so a zero says nothing. |
| 16 | uint32 | speed | Time between frames. Milliseconds for FLC. FLI has a uint16 in units of 1/70 s, followed by 2 bytes that should be zero. |
| 20 | uint16 | | Zero |
| 22 | uint32 | created | FLC: creation time in seconds since 1970 |
| 26 | uint32 | creator | FLC: serial number of the Animator Pro copy, or an ID of the program |
| 30 | uint32 | updated | FLC: time of the last change in seconds since 1970 |
| 34 | uint32 | updater | FLC: like creator, for the last change |
| 38 | uint16 | aspectDx | FLC: a rectangle of aspectDx by aspectDy pixels is square on screen. If either value is zero, Animator Pro uses 1:1. |
| 40 | uint16 | aspectDy | FLC: see aspectDx |
| 42 | 38 bytes | | Zero, or EGI fields |
| 80 | uint32 | frame1Offset | FLC: file offset of the first frame |
| 84 | uint32 | frame2Offset | FLC: file offset of the second frame |
| 88 | 40 bytes | | Zero |

The original Animator writes zeros from offset 18 on in FLI files, but 3D Studio MAX fills in the FLC fields
there too. The first frame of a FLI file starts at offset 128.

File types:

| Type | Files |
| --- | --- |
| 0xAF11 | FLI, from Autodesk Animator |
| 0xAF12 | FLC, from Animator Pro. Also Tempra FLX and Autodesk FLX files, which have 15-bit color. |
| 0xAF44 | Color depths other than 8 bits, from DTA and EGI 3 |
| 0xAF30 | EGI: Huffman or BWT compression |
| 0xAF31 | EGI: frame shift compression |

EGI scrambles the type of password-protected files. This library reads only 0xAF11 and 0xAF12 files
with a depth of 8 or 0.

Known creator values other than serial numbers:

| Value | Program |
| --- | --- |
| 0 | Unknown |
| 0x45474900 | EGI |
| 0x464C4942 | FlicLib |
| 0x42494C46 | FlicLib 2 |
| 0x41544542 | "BETA" in ASCII. CompuPhase lists Micrografx Simply 3D, but some of these files are from 1991 to 1993 and have an Animator Pro prefix, so a beta of Animator Pro is more likely. |
| 0x30314C46 | 3D Studio MAX |
| 0x2B1E1068 | Tempra Pro |

## Chunks

Every chunk starts with the same header:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 0 | uint32 | size | Size of the chunk including this header and its subchunks |
| 4 | uint16 | type | |

Skip chunks of unknown types by their size. The next chunk starts exactly `size` bytes after the start
of this one. Writers should pad chunks to an even size and count the padding in the size, but some store
an odd size without a padding byte, so don't round it up when reading.

Top-level chunks:

| Type | Name | Contents |
| --- | --- | --- |
| 0xF100 | Prefix | [Prefix chunk](#prefix-chunk) |
| 0xF1FA | Frame | [Frame chunk](#frame-chunk) |
| 0xF1E0, 0xF1FB, 0xF1FC | | [EGI extensions](#egi) |
| 0xF5FA | | Used in place of 0xF1FA by some files from 3D Studio MAX |
| 0xAAAA | | Audio in [game files](#games) |

Chunks inside a frame:

| Type | Name | Animator name | Contents | Decoded by this library |
| --- | --- | --- | --- | --- |
| 3 | CelData | | [Cel data](#cel-data), in EGI frames | |
| 4 | Color256 | FLI_COLOR256 | [Palette](#color256-and-color64) with 8-bit components | Yes |
| 7 | DeltaFLC | FLI_SS2 | [Changes to the image](#deltaflc), word oriented | Yes |
| 11 | Color64 | FLI_COLOR | [Palette](#color256-and-color64) with 6-bit components | Yes |
| 12 | DeltaFLI | FLI_LC | [Changes to the image](#deltafli), byte oriented | Yes |
| 13 | Black | FLI_COLOR_0 | [Black image](#black) | Yes |
| 15 | ByteRun | FLI_BRUN | [Full image](#byterun), run-length encoded | Yes |
| 16 | FLICopy | FLI_COPY | [Full image](#flicopy), uncompressed | Yes |
| 18 | PostageStamp | FLI_PSTAMP | [Thumbnail](#postage-stamp) of the first frame | Yes |
| 25–27 | | | [DTA images](#dta) | |
| 31–43 | | | [EGI extensions](#egi) | |

The Animator Pro headers also name types 0 (COL), 1 (WRUN), 2 (WSKIP), 3 (WSKIP2), 5 (WSKIPRUN),
6 (BSKIP), 8 (BSC), 9 (SBSC), 10 (SBSRSC), 14 (ICOLORS), and 17 (SOLID). Its decoder doesn't handle them,
so they shouldn't occur in files.

These type numbers mean something else inside a [prefix chunk](#prefix-chunk), and something else again
inside a settings chunk in a prefix.

## Frame chunk

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 0 | uint32 | size | |
| 4 | uint16 | type | 0xF1FA |
| 6 | uint16 | subchunks | Number of subchunks |
| 8 | uint16 | delay | Zero in Animator files. Pro Motion stores a delay in milliseconds here that replaces the header speed for this frame. |
| 10 | uint16 | | Zero |
| 12 | uint16 | width | Zero, or in EGI 4 the width of an overlay frame |
| 14 | uint16 | height | Zero, or in EGI 4 the height of an overlay frame |

The subchunks follow at offset 16. Apply them in order to the image and palette of the frame before. A
frame without subchunks is valid and repeats the frame before. Animator leaves out palette and image
chunks that change nothing, and writes the palette before the image. A palette change also changes the
color of pixels that the frame doesn't draw.

The delay isn't reliable. Some files hold the low 16 bits of the file offset of the next frame there, so
this library ignores it.

## Color256 and Color64

| Offset | Type | Field |
| --- | --- | --- |
| 6 | uint16 | Number of packets |
| 8 | | Packets |

Each packet is:

1. uint8: number of palette entries to skip, counted from the end of the packet before
2. uint8: number of entries to change, where 0 means 256
3. 3 bytes per entry: red, green, blue

For example, the data `2 0 2 1 r g b 4 3 r g b r g b r g b` changes entries 2, 7, 8, and 9:

- `2 0`: the number of packets, 2
- `2 1 r g b`: skip entries 0 and 1, change entry 2
- `4 3 r g b r g b r g b`: skip entries 3 to 6, change entries 7 to 9

Components are 0 to 255 in Color256 and 0 to 63 in Color64. Animator Pro multiplies the 6-bit values by 4,
so white becomes 252. This library scales them so that 63 becomes 255.

FLC files usually have Color256 and FLI files Color64, but a reader should accept both in either.

## ByteRun

A full image, encoded one line at a time from the top. Each line is:

1. uint8: number of packets. Ignore it and decode until the line is full, because a wide line can have
   more than 255 packets. Animator Pro then stores the low 8 bits of the number.
2. Packets

Each packet starts with an int8 count:

- Positive: repeat the byte that follows `count` times.
- Negative: copy the `-count` bytes that follow.

A run doesn't continue on the next line. Animator limits a packet to 127 pixels.

## DeltaFLI

The lines that changed since the frame before.

| Offset | Type | Field |
| --- | --- | --- |
| 6 | uint16 | First line that changed |
| 8 | uint16 | Number of lines in the chunk |
| 10 | | Lines |

Each line starts with a uint8 number of packets, which is zero for a line without changes. Unlike in
ByteRun, this number matters, since the packets don't have to cover the line. Each packet is:

1. uint8: number of pixels to skip
2. int8: count. **The sign has the opposite meaning of ByteRun.**
   - Positive: copy the `count` bytes that follow.
   - Negative: repeat the byte that follows `-count` times.
   - Zero: nothing follows. Some writers use this to skip more than 255 pixels.

To skip more than 255 pixels, Animator skips 255 and copies one unchanged pixel, then continues with
the next packet.

## DeltaFLC

The changes since the frame before, in 2-byte words.

| Offset | Type | Field |
| --- | --- | --- |
| 6 | uint16 | Number of lines in the chunk, not counting skipped lines |
| 8 | | Lines, starting at the top of the image |

Each line starts with one or more uint16 opcodes. The top two bits give the kind:

| Bits | Meaning |
| --- | --- |
| 11 | Skip lines. The opcode is an int16 holding the negative number of lines. More opcodes follow. |
| 10 | Set the last pixel of the line to the low byte. Used for images with an odd width. More opcodes follow. |
| 01 | Undefined |
| 00 | Number of packets. This is the last opcode, and the packets follow it. Zero is valid, for example if only the last pixel changed. |

A skip has to come before a last pixel opcode, since that applies to the current line.

Each packet is:

1. uint8: number of pixels to skip. This counts pixels, not words. Animator Pro always writes an even
   number.
2. int8: count
   - Positive: copy the `count` words that follow.
   - Negative: repeat the word that follows `-count` times.
   - Zero: nothing follows.

Animator Pro skips at most 254 pixels in a packet. For longer skips it copies one unchanged word and
continues with the next packet.

A chunk can consist of one line that skips the whole height and has no packets. Some programs write
this for a frame that is the same as the one before.

A line count of zero is valid, though CompuPhase reports that Autodesk's AAPLAY crashes on it.

## Black

Sets every pixel to index 0. The chunk is only a header. Animator uses it for the first frame of a new
empty animation.

## FLICopy

The pixels of a full image, `width * height` bytes, row by row from the top. Animator uses it when
compression doesn't save enough: Animator Pro when a ByteRun image would be at least as large, or a delta
more than about 15/16 the size of the raw image, and the original Animator when either would be 60000
bytes or more.

Animator and Animator Pro store a size that is too small in this chunk. It should be
`width * height + 6`, but their code adds the size of a pointer instead of the size of the chunk header,
which gives `width * height + 4`, rounded up to an even number. The pixels are all there, and the size of the
frame is right. The chunk is always the last one in its frame, so a reader can take the missing bytes from
the rest of the frame.

One of the real files checked has this in its ring frame. FFmpeg skips such a chunk.

FFmpeg expects each row to be padded to a multiple of 4 bytes. Animator Pro doesn't pad rows.

## Postage stamp

A thumbnail of the first frame, stored as the first subchunk of that frame.

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 0 | uint32 | size | |
| 4 | uint16 | type | 18 |
| 6 | uint16 | height | The height comes before the width |
| 8 | uint16 | width | |
| 10 | uint16 | xlate | 1: the pixels use the color cube below. 0: they aren't translated. |
| 12 | | | One embedded chunk with its own header |

Animator Pro scales the frame to fit in 100x63 and keeps the aspect ratio, so a 640x480 frame gets an
84x63 stamp. The cube has 6 levels of each component, which makes 216 colors. An RGB value with
components from 0 to 255 maps to this index, using integer division:

```
((6*red)/256)*36 + ((6*green)/256)*6 + (6*blue)/256
```

Animator Pro shows level `n` as `256*n/6`, so the levels are 0, 42, 85, 128, 170, and 213.

The embedded chunk has one of these types:

| Type | Contents |
| --- | --- |
| 15 | Image encoded as ByteRun, with the size of the stamp |
| 16 | Uncompressed image. Its size is right, unlike in a frame. |
| 18 | 256-byte table that maps each palette index of the first frame to an index in the cube |

Animator Pro writes the table if the stamp would have more than two thirds of the pixels of the frame. To
show such a stamp, scale down the first frame and map its pixels through the table.

## Prefix chunk

Data for Animator Pro that isn't needed to play the file. It comes right after the file header. The
subchunks directly follow the 6-byte chunk header and run to the end of the chunk. There is no count of
them.

Every subchunk starts with a header that has a version:

| Offset | Type | Field |
| --- | --- | --- |
| 0 | uint32 | size |
| 4 | uint16 | type |
| 6 | uint16 | version |

| Type | Name | Contents |
| --- | --- | --- |
| 0 | FP_FREE | Unused space |
| 1 | FP_FLIPATH | [Path](#path) of another file, in cel files |
| 2 | FP_VSETTINGS | [Settings](#settings) of Animator Pro when it saved the file |
| 3 | FP_CELDATA | [Cel data](#cel-data) |
| 4 | FP_DIRECTORY | "Cleve's directory chunk" in some versions of the header. The contents aren't known. |

This library returns the prefix chunk as raw data.

A cel is an image or animation that the user places on top of another. A cel file is an FLC with cel data
in its prefix. A temporary cel file can have no frames and a path chunk after the cel data, which names
the file that has the frames. The prefix size in those temporary files leaves out the 6 bytes of the
prefix header.

Other formats use the `.cel` extension too. The original Animator's cels start with 0x9119 and hold a single
picture, not a FLIC.

### Settings

Version 0. The contents are more subchunks with the same 8-byte header:

| Type | Version | Size | Contents |
| --- | --- | --- | --- |
| 1 | 0 | | Default size, speed, and frame count of new files. Not written to a prefix. |
| 2 | 0 | 1772 | File paths |
| 3 | 10 | 866 or 868 | General settings, such as the current tool. Not documented here. |
| 4 | | | Palette. Not written to a prefix. |
| 5 | 0 | 126 | 6 RGB menu colors of 3 bytes each, then the strengths of 100 inks as bytes |

The versions and sizes of types 2, 3, and 5 are those in real files. The same structure with a type of
0x9701 is an Animator Pro settings file, which can have all of the types.

The path subchunk has 18 records of 98 bytes:

| Offset | Type | Contents |
| --- | --- | --- |
| 0 | int16 | Scroll position in the file selector |
| 2 | 80 bytes | Path, ending in a zero byte |
| 82 | 16 bytes | Wildcard, such as `*.FLC`, ending in a zero byte |

The records are, in order: animation, cel, picture, Poco script, font, text, mask, join, join mask, palette,
tween, polygon, optics, optics path, settings, macro, Poco library, and snapshot. The paths can reveal
directory names from the computer that made the file.

### Cel data

Version 0, 66 bytes:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 8 | [2]int16 | center | Position of the center of the cel, x and y |
| 12 | [2]int16 | stretch | Amount added to the width and height. If it's -width or less, the cel is flipped and its width is the amount below -width. For example, -330 on a cel 320 pixels wide gives a flipped cel 10 pixels wide. |
| 16 | [3]int16 | rotation | Rotation about x, y, and z, where 5760 is 360 degrees |
| 22 | int16 | curFrame | Current frame |
| 24 | uint32 | nextFrameOffset | File offset of the frame after the current one |
| 28 | int16 | tcolor | Transparent color |
| 30 | 36 bytes | | Padding |

CompuPhase gives another layout, which EGI uses inside frames. It is 64 bytes and has no version, so the
fields up to the current frame are 2 bytes earlier:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 6 | [2]int16 | center | Origin of the frame from its top left. EGI uses only this and the overlays. |
| 10 | [2]uint16 | stretch | |
| 14 | [3]uint16 | rotation | |
| 20 | uint16 | curFrame | |
| 22 | 2 bytes | | Zero |
| 24 | uint16 | tcolor | |
| 26 | [16]uint16 | overlays | EGI 4: labels of the overlays for this frame, or zero |
| 58 | 6 bytes | | Zero |

### Path

Version 0:

| Offset | Type | Contents |
| --- | --- | --- |
| 8 | [4]uint32 | The created, creator, updated, and updater fields of the file it names, to detect changes |
| 24 | | Path, ending in a zero byte. The chunk ends there. |

## DTA

DTA (Dave's Targa Animator) by Dave K. Mason makes files with 1, 15, 16, or 24 bits per pixel, usually
named `.flh` or `.flt`, with the type 0xAF44. EGI supports the 16-bit ones. These image chunks work on
whole pixels:

| Type | Name | Like | Difference |
| --- | --- | --- | --- |
| 25 | DTAByteRun | ByteRun | Counts and data are in pixels |
| 26 | DTACopy | FLICopy | Pixels have 2 or 3 bytes |
| 27 | DTADelta | DeltaFLC | Skips, counts, and data are in pixels. A negative opcode always skips lines, so there is no last pixel opcode. |

Pixel formats, with the most significant bit first:

| Depth | Format |
| --- | --- |
| 1 | 8 pixels per byte, the leftmost in the highest bit, where 0 is black and 1 is white |
| 15 | uint16, `0rrrrrgg gggbbbbb` |
| 16 | uint16, `rrrrrggg gggbbbbb` |
| 24 | 3 bytes: blue, green, red |

The 1-bit format is known only from FFmpeg. It reads ByteRun and DeltaFLI chunks in these files, with
counts and skips in bytes, and each row starts on a new byte.

FFmpeg expects an extra pixel of padding in each row of a 15-bit or 16-bit DTACopy image with an odd width.

FLX files from Tempra Pro and from Autodesk 3D Studio also have 15-bit pixels, but they use the type 0xAF12
and the 8-bit chunk types. Their header says the depth is 16. The skip in DeltaFLC packets counts
bytes in Tempra files and pixels in Autodesk files.

## EGI

EGI by CompuPhase adds segments, masks, sound, and more. This section is a summary of the
[CompuPhase description](https://www.compuphase.com/flic.htm), which has the details.

### EGI header fields

These are valid only if the creator is 0x45474900:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 42 | uint16 | extFlags | See below |
| 44 | uint16 | keyFrames | Number of frames between key images |
| 46 | uint16 | totalFrames | Frames in all segments, including ring frames |
| 48 | uint32 | reqMemory | Largest uncompressed chunk size |
| 52 | uint16 | maxRegions | Most rectangles in a region chunk |
| 54 | uint16 | transpNum | Number of transparency levels |

Bits of extFlags:

| Bit | Meaning |
| --- | --- |
| 0 | Has segments |
| 1 | Has key images at regular intervals |
| 2 | All frames have an identity palette |
| 3 | Huffman compression |
| 4 | BWT and Huffman compression |
| 5 | Has bitmap masks |
| 6 | Has multilevel masks |
| 7 | Has regions |
| 8 | Password protected |
| 9 | Has sound |
| 10 | Has a script |
| 11 | Has region masks |
| 12 | Has overlays |
| 13 | Frame shift compression |

With segments, the frame count and frame offsets in the header are those of the first segment.

### EGI chunks

Top-level chunks. Offsets include the 6-byte chunk header.

| Type | Name | Contents |
| --- | --- | --- |
| 0xF1E0 | Script | Compiled script in the Small (Pawn) language |
| 0xF1FB | SegmentTable | uint16 number of segments, then the segment chunks and optionally LabelEx chunks that name them. Comes before the first frame and replaces the frame count and offsets in the header. |
| 0xF1FC | HuffmanTable | uint16 maximum code length, uint16 number of codes, 6 zero bytes, then for each code: uint16 code, uint8 length, uint8 value |

Chunks inside frames, segment tables, and prefixes:

| Type | Name | Contents |
| --- | --- | --- |
| 31 | Label | uint16 label, 2 zero bytes |
| 32 | BitmapMask | Mask with 1 bit per pixel, where 1 is transparent. See below. |
| 33 | MultilevelMask | Mask with 8 bits per pixel, from 0 for opaque to 255 for transparent. See below. |
| 34 | Segment | See below |
| 35 | KeyImage | Full image like ByteRun, or like DTAByteRun for 16-bit files. Its frame also has a delta image. Use one or the other. |
| 36 | KeyPalette | Like Color256, for a key image |
| 37 | Region | Area that changed: uint16 number of rectangles, then uint16 x, y, width, and height of each |
| 38 | Wave | Sound. See below. |
| 39 | UserString | ASCII text ending in a zero byte |
| 40 | RegionMask | Opaque area: uint16 x, y, width, and height of the bounding box, then the same for each rectangle. If a frame has none, the mask of the frame before applies. |
| 41 | LabelEx | uint16 label, 2 zero bytes, then the name, padded with a zero byte to an even size. A name that needs no padding has no zero byte at the end. |
| 42 | Shift | See below |
| 43 | PathMap | Square matrix with a row and column per segment. The uint16 at the column of the current segment and the row of the target segment is the next segment to play, or 0xFFFF if there is none. |

Bitmap and multilevel masks start with uint16 x, y, width, and height of the bounding box. Then
each line has a uint16 number of lines to keep from the mask before, and data encoded like ByteRun but
without the packet count.

Segment chunks are 32 bytes:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 6 | uint16 | label | |
| 8 | 2 bytes | | Zero |
| 10 | uint16 | contImage | The image that the first delta applies to, or 0xFFFF |
| 12 | uint16 | lastImage | ID of the last image of the segment |
| 14 | uint16 | flags | Bit 0: has a ring frame. Bit 1: starts with a full image. Bit 2: nextSegment is valid. Bit 3: keep the sound in sync. |
| 16 | uint16 | frames | Number of frames without the ring frame |
| 18 | uint32 | frame1Offset | |
| 22 | uint32 | frame2Offset | |
| 26 | uint16 | nextSegment | |
| 28 | uint16 | repeat | Number of times to play, or 0 for no limit |
| 30 | 2 bytes | | Zero |

If the last image shown is the contImage of a segment, a player can start the segment with its delta image.
Otherwise it has to use the key image.

Wave chunks have samples after this header. Stereo samples are interleaved, left first.

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 6 | uint16 | flags | Bit 0: 16-bit samples. Bit 1: signed. Bit 2: stereo. Bit 3: first block. Bit 4: last block. |
| 8 | uint16 | frequency | Samples per second |
| 10 | uint32 | overlap | Bytes at the start to ignore if the block before was played |
| 14 | 6 bytes | | Zero |

Shift chunks say how far to shift the lines of the current image before applying the next delta:

| Offset | Type | Field | Meaning |
| --- | --- | --- | --- |
| 6 | uint8 | id | 0 for the image, 2 for the multilevel mask |
| 7 | uint8 | flags | Zero |
| 8 | uint16 | prioritySize | Size of the third list |
| 10 | | | Three lists, each encoded like ByteRun: an int8 vertical shift per line, an int8 horizontal shift per line, and the order to apply them in |

## Games

FFmpeg handles two variants used by games. This library doesn't.

- *Magic Carpet* files have a 12-byte header, which ends after the height, and the first chunk starts at
  offset 12. Their Color256 chunks have 6-bit components. FFmpeg plays them at 5/70 s per frame.
- *X-COM: Terror from the Deep* files have audio chunks with the type 0xAAAA between frames, starting
  before the first one. The audio is 8-bit mono at 22050 Hz. The chunk size counts only the audio data, so it
  leaves out the 6-byte chunk header and the 10 unused bytes that follow it. The speed in the file header is
  wrong. Each frame lasts as long as one audio chunk.

## Problems in real files

- The depth is zero. Treat it as 8.
- The width and height are zero. FFmpeg knows one such file, which is 640x480.
- The speed is zero. FFmpeg uses 5 units instead, which is 5/70 s for FLI and 5 ms for FLC.
- The frame offsets are zero or wrong. Reading the chunks in order avoids them. In some files the file size and
  frame2Offset are too large by the same amount, because the palette of the first frame was cut down without
  updating them.
- The size or frame count in the header is wrong. `phasers.fli` is 4 bytes longer than its size and has far
  fewer frames than it says.
- Chunks have an odd size without padding. `alex.flc` has a 235-byte Color256 chunk.
- Reserved fields and the frame delay hold random data.
- FLI files have DeltaFLC chunks.
- A frame is larger than its subchunks together, or a subchunk has a wrong size. This includes
  [FLICopy](#flicopy) chunks from Animator.
- There is no ring frame, or an extra last frame that isn't one. This library drops the extra frame only if
  it matches the first one.

## Differences from other descriptions

- The prefix chunk has no subchunk count and no reserved bytes after its header, unlike what CompuPhase
  says.
- The prefix of an ordinary FLC has Animator Pro settings. Only cel files have cel data.
- The created and updated times are seconds since 1970, not MS-DOS dates. The code uses the C `time`
  function, and real files give dates from 1991 to 1997 that way. As MS-DOS dates, many have a month of 0 or an
  hour above 23. Some 3D Studio files hold values that are neither, such as 0x000807C8, where 0x07C8 is 1992.
- Lines in a DeltaFLI chunk start with one byte, the number of packets. The original Autodesk
  document also has a starting position, which doesn't exist.
- The number of packets on a ByteRun line isn't set to zero when it's over 255. Animator Pro stores its low
  8 bits.
- Steve Hollasch's page describes a first frame of type 0x00A1. From its
  description, that is the prefix chunk, 0xF100.

## Animator sources

From the [Animator Pro repository](https://github.com/AnimatorPro/Animator-Pro/tree/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb):

| Topic | Files |
| --- | --- |
| Header, chunk types, postage stamp, prefix types | [FLI.H][fli], [vmagics.h][vmagics], [fli.h (original Animator)][vfli] |
| Reading the header | [READHEAD.C][readhead] |
| Decoding frames | [UNCOMP.C][uncomp], [unccomp.asm][unccomp] (palette), [drvunss2.asm][unss2] (DeltaFLC) |
| Encoding frames | [FLICOMP.C][flicomp], [FCCOMP.C][fccomp] (palette), [BRUNLINE.C][brunline] (ByteRun), [COMPLCC.C][complcc] (DeltaFLI), [COMPSS2.C][compss2] (DeltaFLC) |
| Encoding frames in the original Animator | [writefli.c][writefli], [lccomp.c][lccomp] |
| Ring frame and frame offsets | [WRITEREC.C][writerec] |
| Timestamps | [FLUSHHDR.C][flushhdr] |
| Postage stamp | [FLIPSTAM.C][flipstam], [pstamp.c][pstamp] |
| Cel data and path | [flicel.h][flicel], [FLICELIO.C][flicelio], [FLIPATH.H][flipath] |
| Settings | [VSETFILE.H][vsetfile], [VSETTING.C][vsetting], [filepath.h][filepath] |

[fli]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/INC/FLI.H
[vmagics]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/inc/vmagics.h
[vfli]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/V/fli.h
[readhead]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/READHEAD.C
[uncomp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/UNCOMP.C
[unccomp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/flic386p/libsrc/fli/unccomp.asm
[unss2]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/drivekit/drvcomn/drvunss2.asm
[flicomp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/FLICOMP.C
[fccomp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/FCCOMP.C
[brunline]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/BRUNLINE.C
[complcc]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/COMPLCC.C
[compss2]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/COMPSS2.C
[writefli]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/V/writefli.c
[lccomp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/COMMON/lccomp.c
[writerec]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/WRITEREC.C
[flushhdr]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/FLUSHHDR.C
[flipstam]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLI/FLIPSTAM.C
[pstamp]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/poco/poekit/pstamp/pstamp.c
[flicel]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/inc/flicel.h
[flicelio]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLICELIO.C
[flipath]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/INC/FLIPATH.H
[vsetfile]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/INC/VSETFILE.H
[vsetting]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/VSETTING.C
[filepath]: https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/inc/filepath.h
