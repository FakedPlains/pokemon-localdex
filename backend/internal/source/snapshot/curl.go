package snapshot

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	maxCurlStderrBytes = 8 << 10  // 8 KiB cap for curl stderr diagnostics
	maxCurlHeaderBytes = 64 << 10 // 64 KiB cap when reading curl dumped response headers
)

// limitedBuffer captures up to limit bytes and silently discards the remainder so subprocess
// stderr cannot exhaust memory or block on a full pipe write.
type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := l.limit - l.buf.Len(); remaining > 0 {
		if len(p) > remaining {
			p = p[:remaining]
		}
		_, _ = l.buf.Write(p)
	}
	return n, nil
}

func (l *limitedBuffer) String() string {
	return l.buf.String()
}

// buildCurlArgs builds single-hop curl arguments without -L so redirect hops are resolved
// and validated against Client.AllowedHosts in Go before issuing the next request.
func (c *Client) buildCurlArgs(targetURL, headerPath string) []string {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	secs := int(timeout.Seconds())
	if secs <= 0 {
		secs = 30
	}
	args := []string{
		"-sS", "--compressed",
		"--proto", "=http,https",
		"--max-filesize", fmt.Sprintf("%d", c.effectiveMaxBodyBytes()),
		"--max-time", fmt.Sprintf("%d", secs),
		"-A", c.effectiveUserAgent(),
	}
	if headerPath != "" {
		args = append(args, "-D", headerPath)
	}
	if c.AcceptLanguage != "" {
		args = append(args, "-H", "Accept-Language: "+c.AcceptLanguage)
	}
	return append(args, "--", targetURL)
}

// fetchViaCurl executes a bounded curl GET and manually follows up to maxRedirects-1
// redirect hops, validating every Location target against AllowedHosts before contacting it.
func (c *Client) fetchViaCurl(ctx context.Context, targetURL string) (string, error) {
	currentURL := targetURL
	for hop := 0; ; hop++ {
		if err := c.validateTargetURL(currentURL); err != nil {
			if hop > 0 {
				return "", fmt.Errorf("%w: %w", errRedirectBlocked, err)
			}
			return "", err
		}

		body, status, location, err := c.fetchViaCurlOnce(ctx, currentURL)
		if err != nil {
			return "", err
		}

		if isRedirectStatus(status) && location != "" {
			if hop+1 >= maxRedirects {
				return "", fmt.Errorf("%w: stopped after %d redirects", errRedirectBlocked, maxRedirects)
			}
			base, parseErr := url.Parse(currentURL)
			if parseErr != nil {
				return "", fmt.Errorf("%w: parse base URL %q: %w", errRedirectBlocked, currentURL, parseErr)
			}
			rel, parseErr := url.Parse(location)
			if parseErr != nil {
				return "", fmt.Errorf("%w: parse redirect location %q: %w", errRedirectBlocked, location, parseErr)
			}
			currentURL = base.ResolveReference(rel).String()
			continue
		}

		if status == http.StatusNotFound {
			return "", fmt.Errorf("%w: %s", ErrPageNotFound, currentURL)
		}
		if status < 200 || status >= 300 {
			return "", fmt.Errorf("curl fetch %s failed: status=%d", currentURL, status)
		}
		return body, nil
	}
}

func (c *Client) fetchViaCurlOnce(ctx context.Context, targetURL string) (string, int, string, error) {
	hdrFile, err := os.CreateTemp("", "localdex-curl-hdr-*")
	if err != nil {
		return "", 0, "", fmt.Errorf("create curl header temp file: %w", err)
	}
	hdrPath := hdrFile.Name()
	// Close before launching curl so Windows does not block subprocess writes to the temp file.
	_ = hdrFile.Close()
	defer os.Remove(hdrPath)

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "curl", c.buildCurlArgs(targetURL, hdrPath)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", 0, "", fmt.Errorf("curl stdout pipe: %w", err)
	}
	errBuf := &limitedBuffer{limit: maxCurlStderrBytes}
	cmd.Stderr = errBuf

	if err := cmd.Start(); err != nil {
		return "", 0, "", fmt.Errorf("curl start: %w", err)
	}

	limit := c.effectiveMaxBodyBytes()
	data, readErr := io.ReadAll(io.LimitReader(stdout, limit+1))
	exceeded := int64(len(data)) > limit
	if exceeded {
		// Terminate curl immediately once stdout exceeds the cap so compressed or chunked
		// upstream responses cannot exhaust memory in a 1C1G worker container.
		cancel()
	}

	waitErr := cmd.Wait()
	if exceeded {
		return "", 0, "", formatBodyLimitError(limit)
	}
	if readErr != nil {
		return "", 0, "", fmt.Errorf("curl read stdout: %w", readErr)
	}
	if waitErr != nil {
		return "", 0, "", fmt.Errorf("curl error: %w (%s)", waitErr, strings.TrimSpace(errBuf.String()))
	}

	status, location, hdrErr := parseCurlHeaderFile(hdrPath)
	if hdrErr != nil {
		return "", 0, "", hdrErr
	}
	return string(data), status, location, nil
}

func parseCurlHeaderFile(path string) (int, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", fmt.Errorf("open curl header file: %w", err)
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxCurlHeaderBytes))
	if err != nil {
		return 0, "", fmt.Errorf("read curl header file: %w", err)
	}

	var status int
	var location string
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "HTTP/") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 {
				if code, convErr := strconv.Atoi(fields[1]); convErr == nil {
					// Reset Location on each new HTTP status block (e.g. after 100 Continue).
					status = code
					location = ""
				}
			}
			continue
		}
		if key, val, ok := strings.Cut(trimmed, ":"); ok && strings.EqualFold(strings.TrimSpace(key), "Location") {
			location = strings.TrimSpace(val)
		}
	}
	if status == 0 {
		return 0, "", fmt.Errorf("missing HTTP status in curl response headers")
	}
	return status, location, nil
}

func isRedirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}
