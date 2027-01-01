package api

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestServerErrorAndPanicLogging(t *testing.T) {
	var buf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(origOut)

	srv := NewServer(nil, Config{ImageProxyRateLimit: -1})
	srv.Engine().GET("/test-log-ok", func(c *gin.Context) {
		respondOK(c, gin.H{"ok": true})
	})
	srv.Engine().GET("/test-log-panic", func(c *gin.Context) {
		panic("boom-with-stack")
	})
	srv.Engine().GET("/test-log-biz-fail", func(c *gin.Context) {
		respondLoggedFail(c, CodeBusinessError, "CalculateDamage", "未知招式", errors.New("unknown move"))
	})
	srv.Engine().GET("/test-log-internal", func(c *gin.Context) {
		respondInternalError(c, "ListPokemon", errors.New("db connection refused"))
	})

	// 1. Normal 200 OK request omits code= in access log.
	buf.Reset()
	recOK := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/test-log-ok", nil))
	if got := buf.String(); !strings.Contains(got, "[API] GET /test-log-ok 200 ") || strings.Contains(got, "code=") {
		t.Fatalf("unexpected normal access log: %q", got)
	}

	// 2. Unknown route logs code=40400 alongside HTTP 200.
	buf.Reset()
	rec404 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if got := buf.String(); !strings.Contains(got, "200 code=40400") {
		t.Fatalf("expected access log to include code=40400, got: %q", got)
	}

	// 3. Panic logs recovered value, stack trace, and code=50000 access log.
	buf.Reset()
	recPanic := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recPanic, httptest.NewRequest(http.MethodGet, "/test-log-panic", nil))
	gotPanic := buf.String()
	if !strings.Contains(gotPanic, "[API] panic recovered (GET /test-log-panic): boom-with-stack") {
		t.Fatalf("missing panic header in log: %q", gotPanic)
	}
	if !strings.Contains(gotPanic, "TestServerErrorAndPanicLogging") {
		t.Fatalf("expected stack trace in panic log, got: %q", gotPanic)
	}
	if !strings.Contains(gotPanic, "200 code=50000") {
		t.Fatalf("expected code=50000 in access log after panic, got: %q", gotPanic)
	}

	// 4. respondLoggedFail emits detailed error log and code=42200 access log.
	buf.Reset()
	recBiz := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recBiz, httptest.NewRequest(http.MethodGet, "/test-log-biz-fail", nil))
	gotBiz := buf.String()
	if !strings.Contains(gotBiz, "[API] CalculateDamage failed (code=42200 GET /test-log-biz-fail): unknown move") {
		t.Fatalf("missing logged business error: %q", gotBiz)
	}
	if !strings.Contains(gotBiz, "200 code=42200") {
		t.Fatalf("expected code=42200 in access log, got: %q", gotBiz)
	}

	// 5. respondInternalError sanitizes long/CRLF URI and logs error + code=50000.
	buf.Reset()
	recInt := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test-log-internal", nil)
	req.URL.RawQuery = "q=foo\r\nbar"
	srv.Handler().ServeHTTP(recInt, req)
	gotInt := buf.String()
	if !strings.Contains(gotInt, "[API] ListPokemon failed (GET /test-log-internal?q=foo  bar): db connection refused") {
		t.Fatalf("expected sanitized URI in internal error log, got: %q", gotInt)
	}
	if !strings.Contains(gotInt, "200 code=50000") {
		t.Fatalf("expected code=50000 in access log, got: %q", gotInt)
	}
}
