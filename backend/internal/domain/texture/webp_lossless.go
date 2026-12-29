// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package texture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"
)

const (
	vp8lSignature  = 0x2F
	vp8lMaxDim     = 16384
	vp8lGreenAlpha = 256 + 24 // 256 literals + 24 length codes (no color cache)
)

// EncodeLosslessWebP encodes any image.Image into a valid RIFF/VP8L lossless WebP byte stream
// in pure Go (zero external CLI or CGO dependencies). Decodable by golang.org/x/image/webp
// and all standard WebP decoders with exact pixel-for-pixel RGBA fidelity.
func EncodeLosslessWebP(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("cannot encode nil image to WebP")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > vp8lMaxDim || h > vp8lMaxDim {
		return nil, fmt.Errorf("invalid image dimensions %dx%d for VP8L WebP", w, h)
	}

	nrgba := toNRGBA(img)
	gConst, gVal := channelConstant(nrgba, 1)
	rConst, rVal := channelConstant(nrgba, 0)
	bConst, bVal := channelConstant(nrgba, 2)
	aConst, aVal := channelConstant(nrgba, 3)

	var bw lsbBitWriter
	// VP8L header: signature (8), width-1 (14), height-1 (14), alpha_is_used (1), version (3).
	bw.writeBits(vp8lSignature, 8)
	bw.writeBits(uint32(w-1), 14)
	bw.writeBits(uint32(h-1), 14)
	bw.writeBits(1, 1) // alpha_is_used = true
	bw.writeBits(0, 3) // version = 0

	bw.writeBits(0, 1) // no transforms
	bw.writeBits(0, 1) // no color cache
	bw.writeBits(0, 1) // single meta prefix code group

	// Emit the 5 Huffman prefix codes: Green(280), Red(256), Blue(256), Alpha(256), Distance(40).
	writeChannelPrefixCode(&bw, vp8lGreenAlpha, gConst, gVal)
	writeChannelPrefixCode(&bw, 256, rConst, rVal)
	writeChannelPrefixCode(&bw, 256, bConst, bVal)
	writeChannelPrefixCode(&bw, 256, aConst, aVal)
	writeSimpleOneSymbol(&bw, 0) // unused distance alphabet

	// Emit pixel data in VP8L order: Green, Red, Blue, Alpha.
	for y := range h {
		rowOff := y * nrgba.Stride
		for x := range w {
			off := rowOff + x*4
			if !gConst {
				bw.writeBits(uint32(bitReverse8(nrgba.Pix[off+1])), 8)
			}
			if !rConst {
				bw.writeBits(uint32(bitReverse8(nrgba.Pix[off])), 8)
			}
			if !bConst {
				bw.writeBits(uint32(bitReverse8(nrgba.Pix[off+2])), 8)
			}
			if !aConst {
				bw.writeBits(uint32(bitReverse8(nrgba.Pix[off+3])), 8)
			}
		}
	}
	vp8lPayload := bw.bytes()
	if len(vp8lPayload) > math.MaxUint32-16 {
		return nil, fmt.Errorf("VP8L payload exceeds RIFF uint32 size limit")
	}
	payloadLen := uint32(len(vp8lPayload)) // #nosec G115 -- non-negative slice len bounded <= MaxUint32-16 above

	// Wrap VP8L payload in RIFF/WEBP container.
	pad := payloadLen & 1
	riffSize := uint32(4+8) + payloadLen + pad
	var out bytes.Buffer
	out.Grow(int(riffSize) + 8)
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, riffSize)
	out.WriteString("WEBP")
	out.WriteString("VP8L")
	_ = binary.Write(&out, binary.LittleEndian, payloadLen)
	out.Write(vp8lPayload)
	if pad == 1 {
		out.WriteByte(0)
	}
	return out.Bytes(), nil
}

func writeChannelPrefixCode(bw *lsbBitWriter, alphabetSize int, isConst bool, constVal uint8) {
	if isConst {
		writeSimpleOneSymbol(bw, constVal)
		return
	}
	// Normal prefix code: assign 8-bit uniform canonical codes to symbols 0..255, 0 length to >=256.
	bw.writeBits(0, 1) // is_simple = false
	// Code-length code order per VP8L spec: [17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, ...]
	// Emit 12 entries (num_code_lengths = 4 + 8 = 12): sym 0 (idx 2) -> len 1 (code 0), sym 8 (idx 11) -> len 1 (code 1).
	bw.writeBits(8, 4)
	for i := range 12 {
		if i == 2 || i == 11 { // index 2 is symbol 0; index 11 is symbol 8
			bw.writeBits(1, 3)
		} else {
			bw.writeBits(0, 3)
		}
	}
	bw.writeBits(0, 1) // use_max_symbol = false
	for sym := range alphabetSize {
		if sym < 256 {
			bw.writeBits(1, 1) // code for symbol 8 (length = 8 bits)
		} else {
			bw.writeBits(0, 1) // code for symbol 0 (unused)
		}
	}
}

func writeSimpleOneSymbol(bw *lsbBitWriter, sym uint8) {
	bw.writeBits(1, 1) // is_simple = true
	bw.writeBits(0, 1) // num_symbols - 1 = 0 (1 symbol)
	if sym <= 1 {
		bw.writeBits(0, 1) // is_first_8bits = false
		bw.writeBits(uint32(sym), 1)
		return
	}
	bw.writeBits(1, 1) // is_first_8bits = true
	bw.writeBits(uint32(sym), 8)
}

func channelConstant(img *image.NRGBA, chOffset int) (bool, uint8) {
	if len(img.Pix) < 4 {
		return true, 0
	}
	first := img.Pix[chOffset]
	b := img.Bounds()
	for y := range b.Dy() {
		row := y * img.Stride
		for x := range b.Dx() {
			if img.Pix[row+x*4+chOffset] != first {
				return false, 0
			}
		}
	}
	return true, first
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			off := y*out.Stride + x*4
			out.Pix[off] = c.R
			out.Pix[off+1] = c.G
			out.Pix[off+2] = c.B
			out.Pix[off+3] = c.A
		}
	}
	return out
}

func bitReverse8(b uint8) uint8 {
	b = (b&0xF0)>>4 | (b&0x0F)<<4
	b = (b&0xCC)>>2 | (b&0x33)<<2
	b = (b&0xAA)>>1 | (b&0x55)<<1
	return b
}

type lsbBitWriter struct {
	buf   []byte
	acc   uint64
	nbits uint
}

func (w *lsbBitWriter) writeBits(val uint32, n uint) {
	w.acc |= uint64(val) << w.nbits
	w.nbits += n
	for w.nbits >= 8 {
		w.buf = append(w.buf, byte(w.acc&0xFF))
		w.acc >>= 8
		w.nbits -= 8
	}
}

func (w *lsbBitWriter) bytes() []byte {
	if w.nbits > 0 {
		w.buf = append(w.buf, byte(w.acc&0xFF))
		w.acc = 0
		w.nbits = 0
	}
	return w.buf
}
