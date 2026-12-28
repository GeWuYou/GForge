// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseFFprobeJSON(t *testing.T) {
	raw := []byte(`{
		"streams": [
			{
				"codec_type": "video",
				"codec_name": "h264",
				"pix_fmt": "yuv420p",
				"width": 1920,
				"height": 1080,
				"r_frame_rate": "30000/1001"
			},
			{
				"codec_type": "audio",
				"codec_name": "aac",
				"sample_rate": "48000",
				"channels": 2
			}
		],
		"format": {
			"duration": "72.0046"
		}
	}`)

	probed, err := ParseFFprobeJSON(raw, "master.mp4", 10*1024*1024)
	if err != nil {
		t.Fatalf("ParseFFprobeJSON failed: %v", err)
	}
	if probed.Path != "master.mp4" || probed.SizeMB != 10.0 || probed.DurationSec != 72.005 {
		t.Fatalf("unexpected container fields: %+v", probed)
	}
	if probed.Video == nil || probed.Video.Codec != "h264" || probed.Video.PixFmt != "yuv420p" || probed.Video.FPS != 29.97 {
		t.Fatalf("unexpected video stream: %+v", probed.Video)
	}
	if probed.Audio == nil || probed.Audio.Codec != "aac" || probed.Audio.SampleRate != 48000 || probed.Audio.Channels != 2 {
		t.Fatalf("unexpected audio stream: %+v", probed.Audio)
	}

	if _, err := ParseFFprobeJSON([]byte("{invalid"), "bad.mp4", 0); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestParseVolumeDetect(t *testing.T) {
	stderr := strings.Join([]string{
		"[Parsed_volumedetect_0 @ 0x1] n_samples: 6912000",
		"[Parsed_volumedetect_0 @ 0x1] mean_volume: -18.5 dB",
		"[Parsed_volumedetect_0 @ 0x1] max_volume: -0.6 dB",
	}, "\n")

	meanDB, maxDB := ParseVolumeDetect(stderr)
	if meanDB == nil || *meanDB != -18.5 {
		t.Fatalf("meanDB = %v, want -18.5", meanDB)
	}
	if maxDB == nil || *maxDB != -0.6 {
		t.Fatalf("maxDB = %v, want -0.6", maxDB)
	}

	meanInt, maxInt := ParseVolumeDetect("mean_volume: -20 dB\nmax_volume: 0 dB\n")
	if meanInt == nil || *meanInt != -20.0 || maxInt == nil || *maxInt != 0.0 {
		t.Fatalf("integer dB parse mismatch: mean=%v max=%v", meanInt, maxInt)
	}

	meanNil, maxNil := ParseVolumeDetect("no volume output here")
	if meanNil != nil || maxNil != nil {
		t.Fatalf("expected nil values when regex does not match, got mean=%v max=%v", meanNil, maxNil)
	}
}

func TestBuildContactSheetFilter(t *testing.T) {
	landscape := BuildContactSheetFilter(1920, 1080, 72.0, 4, 3)
	if !strings.Contains(landscape, "scale=480:-1:flags=lanczos") || !strings.Contains(landscape, "tile=4x3") {
		t.Fatalf("unexpected landscape filter: %s", landscape)
	}

	portrait := BuildContactSheetFilter(1080, 1920, 72.0, 4, 3)
	if !strings.Contains(portrait, "scale=270:-1:flags=lanczos") || !strings.Contains(portrait, "tile=4x3") {
		t.Fatalf("unexpected portrait filter: %s", portrait)
	}

	zeroDur := BuildContactSheetFilter(1920, 1080, 0, 0, 0)
	if !strings.Contains(zeroDur, "fps=12.00000") || !strings.Contains(zeroDur, "tile=4x3") {
		t.Fatalf("unexpected default-clamped filter: %s", zeroDur)
	}
}

