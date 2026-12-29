// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/GeWuYou/GForge/internal/domain"
)

func finalizeBuffer(
	samples []float64,
	sampleRate int,
	category string,
	loop bool,
	highpassHz, lowpassHz, peakCeilingDB float64,
	targetRMSOverride *float64,
) []float64 {
	if len(samples) == 0 {
		return []float64{0.0}
	}
	x := make([]float64, len(samples))
	copy(x, samples)

	if highpassHz > 0 {
		x = biquadProcess(x, sampleRate, FilterHighpass, highpassHz, 0.707)
	}
	if lowpassHz > 0 {
		x = biquadProcess(x, sampleRate, FilterLowpass, lowpassHz, 0.707)
	}
	removeDC(x)
	x = shapeBufferEdges(x, sampleRate, loop)

	measureRMS := measureClipRMS(x, sampleRate, loop)
	targetDB := -24.0
	if band, ok := CategoryRMSDB[category]; ok {
		targetDB = band.TargetDB
	}
	if targetRMSOverride != nil {
		targetDB = *targetRMSOverride
	}

	targetLinear := math.Pow(10.0, targetDB/20.0)
	ceilingLinear := math.Pow(10.0, peakCeilingDB/20.0)
	peak := maxAbs(x)
	if peak == 0 {
		peak = 1e-9
	}
	scale := min(targetLinear/measureRMS, ceilingLinear/peak)
	tanhNorm := math.Tanh(1.05)
	for i, v := range x {
		x[i] = math.Tanh((v*scale)*1.05) / tanhNorm
	}

	postPeak := maxAbs(x)
	if postPeak > ceilingLinear && postPeak > 0 {
		ratio := ceilingLinear / postPeak
		for i := range x {
			x[i] *= ratio
		}
	}
	return x
}

func shapeBufferEdges(x []float64, sampleRate int, loop bool) []float64 {
	if loop && len(x) > 64 {
		xfade := min(len(x)/6, max(32, int(float64(sampleRate)*0.12)))
		outLen := len(x) - xfade
		if outLen >= 64 {
			wrapped := make([]float64, outLen)
			copy(wrapped, x[:outLen])
			for i := range xfade {
				u := float64(i) / float64(xfade)
				fadeIn := math.Sin(u * math.Pi * 0.5)
				fadeOut := math.Cos(u * math.Pi * 0.5)
				wrapped[i] = wrapped[i]*fadeIn + x[outLen+i]*fadeOut
			}
			return wrapped
		}
		return x
	}

	fadeIn := min(len(x)/8, max(8, int(float64(sampleRate)*0.002)))
	fadeOut := min(len(x)/3, max(16, int(float64(sampleRate)*0.015)))
	for i := range fadeIn {
		x[i] *= float64(i) / float64(fadeIn)
	}
	for i := range fadeOut {
		u := float64(i) / float64(fadeOut)
		s := math.Sin(u * math.Pi * 0.5)
		x[len(x)-1-i] *= s * s
	}
	return x
}

func measureClipRMS(x []float64, sampleRate int, loop bool) float64 {
	n := len(x)
	if n == 0 {
		return math.Sqrt(1e-12)
	}
	if loop {
		var sumSq float64
		for _, v := range x {
			sumSq += v * v
		}
		return math.Sqrt(max(1e-12, sumSq/float64(n)))
	}
	win := min(n, max(1, int(float64(sampleRate)*0.06)))
	sq := make([]float64, n)
	for i, v := range x {
		sq[i] = v * v
	}
	var windowSum float64
	for i := range win {
		windowSum += sq[i]
	}
	maxWindowSum := windowSum
	for i := win; i < n; i++ {
		windowSum += sq[i] - sq[i-win]
		if windowSum > maxWindowSum {
			maxWindowSum = windowSum
		}
	}
	return math.Sqrt(max(1e-12, maxWindowSum/float64(win)))
}

func removeDC(samples []float64) {
	if len(samples) == 0 {
		return
	}
	var sum float64
	for _, v := range samples {
		sum += v
	}
	mean := sum / float64(len(samples))
	for i := range samples {
		samples[i] -= mean
	}
}

func maxAbs(samples []float64) float64 {
	var best float64
	for _, v := range samples {
		av := math.Abs(v)
		if av > best {
			best = av
		}
	}
	return best
}

