// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func encodeStereoPCM16WAV(left, right []float64, sampleRate int) []byte {
	n := min(len(left), len(right))
	dataSize := n * 4
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 2)
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	off := 44
	for i := range n {
		l := int16(math.Round(max(-1.0, min(1.0, left[i])) * 32767.0))
		r := int16(math.Round(max(-1.0, min(1.0, right[i])) * 32767.0))
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(l))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(r))
		off += 4
	}
	return buf
}

func TestWave2BS1770StereoPowerSumAndTruePeakGate(t *testing.T) {
	const sr = 48000
	n := sr
	tone := make([]float64, n)
	for i := range n {
		tone[i] = 0.25 * math.Sin(2*math.Pi*1000*float64(i)/float64(sr))
	}
	monoLUFS, _ := MeasureLoudnessBS1770(tone, sr)
	stereoLUFS, _ := MeasureLoudnessBS1770Channels([][]float64{tone, tone}, sr)
	diff := stereoLUFS - monoLUFS
	// BS.1770-4 sums per-channel K-weighted powers: identical L+R must be +3.01 dB louder than mono.
	if math.Abs(diff-3.01) > 0.1 {
		t.Fatalf("expected correlated stereo LUFS to be +3.01 dB over mono, got %.2f (mono=%.2f stereo=%.2f)", diff, monoLUFS, stereoLUFS)
	}

	// Single-channel clipping (left=0.98, right=0) must NOT be hidden by mono downmix.
	hot := make([]float64, sr/4)
	silent := make([]float64, sr/4)
	for i := range hot {
		hot[i] = 0.98 * math.Sin(2*math.Pi*1000*float64(i)/float64(sr))
	}
	wav := encodeStereoPCM16WAV(hot, silent, sr)
	m := AuditWAVBytes(wav, "stereo_clip.wav", "clip", CategoryImpact, false, nil, -1.0)
	if m.Passed || m.TruePeakDBTP <= -1.0 {
		t.Fatalf("expected single-channel stereo clipping to fail TruePeak gate, got passed=%v tp=%.2f issues=%v", m.Passed, m.TruePeakDBTP, m.Issues)
	}
}

func TestWave2DecodePCM24AndFloat32WAV(t *testing.T) {
	// 24-bit mono PCM WAV with 2 samples (+0.5, -0.5).
	buf24 := make([]byte, 44+6)
	copy(buf24[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf24[4:8], 42)
	copy(buf24[8:12], "WAVE")
	copy(buf24[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf24[16:20], 16)
	binary.LittleEndian.PutUint16(buf24[20:22], 1)
	binary.LittleEndian.PutUint16(buf24[22:24], 1)
	binary.LittleEndian.PutUint32(buf24[24:28], 48000)
	binary.LittleEndian.PutUint32(buf24[28:32], 48000*3)
	binary.LittleEndian.PutUint16(buf24[32:34], 3)
	binary.LittleEndian.PutUint16(buf24[34:36], 24)
	copy(buf24[36:40], "data")
	binary.LittleEndian.PutUint32(buf24[40:44], 6)
	// +4194304 = 0x400000 (+0.5); -4194304 = 0xC00000 (-0.5)
	buf24[44], buf24[45], buf24[46] = 0x00, 0x00, 0x40
	buf24[47], buf24[48], buf24[49] = 0x00, 0x00, 0xC0
	sr, ch, mono, err := DecodeWAV(buf24)
	if err != nil || sr != 48000 || ch != 1 || len(mono) != 2 || math.Abs(mono[0]-0.5) > 1e-4 || math.Abs(mono[1]+0.5) > 1e-4 {
		t.Fatalf("24-bit WAV decode mismatch: sr=%d ch=%d mono=%v err=%v", sr, ch, mono, err)
	}

	// 32-bit float mono WAV.
	buf32 := make([]byte, 44+8)
	copy(buf32[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf32[4:8], 44)
	copy(buf32[8:12], "WAVE")
	copy(buf32[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf32[16:20], 16)
	binary.LittleEndian.PutUint16(buf32[20:22], 3) // IEEE float
	binary.LittleEndian.PutUint16(buf32[22:24], 1)
	binary.LittleEndian.PutUint32(buf32[24:28], 44100)
	binary.LittleEndian.PutUint32(buf32[28:32], 44100*4)
	binary.LittleEndian.PutUint16(buf32[32:34], 4)
	binary.LittleEndian.PutUint16(buf32[34:36], 32)
	copy(buf32[36:40], "data")
	binary.LittleEndian.PutUint32(buf32[40:44], 8)
	binary.LittleEndian.PutUint32(buf32[44:48], math.Float32bits(0.75))
	binary.LittleEndian.PutUint32(buf32[48:52], math.Float32bits(-0.25))
	sr, ch, mono, err = DecodeWAV(buf32)
	if err != nil || sr != 44100 || ch != 1 || len(mono) != 2 || math.Abs(mono[0]-0.75) > 1e-4 || math.Abs(mono[1]+0.25) > 1e-4 {
		t.Fatalf("32-bit float WAV decode mismatch: sr=%d ch=%d mono=%v err=%v", sr, ch, mono, err)
	}
}
