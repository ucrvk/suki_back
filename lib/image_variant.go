package lib

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
)

const (
	chromeWebPMIMEType     = "image/webp"
	chromeWebPCacheControl = "public, max-age=86400"
)

var (
	webpVariantGroup singleflight.Group

	chromiumUATokens = []string{
		"chrome/",
		"crios/",
		"chromium/",
		"edg/",
		"edga/",
		"edgios/",
		"opr/",
		"opios/",
	}
	firefoxUATokens = []string{"firefox/", "fxios/"}
)

// isChromiumUA reports whether the User-Agent belongs to a Chromium-based
// browser. Firefox is explicitly excluded; clients that do not send a browser
// UA (for example native Flutter clients) also return false.
func isChromiumUA(ua string) bool {
	s := strings.ToLower(strings.TrimSpace(ua))
	if s == "" {
		return false
	}
	for _, token := range firefoxUATokens {
		if strings.Contains(s, token) {
			return false
		}
	}
	for _, token := range chromiumUATokens {
		if strings.Contains(s, token) {
			return true
		}
	}
	return false
}

// ensureVary appends a token to the Vary header without duplicating it.
func ensureVary(h http.Header, token string) {
	existing := strings.TrimSpace(h.Get("Vary"))
	if existing == "" {
		h.Set("Vary", token)
		return
	}
	for _, part := range strings.Split(existing, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return
		}
	}
	h.Set("Vary", existing+", "+token)
}

func webPPathForAVIF(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".webp"
}

func webPCacheValid(avifPath, webpPath string) bool {
	webpInfo, err := os.Stat(webpPath)
	if err != nil || webpInfo.Size() == 0 {
		return false
	}
	avifInfo, err := os.Stat(avifPath)
	if err != nil {
		return false
	}
	return !webpInfo.ModTime().Before(avifInfo.ModTime())
}

// ensureWebPVariant lazily creates a WebP sibling for an existing AVIF file.
// The AVIF file stays the source of truth, so no generation pipeline changes
// are needed and native/Firefox clients keep receiving the original bytes.
func ensureWebPVariant(avifPath string, quality int) (string, error) {
	webpPath := webPPathForAVIF(avifPath)
	if webPCacheValid(avifPath, webpPath) {
		return webpPath, nil
	}

	value, err, _ := webpVariantGroup.Do(webpPath, func() (any, error) {
		if webPCacheValid(avifPath, webpPath) {
			return webpPath, nil
		}

		f, err := os.Open(avifPath)
		if err != nil {
			return "", err
		}
		img, decodeErr := avif.Decode(f)
		closeErr := f.Close()
		if decodeErr != nil {
			return "", decodeErr
		}
		if closeErr != nil {
			return "", closeErr
		}

		if quality <= 0 {
			quality = webp.DefaultQuality
		}
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img, webp.Options{
			Quality: quality,
			Method:  webp.DefaultMethod,
		}); err != nil {
			return "", err
		}
		if buf.Len() == 0 {
			return "", errors.New("webp encoding produced empty output")
		}
		if err := writeFileAtomic(webpPath, buf.Bytes(), outputFilePermission); err != nil {
			return "", err
		}
		return webpPath, nil
	})
	if err != nil {
		return "", err
	}
	path, _ := value.(string)
	return path, nil
}

// serveImageVariant serves a WebP variant to Chromium clients when enabled.
// It returns true when the response has been written. On any failure it falls
// back to the original AVIF response instead of returning an error.
func (a *App) serveImageVariant(c *gin.Context, avifPath string) bool {
	ensureVary(c.Writer.Header(), "User-Agent")
	if !a.cfg.ChromeWebP || !isChromiumUA(c.Request.UserAgent()) {
		return false
	}

	webpPath, err := ensureWebPVariant(avifPath, a.cfg.Quality)
	if err != nil {
		log.Printf("[webp] fallback to avif for %s: %v", avifPath, err)
		return false
	}
	info, err := os.Stat(webpPath)
	if err != nil {
		log.Printf("[webp] stat failed for %s: %v", webpPath, err)
		return false
	}

	h := c.Writer.Header()
	h.Set("Content-Type", chromeWebPMIMEType)
	h.Set("Cache-Control", chromeWebPCacheControl)
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	c.File(webpPath)
	return true
}
