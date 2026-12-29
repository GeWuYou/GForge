// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GeWuYou/GForge/internal/app"
	"github.com/GeWuYou/GForge/internal/daemon"
	"github.com/GeWuYou/GForge/internal/realtime"
	"github.com/GeWuYou/GForge/internal/router"
	"github.com/GeWuYou/GForge/internal/store/sqlite"
)

func buildCLIAsepriteFixture() []byte {
	writeChunk := func(cType uint16, payload []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, uint32(6+len(payload)))
		_ = binary.Write(&b, binary.LittleEndian, cType)
		b.Write(payload)
		return b.Bytes()
	}
	var layer bytes.Buffer
	_ = binary.Write(&layer, binary.LittleEndian, uint16(1))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	_ = binary.Write(&layer, binary.LittleEndian, uint16(0))
	layer.WriteByte(255)
	layer.Write([]byte{0, 0, 0})
	_ = binary.Write(&layer, binary.LittleEndian, uint16(4))
	layer.WriteString("body")

	pix := make([]byte, 4*4*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 80, 200, 140, 255
	}
	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(pix)
	_ = zw.Close()

	var cel bytes.Buffer
	_ = binary.Write(&cel, binary.LittleEndian, uint16(0))
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	cel.WriteByte(255)
	_ = binary.Write(&cel, binary.LittleEndian, uint16(2))
	_ = binary.Write(&cel, binary.LittleEndian, int16(0))
	cel.Write([]byte{0, 0, 0, 0, 0})
	_ = binary.Write(&cel, binary.LittleEndian, uint16(4))
	_ = binary.Write(&cel, binary.LittleEndian, uint16(4))
	cel.Write(zbuf.Bytes())

	c1 := writeChunk(0x2004, layer.Bytes())
	c2 := writeChunk(0x2005, cel.Bytes())
	var f bytes.Buffer
	_ = binary.Write(&f, binary.LittleEndian, uint32(16+len(c1)+len(c2)))
	_ = binary.Write(&f, binary.LittleEndian, uint16(0xF1FA))
	_ = binary.Write(&f, binary.LittleEndian, uint16(2))
	_ = binary.Write(&f, binary.LittleEndian, uint16(100))
	f.Write([]byte{0, 0})
	_ = binary.Write(&f, binary.LittleEndian, uint32(2))
	f.Write(c1)
	f.Write(c2)

	hdr := make([]byte, 128)
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(128+f.Len()))
	binary.LittleEndian.PutUint16(hdr[4:6], 0xA5E0)
	binary.LittleEndian.PutUint16(hdr[6:8], 1)
	binary.LittleEndian.PutUint16(hdr[8:10], 4)
	binary.LittleEndian.PutUint16(hdr[10:12], 4)
	binary.LittleEndian.PutUint16(hdr[12:14], 32)
	return append(hdr, f.Bytes()...)
}

