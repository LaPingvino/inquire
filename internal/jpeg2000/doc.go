// Package jpeg2000 decodes JPEG 2000 images (ISO/IEC 15444-1): the JP2
// box container and the bare codestream, both wavelets (reversible 5/3,
// irreversible 9/7), both component transforms, tiles, precincts, quality
// layers, all five progression orders, subsampled components, regions of
// interest, and every code-block style. Packed packet headers (PPM/PPT)
// and enumerated colourspaces beyond sRGB, greyscale and sYCC are refused
// by name. Decoding is memory-budgeted ([DefaultMaxMemory]).
//
// The decoder is vendored from github.com/smartcard-go/jpeg2000 v0.1.0
// (MIT, see LICENSE and NOTICE in this directory), decode side only: the
// encoder and its tests were not taken, which is the only change besides
// this file. It is vendored rather than required because upstream's
// go.mod asks for a newer Go than InQuire's, and because a PDF reader
// should not grow a toolchain requirement for one image filter. The
// alternatives measured 2026-12-31: mrjoshuak/go-jpeg2000 (Apache-2.0,
// mature, but lossy pixels off by ~5/255 against OpenJPEG on a test
// page) and ajroetker/go-jpeg2000 (Apache-2.0, exact, but ~1 MB of
// wasm against this decoder's ~0.4 MB, with a SIMD dependency).
package jpeg2000
