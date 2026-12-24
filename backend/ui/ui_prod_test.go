//go:build prod
// +build prod

package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entryJSName finds the built entry chunk in dist/assets.
func entryJSName(t *testing.T) string {
	t.Helper()

	matches, err := filepath.Glob("dist/assets/index-*.js")
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one entry chunk, found %v (err %v)", matches, err)
	}

	return filepath.Base(matches[0])
}

// bakedBase reads the base path the build baked into index.html: the
// entry script reference holds it. A root build references /assets/...,
// a subpath build references /sub/assets/....
func bakedBase(t *testing.T) string {
	t.Helper()

	index, err := os.ReadFile(filepath.Join("dist", "index.html"))
	if err != nil {
		t.Fatalf("read dist index.html: %v", err)
	}

	html := string(index)
	start := strings.Index(html, `src="`)
	if start < 0 {
		t.Fatalf("dist index.html holds no entry script reference")
	}

	rest := html[start+len(`src="`):]
	end := strings.Index(rest, "/assets/")
	if end < 0 {
		t.Fatalf("dist index.html holds no asset reference")
	}

	return rest[:end]
}

func get(t *testing.T, mux http.Handler, path string) (int, string, http.Header) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}

	return rec.Code, string(body), rec.Header()
}

func TestServeUIAddsBasePathToIndex(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	code, body, header := get(t, mux, "/sub/")
	if code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", code)
	}
	if !strings.Contains(header.Get("Content-Type"), "text/html") {
		t.Fatalf("expected text/html, got %q", header.Get("Content-Type"))
	}
	if !strings.Contains(body, `window.__BASE_PATH = "/sub"`) {
		t.Fatalf("index does not set __BASE_PATH to /sub")
	}
	if strings.Contains(body, "%BASE_PATH%") {
		t.Fatalf("index still holds the %%BASE_PATH%% placeholder")
	}
	if strings.Contains(body, `src="/assets/`) || strings.Contains(body, `href="/assets/`) {
		t.Fatalf("index still holds an asset reference without the base path")
	}
	if strings.Contains(body, "/sub/sub/") {
		t.Fatalf("index holds a doubled base path")
	}
}

func TestServeUIJSAssetIsServedUnchanged(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	name := entryJSName(t)
	want, err := os.ReadFile(filepath.Join("dist", "assets", name))
	if err != nil {
		t.Fatalf("read dist entry chunk: %v", err)
	}

	code, body, header := get(t, mux, "/sub/assets/"+name)
	if code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", code)
	}
	if !strings.Contains(header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("expected text/javascript, got %q", header.Get("Content-Type"))
	}
	if body != string(want) {
		t.Fatalf("served JS differs from the built file")
	}
}

func TestServeUIMissingAssetReturnsNotFound(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	code, body, _ := get(t, mux, "/sub/assets/missing.js")
	if code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", code, body)
	}
	if strings.Contains(body, "window.__BASE_PATH") {
		t.Fatalf("missing asset returned the index document")
	}
}

func TestServeUICacheControl(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	name := entryJSName(t)
	code, _, header := get(t, mux, "/sub/assets/"+name)
	if code != http.StatusOK {
		t.Fatalf("expected status 200 for the entry chunk, got %d", code)
	}
	if got := header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("expected an immutable cache header for a hashed asset, got %q", got)
	}

	code, _, header = get(t, mux, "/sub/")
	if code != http.StatusOK {
		t.Fatalf("expected status 200 for index.html, got %d", code)
	}
	if got := header.Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("expected a no-cache header for index.html, got %q", got)
	}
}

func TestServeUISecurityHeaders(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	name := entryJSName(t)
	for _, path := range []string{"/sub/", "/sub/assets/" + name} {
		code, _, header := get(t, mux, path)
		if code != http.StatusOK {
			t.Fatalf("GET %s: expected status 200, got %d", path, code)
		}

		want := map[string]string{
			"X-Content-Type-Options": "nosniff",
			"X-Frame-Options":        "DENY",
			"Referrer-Policy":        "no-referrer",
		}
		for name, value := range want {
			if got := header.Get(name); got != value {
				t.Errorf("GET %s: expected %s %q, got %q", path, name, value, got)
			}
		}

		csp := header.Get("Content-Security-Policy")
		for _, directive := range []string{
			"default-src 'self'",
			"script-src 'self' 'unsafe-inline'",
			"style-src 'self' 'unsafe-inline'",
			"frame-ancestors 'none'",
		} {
			if !strings.Contains(csp, directive) {
				t.Errorf("GET %s: expected CSP %q, got %q", path, directive, csp)
			}
		}
	}
}

func TestServeUIFallsBackToIndexForDeepPaths(t *testing.T) {
	t.Setenv("BASE_PATH", "/sub")

	mux := http.NewServeMux()
	ServeUI(mux)

	code, body, _ := get(t, mux, "/sub/buckets/abc")
	if code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", code)
	}
	if !strings.Contains(body, `window.__BASE_PATH = "/sub"`) {
		t.Fatalf("fallback index does not set __BASE_PATH to /sub")
	}
}

func TestServeUIAtRoot(t *testing.T) {
	if bakedBase(t) != "" {
		t.Skip("dist is a subpath build, so the root case does not apply")
	}

	t.Setenv("BASE_PATH", "")

	mux := http.NewServeMux()
	ServeUI(mux)

	code, body, _ := get(t, mux, "/")
	if code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", code)
	}
	if !strings.Contains(body, `window.__BASE_PATH = ""`) {
		t.Fatalf("index does not set __BASE_PATH to an empty string")
	}
	if !strings.Contains(body, `src="/assets/`) {
		t.Fatalf("index does not reference the entry chunk at the root")
	}
}
