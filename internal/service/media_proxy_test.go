package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"ytgo/internal/yt"
)

// TestAppSchemeHandler_Static verifies the mygo:// handler serves embedded
// front-end files correctly (regression check: taking over the scheme must
// not break the UI).
func TestAppSchemeHandler_Static(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite := func(rel, content string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("ui/index.html", "<html>INDEX</html>")
	mustWrite("ui/app.js", "var x=1;")
	mustWrite("ui/icon.png", "\x89PNG")

	svc := &PlayerService{}
	handler := svc.AppSchemeHandler(os.DirFS(dir))

	req := httptest.NewRequest(http.MethodGet, "mygo://localhost/ui/index.html", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("index.html status = %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != "<html>INDEX</html>" {
		t.Fatalf("index.html body = %q, want INDEX", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "mygo://localhost/ui/app.js", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Body.String() != "var x=1;" {
		t.Fatalf("app.js body = %q", rec2.Body.String())
	}
	if ct := rec2.Header().Get("Content-Type"); ct == "" {
		t.Fatalf("app.js has no Content-Type")
	}
}

// TestAppSchemeHandler_MediaNoStream verifies /media/stream returns 404 when
// no stream is loaded.
func TestAppSchemeHandler_MediaNoStream(t *testing.T) {
	svc := &PlayerService{}
	handler := svc.AppSchemeHandler(os.DirFS(t.TempDir()))
	req := httptest.NewRequest(http.MethodGet, "mygo://localhost/media/stream/1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("no-stream media status = %d, want 404", rec.Code)
	}
}

// TestAppSchemeHandler_MediaProxy verifies /media/stream/1 proxies the current
// stream's video URL with Range support.
func TestAppSchemeHandler_MediaProxy(t *testing.T) {
	// Upstream fake media server that honours Range like googlevideo.
	body := "0123456789ABCDEF" // 16 bytes
	upper := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rg := r.Header.Get("Range")
		if rg == "" {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Accept-Ranges", "bytes")
			w.Write([]byte(body))
			return
		}
		// Only test the simple "bytes=a-b" form.
		const prefix = "bytes="
		rng := strings.TrimPrefix(rg, prefix)
		var start, end int
		_, _ = fmt.Sscanf(rng, "%d-%d", &start, &end)
		if start > len(body) {
			start = len(body)
		}
		if end >= len(body) {
			end = len(body) - 1
		}
		chunk := body[start : end+1]
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Range", "bytes "+strconv.Itoa(start)+"-"+strconv.Itoa(end)+"/"+strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte(chunk))
	}))
	defer upper.Close()

	svc := &PlayerService{}
	svc.streamList = []yt.SelectedStream{{
		VideoURL:   upper.URL,
		AudioURL:   upper.URL,
		VideoCodec: "avc1.640028",
		AudioCodec: "opus",
		Duration:   16,
	}}
	svc.streamIdx = 0

	handler := svc.AppSchemeHandler(os.DirFS(t.TempDir()))

	// Range request bytes=4-7 -> "4567"
	req := httptest.NewRequest(http.MethodGet, "mygo://localhost/media/stream/1", nil)
	req.Header.Set("Range", "bytes=4-7")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("media proxy status = %d, want 206", rec.Code)
	}
	if got := rec.Body.String(); got != "4567" {
		t.Fatalf("media proxy body = %q, want 4567", got)
	}
	if cr := rec.Header().Get("Content-Range"); cr == "" {
		t.Fatalf("media proxy missing Content-Range")
	}
}
