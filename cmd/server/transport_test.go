package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"testing/fstest"
	"time"
)

func TestTrustedProxy(t *testing.T) {
	prefixes := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	for _, sample := range []struct{ peer, forwarded, want string }{
		{"127.0.0.1:1234", "192.0.2.10", "192.0.2.10:0"},
		{"192.0.2.20:1234", "192.0.2.10", "192.0.2.20:1234"},
		{"127.0.0.1:1234", "192.0.2.10, 127.0.0.1", "192.0.2.10:0"},
		{"127.0.0.1:1234", "invalid", "127.0.0.1:1234"},
	} {
		request := httptest.NewRequest("GET", "/", nil)
		request.RemoteAddr = sample.peer
		request.Header.Set("X-Forwarded-For", sample.forwarded)
		proxyIP(request, prefixes)
		if request.RemoteAddr != sample.want {
			t.Errorf("peer %s: got %s, want %s", sample.peer, request.RemoteAddr, sample.want)
		}
	}
}

func TestFrontendCaching(t *testing.T) {
	handler := middleware(frontend(fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}, "assets/app-abcdefgh.js": {Data: []byte("const value=1;")}}), nil, true, time.Second)
	for _, sample := range []struct {
		path, cache string
		status      int
	}{
		{"/", "no-cache", 200}, {"/developer", "no-cache", 200}, {"/student/results", "no-cache", 200}, {"/assets/app-abcdefgh.js", "public, max-age=31536000, immutable", 200}, {"/assets/missing.js", "", 404},
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, sample.path, nil))
		if response.Code != sample.status || response.Header().Get("Cache-Control") != sample.cache || response.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: status=%d cache=%s", sample.path, response.Code, response.Header().Get("Cache-Control"))
		}
	}
}