func TestWave3PipelineCLICommandsLocalAndRemote(t *testing.T) {
	ctx := context.Background()
	st, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	broker := realtime.NewBroker()
	defer broker.Close()

	tmp := t.TempDir()
	application := app.New(app.Config{
		Build:  app.BuildInfo{Version: "0.14.0-test"},
		Paths:  daemon.ResolvePaths(tmp, tmp),
		Store:  st,
		Broker: broker,
	})
	defer application.Close()

	wsDir := t.TempDir()
	ws, err := application.RegisterWorkspace(ctx, app.RegisterWorkspaceInput{
		Path: wsDir, Slug: "w3-pipe", Name: "Wave3 Pipe CLI", InitIfMissing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")

	asePath := filepath.Join(wsDir, "slime.aseprite")
	if err := os.WriteFile(asePath, buildCLIAsepriteFixture(), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(remote *RemoteClient, args ...string) string {
		t.Helper()
		var out, errBuf bytes.Buffer
		rt := &Runtime{
			App:    application,
			Build:  application.Build(),
			Remote: remote,
			Stdout: &out,
			Stderr: &errBuf,
		}
		if err := DispatchCommand(ctx, rt, args); err != nil {
			t.Fatalf("command %v failed: %v (stderr=%s)", args, err, errBuf.String())
		}
		return out.String()
	}

	// 1. sprite import-aseprite + sprite meta + texture export + ci baseline & pr-comment + tag batch (local).
	aseJSON := run(nil, "sprite", "import-aseprite", "--workspace", ws.Slug, "--id", "cli-slime", asePath, "--json")
	if !strings.Contains(aseJSON, `"cli-slime"`) {
		t.Fatalf("unexpected import-aseprite output: %s", aseJSON)
	}

	metaJSON := run(nil, "sprite", "meta", "--workspace", ws.Slug, "cli-slime",
		"--anchor-x", "0.5", "--fps", "12",
		"--frame-events", `[{"frame":"0:0","name":"sfx_cue"}]`, "--json")
	if !strings.Contains(metaJSON, `"sfx_cue"`) {
		t.Fatalf("unexpected sprite meta output: %s", metaJSON)
	}

	texJSON := run(nil, "texture", "export", "--workspace", ws.Slug, "--sprite", "cli-slime", "--format", "webp", "--lossless", "--json")
	if !strings.Contains(texJSON, `"pure-go-vp8l"`) {
		t.Fatalf("unexpected texture export output: %s", texJSON)
	}

	ktxEstJSON := run(nil, "texture", "export", "--workspace", ws.Slug, "--sprite", "cli-slime", "--format", "ktx2", "--estimate-only", "--json")
	if !strings.Contains(ktxEstJSON, `"vramSavingsPct"`) {
		t.Fatalf("unexpected ktx2 estimate output: %s", ktxEstJSON)
	}

	prCommentPath := filepath.Join(t.TempDir(), "pr-summary.md")
	_ = run(nil, "ci", "--workspace", ws.Slug, "--write-baseline", "gforge.baseline.json", "--no-fail", "--json")
	ciJSON := run(nil, "ci", "--workspace", ws.Slug, "--baseline", "gforge.baseline.json", "--pr-comment", prCommentPath, "--no-fail", "--json")
	if !strings.Contains(ciJSON, `"baselineDiff"`) {
		t.Fatalf("unexpected ci baseline output: %s", ciJSON)
	}
	if md, rErr := os.ReadFile(prCommentPath); rErr != nil || !strings.Contains(string(md), "Budget Delta vs Baseline") {
		t.Fatalf("expected written PR comment markdown at %s, err=%v", prCommentPath, rErr)
	}

	tagJSON := run(nil, "tag", "batch", "--workspace", ws.Slug, "--targets", "sprite:cli-slime", "--tags", "mob,act1", "--mode", "add", "--json")
	if !strings.Contains(tagJSON, `"mob"`) {
		t.Fatalf("unexpected tag batch output: %s", tagJSON)
	}

	// 2. Remote --server verification for new commands!
	srv := httptest.NewServer(router.New(router.Options{App: application, Broker: broker}))
	defer srv.Close()
	remote := NewRemoteClient(srv.URL, "")

	rAse := run(remote, "sprite", "import-aseprite", "--workspace", ws.Slug, "--id", "cli-slime-remote", asePath, "--json")
	if !strings.Contains(rAse, `"cli-slime-remote"`) {
		t.Fatalf("unexpected remote import-aseprite output: %s", rAse)
	}
	rTex := run(remote, "texture", "export", "--workspace", ws.Slug, "--sprite", "cli-slime-remote", "--format", "webp", "--json")
	if !strings.Contains(rTex, `"webp"`) {
		t.Fatalf("unexpected remote texture export output: %s", rTex)
	}
	rTag := run(remote, "tag", "batch", "--workspace", ws.Slug, "--targets", "sprite:cli-slime-remote", "--tags", "remote-tag", "--mode", "replace", "--json")
	if !strings.Contains(rTag, `"remote-tag"`) {
		t.Fatalf("unexpected remote tag batch output: %s", rTag)
	}
}
