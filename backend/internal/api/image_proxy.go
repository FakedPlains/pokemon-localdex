package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxImageProxyBytes    = 10 << 20 // 10 MiB
	maxImageProxyURLLen   = 2048
	imageProxyReferer52P  = "https://wiki.52poke.com/"
	imageProxyUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	imageProxyCacheHeader = "public, max-age=2592000, immutable"
)

var allowedImageProxyHosts = map[string]bool{
	"s1.52poke.com":    true,
	"s2.52poke.com":    true,
	"media.52poke.com": true,
	"wiki.52poke.com":  true,
}

var allowedImageProxyContentTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
	"image/avif": true,
}

const imageProxyCSPHeader = "default-src 'none'; sandbox"

func detectSafeImageContentType(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	detected := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	if allowedImageProxyContentTypes[detected] {
		return detected, true
	}
	if isAVIFImage(data) {
		return "image/avif", true
	}
	return "", false
}

func isAVIFImage(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	major := string(data[8:12])
	if major == "avif" || major == "avis" {
		return true
	}
	// ISO BMFF ftyp box: size (4) + "ftyp" (4) + major_brand (4) + minor_version (4) + compatible_brands (4*N)
	boxSize := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if boxSize < 16 || boxSize > len(data) {
		boxSize = len(data)
	}
	if boxSize > 128 {
		boxSize = 128
	}
	for i := 16; i+4 <= boxSize; i += 4 {
		brand := string(data[i : i+4])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

type cachedImage struct {
	data        []byte
	contentType string
	etag        string
}

type inflightImageFetch struct {
	done chan struct{}
	img  *cachedImage
	err  error
	code int
}

type imageProxy struct {
	cacheDir string
	client   *http.Client

	mu       sync.Mutex
	inflight map[string]*inflightImageFetch
}

func newImageProxy(cacheDir string, customClient *http.Client) *imageProxy {
	client := customClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns = 64
		transport.MaxIdleConnsPerHost = 32
		transport.IdleConnTimeout = 90 * time.Second
		client = &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				if _, err := validateImageProxyURL(req.URL.String()); err != nil {
					return fmt.Errorf("redirect blocked: %w", err)
				}
				applyUpstreamImageHeaders(req)
				return nil
			},
		}
	}
	return &imageProxy{
		cacheDir: strings.TrimSpace(cacheDir),
		client:   client,
		inflight: make(map[string]*inflightImageFetch),
	}
}

func validateImageProxyURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("missing url parameter")
	}
	if len(raw) > maxImageProxyURLLen {
		return nil, errors.New("url is too long")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid url")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("unsupported url scheme")
	}
	if parsed.User != nil {
		return nil, errors.New("userinfo is not allowed in url")
	}
	port := parsed.Port()
	if port != "" && port != "80" && port != "443" {
		return nil, errors.New("non-standard port is not allowed")
	}
	host := strings.ToLower(parsed.Hostname())
	if !allowedImageProxyHosts[host] {
		return nil, fmt.Errorf("host %q is not allowed", host)
	}
	return parsed, nil
}