// EncodeWAV encodes normalized mono float64 samples in [-1, 1] into a 16-bit PCM mono WAV byte slice.
func EncodeWAV(samples []float64, sampleRate int) []byte {
	if sampleRate <= 0 {
		sampleRate = DefaultSampleRate
	}
	dataSize := len(samples) * 2
	buf := make([]byte, 44+dataSize)

	copy(buf[0:4], "RIFF")
	// #nosec G115 -- RIFF chunk size fits comfortably in uint32 for audio clip buffers.
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // Mono
	// #nosec G115 -- sampleRate is positive and validated.
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	// #nosec G115 -- byteRate = sampleRate * 2 fits in uint32.
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*2))
	binary.LittleEndian.PutUint16(buf[32:34], 2)  // BlockAlign
	binary.LittleEndian.PutUint16(buf[34:36], 16) // BitsPerSample
	copy(buf[36:40], "data")
	// #nosec G115 -- dataSize fits in uint32 for audio clip buffers.
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	offset := 44
	for _, v := range samples {
		scaled := int(math.Round(v * 32767.0))
		if scaled < -32767 {
			scaled = -32767
		} else if scaled > 32767 {
			scaled = 32767
		}
		// #nosec G115 -- scaled is clamped to [-32767, 32767].
		binary.LittleEndian.PutUint16(buf[offset:offset+2], uint16(int16(scaled)))
		offset += 2
	}
	return buf
}

// DecodeWAV decodes a 16-bit/24-bit PCM or 32-bit IEEE float WAV byte slice,
// downmixing multi-channel input to mono [-1, 1].
func DecodeWAV(raw []byte) (sampleRate, channels int, mono []float64, err error) {
	sr, ch, chSamples, err := DecodeWAVChannels(raw)
	if err != nil {
		return 0, 0, nil, err
	}
	return sr, ch, downmixChannelsToMono(chSamples), nil
}

type wavHeaderInfo struct {
	audioFormat   uint16
	channels      int
	sampleRate    int
	bitsPerSample uint16
	pcmData       []byte
}

func parseWAVChunks(raw []byte) (wavHeaderInfo, error) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return wavHeaderInfo{}, domain.InvalidInputError("invalid RIFF/WAVE header", nil)
	}
	var (
		info    wavHeaderInfo
		hasFmt  bool
		hasData bool
	)
	pos := 12
	for pos+8 <= len(raw) {
		chunkID := string(raw[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		dataStart := pos + 8
		dataEnd := dataStart + chunkSize
		if chunkSize < 0 || dataEnd > len(raw) {
			return wavHeaderInfo{}, domain.InvalidInputError(fmt.Sprintf("truncated WAV chunk %q", chunkID), nil)
		}
		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return wavHeaderInfo{}, domain.InvalidInputError("WAV fmt chunk too short", nil)
			}
			info.audioFormat = binary.LittleEndian.Uint16(raw[dataStart : dataStart+2])
			info.channels = int(binary.LittleEndian.Uint16(raw[dataStart+2 : dataStart+4]))
			info.sampleRate = int(binary.LittleEndian.Uint32(raw[dataStart+4 : dataStart+8]))
			info.bitsPerSample = binary.LittleEndian.Uint16(raw[dataStart+14 : dataStart+16])
			if info.audioFormat == 0xFFFE && chunkSize >= 40 {
				info.audioFormat = binary.LittleEndian.Uint16(raw[dataStart+24 : dataStart+26])
			}
			hasFmt = true
		case "data":
			info.pcmData = raw[dataStart:dataEnd]
			hasData = true
		}
		pos = dataEnd
		if chunkSize%2 == 1 && pos < len(raw) {
			pos++
		}
	}
	if !hasFmt || !hasData {
		return wavHeaderInfo{}, domain.InvalidInputError("WAV missing required fmt or data chunk", nil)
	}
	return info, nil
}

