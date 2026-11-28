package lib

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gen2brain/avif"
	"github.com/gin-gonic/gin"
)

func testSourcePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 16), G: uint8(y * 16), B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestProcessMaidDualFormatAndSourceHash(t *testing.T) {
	src := testSourcePNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(src)
	}))
	defer srv.Close()

	outDir := t.TempDir()
	app := &App{
		cfg:         Config{OutputDir: outDir, Quality: 80, Speed: 10},
		imageClient: srv.Client(),
	}

	maid := Maid{VRCID: "vrcid-1", Name: "Test", Image: srv.URL}
	record, err := app.processMaid(maid)
	if err != nil {
		t.Fatalf("processMaid: %v", err)
	}

	// Hash must come from the source image bytes, not the encoded AVIF.
	sum := sha1.Sum(src)
	wantHash := hex.EncodeToString(sum[:])[:8]
	if record.ImageHash != wantHash {
		t.Fatalf("hash = %q, want source hash %q", record.ImageHash, wantHash)
	}

	avifPath := filepath.Join(outDir, record.OutputFile)
	base := strings.TrimSuffix(record.OutputFile, ".avif")
	webpPath := filepath.Join(outDir, base+".webp")
	if !nonEmptyRegularFile(avifPath) {
		t.Fatalf("avif missing: %s", avifPath)
	}
	if !nonEmptyRegularFile(webpPath) {
		t.Fatalf("webp missing: %s", webpPath)
	}

	webpData, err := os.ReadFile(webpPath)
	if err != nil {
		t.Fatalf("read webp: %v", err)
	}
	if len(webpData) < 12 || string(webpData[:4]) != "RIFF" || string(webpData[8:12]) != "WEBP" {
		t.Fatalf("unexpected webp header: %q", webpData[:min(len(webpData), 12)])
	}
}

func TestProcessMaidSkipsEncodingWhenBothExist(t *testing.T) {
	src := testSourcePNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(src)
	}))
	defer srv.Close()

	outDir := t.TempDir()
	app := &App{
		cfg:         Config{OutputDir: outDir, Quality: 80, Speed: 10},
		imageClient: srv.Client(),
	}
	maid := Maid{VRCID: "vrcid-2", Name: "Test", Image: srv.URL}

	first, err := app.processMaid(maid)
	if err != nil {
		t.Fatalf("first processMaid: %v", err)
	}
	avifPath := filepath.Join(outDir, first.OutputFile)
	webpPath := filepath.Join(outDir, strings.TrimSuffix(first.OutputFile, ".avif")+".webp")

	// Make both files obviously stale and give them distinct bytes; a fresh
	// encode would overwrite them, a skip would leave them untouched.
	marker := []byte("SENTINEL")
	if err := os.WriteFile(avifPath, marker, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(webpPath, marker, 0o644); err != nil {
		t.Fatal(err)
	}

	second, err := app.processMaid(maid)
	if err != nil {
		t.Fatalf("second processMaid: %v", err)
	}
	if second.ImageHash != first.ImageHash {
		t.Fatalf("hash changed on unchanged source: %q -> %q", first.ImageHash, second.ImageHash)
	}
	for _, path := range []string{avifPath, webpPath} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != string(marker) {
			t.Fatalf("file %s was re-encoded despite unchanged source", path)
		}
	}
}

func TestServeImageCacheHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	avifPath := writeTestAVIF(t, dir)
	base := strings.TrimSuffix(avifPath, ".avif")
	webpPath := base + ".webp"
	webpBytes, err := encodeManifestWebP(mustDecodeAVIF(t, avifPath), 80)
	if err != nil {
		t.Fatalf("encode webp: %v", err)
	}
	if err := os.WriteFile(webpPath, webpBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		url        string
		ua         string
		chromeWebP bool
		wantCT     string
		wantCC     string
		wantStatus int
	}{
		{
			name: "avif to avif is immutable",
			url:  "/images/sample.avif", ua: "Dart/3.11", chromeWebP: true,
			wantCT: "image/avif", wantCC: immutableCacheControl, wantStatus: http.StatusOK,
		},
		{
			name: "avif to webp via chrome is short TTL",
			url:  "/images/sample.avif", ua: testChromeUA, chromeWebP: true,
			wantCT: "image/webp", wantCC: shortTTLCacheControl, wantStatus: http.StatusOK,
		},
		{
			name: "avif with chrome but feature off is immutable avif",
			url:  "/images/sample.avif", ua: testChromeUA, chromeWebP: false,
			wantCT: "image/avif", wantCC: immutableCacheControl, wantStatus: http.StatusOK,
		},
		{
			name: "webp to webp is immutable",
			url:  "/images/sample.webp", ua: testChromeUA, chromeWebP: true,
			wantCT: "image/webp", wantCC: immutableCacheControl, wantStatus: http.StatusOK,
		},
		{
			name: "unsupported suffix rejected",
			url:  "/images/sample.png", ua: testChromeUA, chromeWebP: true,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, tt.url, nil)
			c.Request.Header.Set("User-Agent", tt.ua)
			c.Params = gin.Params{{Key: "file", Value: strings.TrimPrefix(tt.url, "/images/")}}

			app := &App{cfg: Config{OutputDir: dir, Quality: 80, ChromeWebP: tt.chromeWebP}}
			app.serveImage(c)

			resp := w.Result()
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			if got := resp.Header.Get("Content-Type"); got != tt.wantCT {
				t.Fatalf("Content-Type = %q, want %q", got, tt.wantCT)
			}
			if got := resp.Header.Get("Cache-Control"); got != tt.wantCC {
				t.Fatalf("Cache-Control = %q, want %q", got, tt.wantCC)
			}
			if got := resp.Header.Get("Vary"); !strings.Contains(got, "User-Agent") {
				t.Fatalf("Vary = %q, want to include User-Agent", got)
			}
		})
	}
}

func mustDecodeAVIF(t *testing.T, path string) image.Image {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := avif.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode avif: %v", err)
	}
	return img
}
