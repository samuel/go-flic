# Format notes

Details about FLIC files that the public documentation leaves out or gets wrong. See the references in
[README.md](README.md) for the format itself.

## Postage stamp

A postage stamp is a reduced image of the first frame. Animator Pro prefers a size of 100x63, but
other sizes occur. It uses a fixed palette, an RGB cube with 6 levels of each component, which makes
216 colors. An RGB value with components from 0 to 255 maps to this index:

```
((6*red)/256)*36 + ((6*green)/256)*6 + (6*blue)/256
```

The chunk embeds another chunk, usually ByteRun or FLICopy. If the embedded chunk has type 18, the
same as the postage stamp itself, it holds a 256-byte table that maps each palette index of the first
frame to an index in the cube. To show such a stamp, decode the first frame and map its pixels
through the table.

## Prefix chunk

The library keeps the prefix chunk as raw data. The documentation seems to be wrong about its format.
Instead of a count of subchunks, the chunk header seems to be followed directly by a cel data chunk
and then the file path.

The cel data chunk appears to have this layout, 66 bytes in total. The size and type match real
files, but the rest doesn't match exactly.

| Field | Type | Meaning |
| --- | --- | --- |
| size | uint32 | |
| type | uint16 | 2 |
| version | uint16 | Seems to be always zero |
| cdatPosCenterXY | [2]int16 | Center of the cel |
| cdatPosStretchXY | [2]int16 | Amount added to the cel width and height. If it's <= -width, the cel is flipped and the width is the amount below -width. |
| cdatPosRotAngXYZ | [3]int16 | Rotation about x, y, and z, where 0 to 5760 is 0 to 360 degrees |
| curFrame | uint16 | Current frame in the cel file |
| nextFrameOffset | uint32 | Offset of the frame after the current one |
| tcolor | uint16 | Transparent color of the cel before translation |
| | | Padding |

Prefix subchunk types:

| Name | Value | Meaning |
| --- | --- | --- |
| FP_FREE | 0 | Unused space |
| FP_FLIPATH | 1 | FLI path, valid in a cel or flx file |
| FP_VSETTINGS | 2 | Settings |
| FP_CELDATA | 3 | Cel information |

Animator Pro sources:

- [FLICELIO.C](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/FLICELIO.C#L38),
  [FLICEL.H](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/INC/FLICEL.H#L62),
  and [vmagics.h](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/inc/vmagics.h#L40): cel data
- [fli.h](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/poco/poekit/flicplay/fli.h#L39): prefix subchunk types
- Settings:
  [VSETTING.C](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/VSETTING.C),
  [vsetfile.h](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PJ/inc/vsetfile.h#L24),
  [VSETFILE.H](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/Pristine-Pro/INC/VSETFILE.H#L21),
  [globals.c](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/V/globals.c#L10),
  [jimk.h (V)](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/V/jimk.h#L438),
  and [jimk.h (PLAY)](https://github.com/AnimatorPro/Animator-Pro/blob/6d0b68cd94bb5cfde2cdd05e9a7c8ee1e1cb3cbb/src/PLAY/jimk.h#L261)