func TestDecodeFloat32LE(t *testing.T) {
	want := []float32{0.0, 0.5, -0.25, 1.0}
	buf := make([]byte, len(want)*4)
	for i, v := range want {
		binary.LittleEndian.PutUint32(buf[i*4:(i+1)*4], math.Float32bits(v))
	}

	got, err := DecodeFloat32LE(buf)
	if err != nil {
		t.Fatalf("DecodeFloat32LE failed: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("len(got) = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if math.Abs(got[i]-float64(want[i])) > 1e-6 {
			t.Fatalf("sample[%d] = %v, want %v", i, got[i], want[i])
		}
	}

	if _, err := DecodeFloat32LE([]byte{1, 2, 3}); err == nil {
		t.Fatal("expected error for non-4-byte-aligned f32le buffer")
	}
}

func TestProbeMediaAndContactSheetWithStubBinaries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture requires POSIX sh")
	}

	tmpDir := t.TempDir()
	fakeMP4 := filepath.Join(tmpDir, "clip.mp4")
	if err := os.WriteFile(fakeMP4, make([]byte, 2048), 0o600); err != nil {
		t.Fatalf("write fake mp4: %v", err)
	}

	ffprobeStub := filepath.Join(tmpDir, "ffprobe")
	ffprobeScript := "#!/bin/sh\n" +
		`printf '%s\n' '{"streams":[{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p","width":1080,"height":1920,"r_frame_rate":"60/1"},{"codec_type":"audio","codec_name":"aac","sample_rate":"48000","channels":2}],"format":{"duration":"72.000"}}'` + "\n"
	if err := os.WriteFile(ffprobeStub, []byte(ffprobeScript), 0o755); err != nil {
		t.Fatalf("write ffprobe stub: %v", err)
	}

	argsLog := filepath.Join(tmpDir, "ffmpeg_args.txt")
	ffmpegStub := filepath.Join(tmpDir, "ffmpeg")
	ffmpegScript := `#!/bin/sh
printf '%s\n' "$*" > "` + argsLog + `"
for arg in "$@"; do
  case "$arg" in
    volumedetect)
      echo "[Parsed_volumedetect_0 @ 0x1] mean_volume: -17.2 dB" >&2
      echo "[Parsed_volumedetect_0 @ 0x1] max_volume: -0.5 dB" >&2
      exit 0
      ;;
    *.png)
      printf 'PNG' > "$arg"
      exit 0
      ;;
    pipe:1)
      printf '\000\000\000\077\000\000\200\276'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(ffmpegStub, []byte(ffmpegScript), 0o755); err != nil {
		t.Fatalf("write ffmpeg stub: %v", err)
	}

	t.Setenv("PATH", tmpDir)

	probed, err := ProbeMedia(context.Background(), fakeMP4, true)
	if err != nil {
		t.Fatalf("ProbeMedia failed: %v", err)
	}
	if probed.Audio == nil || probed.Audio.MeanVolumeDB == nil || *probed.Audio.MeanVolumeDB != -17.2 {
		t.Fatalf("expected mean volume -17.2 dB, got %+v", probed.Audio)
	}
	if probed.Audio.MaxVolumeDB == nil || *probed.Audio.MaxVolumeDB != -0.5 {
		t.Fatalf("expected max volume -0.5 dB, got %+v", probed.Audio)
	}

	outPNG := filepath.Join(tmpDir, "out", "sheet.png")
	if err := GenerateContactSheet(context.Background(), fakeMP4, outPNG, 4, 3); err != nil {
		t.Fatalf("GenerateContactSheet failed: %v", err)
	}
	if _, err := os.Stat(outPNG); err != nil {
		t.Fatalf("expected contact sheet file created: %v", err)
	}
	recordedArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read recorded ffmpeg args: %v", err)
	}
	if !strings.Contains(string(recordedArgs), "scale=270:-1:flags=lanczos,tile=4x3") {
		t.Fatalf("expected portrait lanczos tile filter, got args: %s", string(recordedArgs))
	}

	samples, err := DecodeAudioToMonoFloat(context.Background(), []byte("fake-ogg"), 44100)
	if err != nil {
		t.Fatalf("DecodeAudioToMonoFloat failed: %v", err)
	}
	if len(samples) != 2 || math.Abs(samples[0]-0.5) > 1e-6 || math.Abs(samples[1]-(-0.25)) > 1e-6 {
		t.Fatalf("unexpected decoded samples: %+v", samples)
	}
}
