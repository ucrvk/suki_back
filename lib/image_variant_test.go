package lib

import (
	"bytes"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gen2brain/avif"
	"github.com/gin-gonic/gin"
)

const testChromeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

func TestIsChromiumUA(t *testing.T) {
	tests := []struct {
		name string
		ua   string
		want bool
	}{
		{"chrome desktop", testChromeUA, true},
		{"edge", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36 Edg/158.0.0.0", true},
		{"chrome android", "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Mobile Safari/537.36", true},
		{"chrome ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/158.0.0.0 Mobile/15E148 Safari/604.1", true},
		{"opera", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36 OPR/144.0.0.0", true},
		{"firefox", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0", false},
		{"firefox ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 FxiOS/140.0 Mobile/15E148 Safari/605.1.15", false},
		{"native dart", "Dart/3.11 (dart:io)", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isChromiumUA(tt.ua); got != tt.want {
				t.Fatalf("isChromiumUA(%q) = %v, want %v", tt.ua, got, tt.want)
			}
		})
	}
}

func TestEnsureVaryMergesExistingValues(t *testing.T) {
	h := http.Header{}
	h.Set("Vary", "Origin")
	ensureVary(h, "User-Agent")
	ensureVary(h, "User-Agent")

	got := h.Get("Vary")
	want := "Origin, User-Agent"
	if got != want {
		t.Fatalf("Vary = %q, want %q", got, want)
	}
}

func writeTestAVIF(t *testing.T, dir string) string {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 128, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := avif.Encode(&buf, img, avif.Options{Quality: 50, Speed: 10}); err != nil {
		t.Fatalf("encode avif: %v", err)
	}

	path := filepath.Join(dir, "sample.avif")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write avif: %v", err)
	}
	return path
}

func TestEnsureWebPVariantCreatesFile(t *testing.T) {
	dir := t.TempDir()
	avifPath := writeTestAVIF(t, dir)

	webpPath, err := ensureWebPVariant(avifPath, 80)
	if err != nil {
		t.Fatalf("ensureWebPVariant: %v", err)
	}
	wantPath := filepath.Join(dir, "sample.webp")
	if webpPath != wantPath {
		t.Fatalf("webp path = %q, want %q", webpPath, wantPath)
	}

	data, err := os.ReadFile(webpPath)
	if err != nil {
		t.Fatalf("read webp: %v", err)
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatalf("unexpected webp header: %q", data[:min(len(data), 12)])
	}
}

func TestServeImageVariant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	avifPath := writeTestAVIF(t, dir)

	tests := []struct {
		name        string
		enabled     bool
		ua          string
		removeAVIF  bool
		wantHandled bool
	}{
		{"chrome enabled", true, testChromeUA, false, true},
		{"firefox enabled", true, "Mozilla/5.0 Firefox/140.0", false, false},
		{"native enabled", true, "Dart/3.11 (dart:io)", false, false},
		{"chrome disabled", false, testChromeUA, false, false},
		{"chrome missing source", true, testChromeUA, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := avifPath
			if tt.removeAVIF {
				target = filepath.Join(dir, "missing.avif")
			}

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/images/sample.avif", nil)
			if tt.ua != "" {
				c.Request.Header.Set("User-Agent", tt.ua)
			}
			c.Writer.Header().Set("Vary", "Origin")

			app := &App{cfg: Config{Quality: 80, ChromeWebP: tt.enabled}}
			handled := app.serveImageVariant(c, target)
			if handled != tt.wantHandled {
				t.Fatalf("handled = %v, want %v", handled, tt.wantHandled)
			}

			resp := w.Result()
			defer resp.Body.Close()

			if got := resp.Header.Get("Vary"); got != "Origin, User-Agent" {
				t.Fatalf("Vary = %q, want %q", got, "Origin, User-Agent")
			}
			if tt.wantHandled {
				if got := resp.Header.Get("Content-Type"); got != chromeWebPMIMEType {
					t.Fatalf("Content-Type = %q, want %q", got, chromeWebPMIMEType)
				}
				if got := resp.Header.Get("Cache-Control"); got != chromeWebPCacheControl {
					t.Fatalf("Cache-Control = %q, want %q", got, chromeWebPCacheControl)
				}
				if got := resp.Header.Get("Content-Length"); got == "" {
					t.Fatal("Content-Length is empty")
				}
				if _, err := os.Stat(filepath.Join(dir, "sample.webp")); err != nil {
					t.Fatalf("webp file not created: %v", err)
				}
			} else if got := resp.Header.Get("Content-Type"); got == chromeWebPMIMEType {
				t.Fatalf("unexpected WebP response for %s", tt.name)
			}
		})
	}
}

func TestNoAppVersionRequirement(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := (&App{}).newRouter("")
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/__route_that_does_not_exist__", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d (version middleware should not reject requests)", w.Code, http.StatusNotFound)
	}
}
