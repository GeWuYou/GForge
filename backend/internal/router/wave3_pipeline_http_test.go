// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package router

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func buildHTTPAsepriteFixture() []byte {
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
	layer.WriteString("main")

	pix := make([]byte, 4*4*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 200, 120, 40, 255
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
	_ = binary.Write(&f, binary.LittleEndian, uint16(125))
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

func TestWave3PipelineHTTPEndpoints(t *testing.T) {
	r, _, slug := newWave3TestRouter(t)
	t.Setenv("PATH", "")

	// 1. Multipart .aseprite upload!
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("id", "http-ase")
	fw, err := mw.CreateFormFile("file", "knight.aseprite")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(buildHTTPAsepriteFixture())
	_ = mw.Close()

	reqAse := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/sprites/import-aseprite", &mpBuf)
	reqAse.Host = "127.0.0.1:4173"
	reqAse.Header.Set("Content-Type", mw.FormDataContentType())
	recAse := httptest.NewRecorder()
	r.ServeHTTP(recAse, reqAse)
	if recAse.Code != http.StatusOK || !strings.Contains(recAse.Body.String(), `"http-ase"`) {
		t.Fatalf("multipart import-aseprite status=%d body=%s", recAse.Code, recAse.Body.String())
	}

	// 2. GET sprite ETag + PATCH sprite metadata (If-Match 412 + valid 200).
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+slug+"/sprites/http-ase", nil)
	reqGet.Host = "127.0.0.1:4173"
	recGet := httptest.NewRecorder()
	r.ServeHTTP(recGet, reqGet)
	etag := recGet.Header().Get("ETag")
	if recGet.Code != http.StatusOK || etag == "" {
		t.Fatalf("GET sprite failed: status=%d etag=%q", recGet.Code, etag)
	}

	patchPayload := map[string]any{
		"anchorXRatio": 0.4,
		"fps":          10.0,
		"frameEvents":  []map[string]any{{"frame": "0:0", "name": "footstep"}},
		"hitboxes":     []map[string]any{{"name": "blade", "kind": "hitbox", "x": 1, "y": 1, "w": 2, "h": 2, "frame": "0:0"}},
	}
	patchBytes, _ := json.Marshal(patchPayload)

	reqStale := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/"+slug+"/sprites/http-ase", bytes.NewReader(patchBytes))
	reqStale.Host = "127.0.0.1:4173"
	reqStale.Header.Set("Content-Type", "application/json")
	reqStale.Header.Set("If-Match", `"stale-etag"`)
	recStale := httptest.NewRecorder()
	r.ServeHTTP(recStale, reqStale)
	if recStale.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 on stale If-Match PATCH sprite, got %d", recStale.Code)
	}

	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/"+slug+"/sprites/http-ase", bytes.NewReader(patchBytes))
	reqPatch.Host = "127.0.0.1:4173"
	reqPatch.Header.Set("Content-Type", "application/json")
	reqPatch.Header.Set("If-Match", etag)
	recPatch := httptest.NewRecorder()
	r.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK || !strings.Contains(recPatch.Body.String(), `"footstep"`) {
		t.Fatalf("PATCH sprite status=%d body=%s", recPatch.Code, recPatch.Body.String())
	}

	// 3. POST /textures/export (WebP fallback & KTX2 estimateOnly).
	for _, body := range []map[string]any{
		{"spriteId": "http-ase", "format": "webp", "lossless": true},
		{"spriteId": "http-ase", "format": "ktx2", "ktx2Mode": "uastc", "estimateOnly": true},
	} {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/textures/export", bytes.NewReader(raw))
		req.Host = "127.0.0.1:4173"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /textures/export status=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	// 4. POST /reviews/batch-tags.
	batchBody, _ := json.Marshal(map[string]any{
		"mode":       "add",
		"tags":       []string{"wave3", "approved-art"},
		"collection": "bosses",
		"items":      []map[string]any{{"domain": "sprite", "targetId": "http-ase"}},
	})
	reqBatch := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/reviews/batch-tags", bytes.NewReader(batchBody))
	reqBatch.Host = "127.0.0.1:4173"
	reqBatch.Header.Set("Content-Type", "application/json")
	recBatch := httptest.NewRecorder()
	r.ServeHTTP(recBatch, reqBatch)
	if recBatch.Code != http.StatusOK || !strings.Contains(recBatch.Body.String(), `"wave3"`) {
		t.Fatalf("POST /reviews/batch-tags status=%d body=%s", recBatch.Code, recBatch.Body.String())
	}

	// 5. POST /staged/upload multipart file upload.
	var upBuf bytes.Buffer
	upW := multipart.NewWriter(&upBuf)
	_ = upW.WriteField("domain", "audio")
	_ = upW.WriteField("title", "Dropzone Audio")
	upF, _ := upW.CreateFormFile("file", "boom.wav")
	_, _ = upF.Write([]byte("RIFF0000WAVE"))
	_ = upW.Close()

	reqUp := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/staged/upload", &upBuf)
	reqUp.Host = "127.0.0.1:4173"
	reqUp.Header.Set("Content-Type", upW.FormDataContentType())
	recUp := httptest.NewRecorder()
	r.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusOK || !strings.Contains(recUp.Body.String(), `"boom.wav"`) {
		t.Fatalf("POST /staged/upload status=%d body=%s", recUp.Code, recUp.Body.String())
	}

	// 6. POST /ci with writeBaselinePath + includePrComment.
	ciBody, _ := json.Marshal(map[string]any{
		"writeBaselinePath": "gforge.baseline.json",
		"includePrComment":  true,
	})
	reqCI := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+slug+"/ci", bytes.NewReader(ciBody))
	reqCI.Host = "127.0.0.1:4173"
	reqCI.Header.Set("Content-Type", "application/json")
	recCI := httptest.NewRecorder()
	r.ServeHTTP(recCI, reqCI)
	if recCI.Code != http.StatusOK || !strings.Contains(recCI.Body.String(), `"prCommentMarkdown"`) {
		t.Fatalf("POST /ci baseline status=%d body=%s", recCI.Code, recCI.Body.String())
	}
}