// DecodeWAVChannels decodes a 16-bit/24-bit PCM or 32-bit IEEE float WAV byte slice,
// preserving independent per-channel float64 slices in [-1, 1] for BS.1770-4 loudness & True Peak.
func DecodeWAVChannels(raw []byte) (sampleRate, channels int, chSamples [][]float64, err error) {
	info, err := parseWAVChunks(raw)
	if err != nil {
		return 0, 0, nil, err
	}
	if info.channels < 1 || info.sampleRate <= 0 {
		return 0, 0, nil, domain.InvalidInputError(fmt.Sprintf("invalid WAV parameters (channels=%d, sampleRate=%d)", info.channels, info.sampleRate), nil)
	}
	switch {
	case info.audioFormat == 1 && info.bitsPerSample == 16:
		return info.sampleRate, info.channels, decodePCM16Channels(info.pcmData, info.channels), nil
	case info.audioFormat == 1 && info.bitsPerSample == 24:
		return info.sampleRate, info.channels, decodePCM24Channels(info.pcmData, info.channels), nil
	case info.audioFormat == 3 && info.bitsPerSample == 32:
		return info.sampleRate, info.channels, decodeFloat32Channels(info.pcmData, info.channels), nil
	default:
		return 0, 0, nil, domain.InvalidInputError(
			fmt.Sprintf("unsupported WAV format=%d bitDepth=%d (expected 16/24-bit PCM or 32-bit float)", info.audioFormat, info.bitsPerSample),
			nil,
		)
	}
}

func decodePCM16Channels(pcmData []byte, channels int) [][]float64 {
	frameBytes := channels * 2
	numFrames := len(pcmData) / frameBytes
	out := allocChannelBuffers(channels, numFrames)
	for i := range numFrames {
		base := i * frameBytes
		for c := range channels {
			off := base + c*2
			// #nosec G115 -- two's complement int16 decode from little-endian PCM bytes.
			sample := int16(binary.LittleEndian.Uint16(pcmData[off : off+2]))
			out[c][i] = float64(sample) / 32768.0
		}
	}
	return out
}

func decodePCM24Channels(pcmData []byte, channels int) [][]float64 {
	frameBytes := channels * 3
	numFrames := len(pcmData) / frameBytes
	out := allocChannelBuffers(channels, numFrames)
	for i := range numFrames {
		base := i * frameBytes
		for c := range channels {
			off := base + c*3
			v := int32(pcmData[off]) | int32(pcmData[off+1])<<8 | int32(pcmData[off+2])<<16
			if v&0x800000 != 0 {
				v |= ^0xFFFFFF
			}
			out[c][i] = float64(v) / 8388608.0
		}
	}
	return out
}

func decodeFloat32Channels(pcmData []byte, channels int) [][]float64 {
	frameBytes := channels * 4
	numFrames := len(pcmData) / frameBytes
	out := allocChannelBuffers(channels, numFrames)
	for i := range numFrames {
		base := i * frameBytes
		for c := range channels {
			off := base + c*4
			bits := binary.LittleEndian.Uint32(pcmData[off : off+4])
			out[c][i] = float64(math.Float32frombits(bits))
		}
	}
	return out
}

func allocChannelBuffers(channels, numFrames int) [][]float64 {
	out := make([][]float64, channels)
	for c := range channels {
		out[c] = make([]float64, numFrames)
	}
	return out
}

func downmixChannelsToMono(chSamples [][]float64) []float64 {
	if len(chSamples) == 0 {
		return nil
	}
	if len(chSamples) == 1 {
		mono := make([]float64, len(chSamples[0]))
		copy(mono, chSamples[0])
		return mono
	}
	numFrames := len(chSamples[0])
	mono := make([]float64, numFrames)
	inv := 1.0 / float64(len(chSamples))
	for i := range numFrames {
		var sum float64
		for c := range chSamples {
			if i < len(chSamples[c]) {
				sum += chSamples[c][i]
			}
		}
		mono[i] = sum * inv
	}
	return mono
}

// ComputeWaveformPeaks downsamples samples into bins peak amplitudes in [0, 1] for Canvas2D rendering.
func ComputeWaveformPeaks(samples []float64, bins int) []float64 {
	if bins <= 0 {
		bins = DefaultWaveformBins
	}
	peaks := make([]float64, bins)
	n := len(samples)
	if n == 0 {
		return peaks
	}
	for b := range bins {
		start := b * n / bins
		end := max(start+1, (b+1)*n/bins)
		end = min(end, n)
		var peak float64
		for i := start; i < end; i++ {
			av := math.Abs(samples[i])
			if av > peak {
				peak = av
			}
		}
		peaks[b] = roundTo(min(1.0, peak), 4)
	}
	return peaks
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}