func applyUpstreamImageHeaders(req *http.Request) {
	req.Header.Set("User-Agent", imageProxyUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/png,image/jpeg,image/gif,*/*;q=0.8")
	host := strings.ToLower(req.URL.Hostname())
	if host == "52poke.com" || strings.HasSuffix(host, ".52poke.com") {
		req.Header.Set("Referer", imageProxyReferer52P)
	}
}

func imageCacheKey(normalizedURL string) (key string, etag string) {
	sum := sha256.Sum256([]byte(normalizedURL))
	key = hex.EncodeToString(sum[:])
	etag = `"` + key[:16] + `"`
	return key, etag
}

func (p *imageProxy) cachePaths(key string) (dataPath, metaPath string) {
	sub := filepath.Join(p.cacheDir, key[:2])
	return filepath.Join(sub, key+".bin"), filepath.Join(sub, key+".ct")
}

func (p *imageProxy) readFromDisk(key, etag string) (*cachedImage, bool) {
	if p.cacheDir == "" {
		return nil, false
	}
	dataPath, metaPath := p.cachePaths(key)
	ctBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, false
	}
	ct := strings.ToLower(strings.TrimSpace(string(ctBytes)))
	if !allowedImageProxyContentTypes[ct] {
		return nil, false
	}
	data, err := os.ReadFile(dataPath)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	detected, ok := detectSafeImageContentType(data)
	if !ok {
		return nil, false
	}
	return &cachedImage{
		data:        data,
		contentType: detected,
		etag:        etag,
	}, true
}

func (p *imageProxy) writeToDisk(key string, img *cachedImage) {
	if p.cacheDir == "" || img == nil || len(img.data) == 0 {
		return
	}
	dataPath, metaPath := p.cachePaths(key)
	dir := filepath.Dir(dataPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	writeAtomic := func(target string, content []byte) error {
		tmp, err := os.CreateTemp(dir, ".tmp-*")
		if err != nil {
			return err
		}
		tmpPath := tmp.Name()
		if _, err := tmp.Write(content); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			return err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		if err := os.Rename(tmpPath, target); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		return nil
	}
	if err := writeAtomic(dataPath, img.data); err != nil {
		return
	}
	_ = writeAtomic(metaPath, []byte(img.contentType))
}

func (p *imageProxy) fetch(ctx context.Context, parsed *url.URL) (*cachedImage, int, error) {
	normalized := parsed.String()
	key, etag := imageCacheKey(normalized)

	if img, ok := p.readFromDisk(key, etag); ok {
		return img, http.StatusOK, nil
	}

	p.mu.Lock()
	if existing, ok := p.inflight[key]; ok {
		p.mu.Unlock()
		select {
		case <-existing.done:
			return existing.img, existing.code, existing.err
		case <-ctx.Done():
			return nil, http.StatusGatewayTimeout, ctx.Err()
		}
	}
	flight := &inflightImageFetch{done: make(chan struct{})}
	p.inflight[key] = flight
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		delete(p.inflight, key)
		p.mu.Unlock()
		close(flight.done)
	}()

	// Re-check disk cache after acquiring flight ownership
	if img, ok := p.readFromDisk(key, etag); ok {
		flight.img = img
		flight.code = http.StatusOK
		return img, http.StatusOK, nil
	}

	// Use detached context with timeout so one cancelled client doesn't abort
	// a shared fetch for other waiters.
	fetchCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, normalized, nil)
	if err != nil {
		flight.code = http.StatusBadRequest
		flight.err = err
		return nil, flight.code, err
	}
	applyUpstreamImageHeaders(req)

	resp, err := p.client.Do(req)
	if err != nil {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream fetch failed: %w", err)
		return nil, flight.code, flight.err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		flight.code = http.StatusNotFound
		flight.err = errors.New("upstream image not found")
		return nil, flight.code, flight.err
	}
	if resp.StatusCode != http.StatusOK {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned status %d", resp.StatusCode)
		return nil, flight.code, flight.err
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageProxyBytes+1))
	if err != nil {
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("read upstream image failed: %w", err)
		return nil, flight.code, flight.err
	}
	if len(data) == 0 {
		flight.code = http.StatusBadGateway
		flight.err = errors.New("upstream returned empty body")
		return nil, flight.code, flight.err
	}
	if len(data) > maxImageProxyBytes {
		flight.code = http.StatusBadGateway
		flight.err = errors.New("upstream image exceeds size limit")
		return nil, flight.code, flight.err
	}

	ct, ok := detectSafeImageContentType(data)
	if !ok {
		upstreamCT := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		flight.code = http.StatusBadGateway
		flight.err = fmt.Errorf("upstream returned unsupported or non-image content (header=%q)", upstreamCT)
		return nil, flight.code, flight.err
	}

	img := &cachedImage{
		data:        data,
		contentType: ct,
		etag:        etag,
	}
	p.writeToDisk(key, img)
	flight.img = img
	flight.code = http.StatusOK
	return img, http.StatusOK, nil
}

func (s *Server) handleImageProxy(c *gin.Context) {
	parsed, err := validateImageProxyURL(c.Query("url"))
	if err != nil {
		respondError(c, http.StatusBadRequest, err.Error())
		return
	}

	img, statusCode, err := s.imgProxy.fetch(c.Request.Context(), parsed)
	if err != nil {
		respondError(c, statusCode, err.Error())
		return
	}

	c.Header("Cache-Control", imageProxyCacheHeader)
	c.Header("ETag", img.etag)
	c.Header("Content-Security-Policy", imageProxyCSPHeader)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	c.Writer.Header().Add("Vary", "Origin")

	if inm := strings.TrimSpace(c.GetHeader("If-None-Match")); inm != "" && inm == img.etag {
		c.Status(http.StatusNotModified)
		return
	}

	if c.Request.Method == http.MethodHead {
		c.Header("Content-Type", img.contentType)
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, img.contentType, img.data)
}
