package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"khairul169/garage-webui/utils"

	"github.com/aws/aws-sdk-go-v2/credentials"
)

func assertSecurityHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	}
	for name, value := range want {
		if got := rec.Header().Get(name); got != value {
			t.Errorf("expected %s %q, got %q", name, value, got)
		}
	}
}

func TestSensitiveResponsesHaveSecurityHeadersAndNoStore(t *testing.T) {
	t.Setenv("AUTH_DISABLED", "true")
	t.Setenv("AUTH_USER_PASS", "")
	t.Setenv("S3_ENDPOINT_URL", "http://127.0.0.1:3900")
	t.Setenv("S3_REGION", "garage")

	utils.InitCacheManager()
	utils.Cache.Set("key:test-bucket:read", &bucketAccess{
		S3Bucket: "test-bucket",
		Credentials: credentials.NewStaticCredentialsProvider(
			"test-access-key",
			"test-secret-key",
			"",
		),
	}, time.Hour)

	handler := newTestAPIHandler()

	for _, path := range []string{"/auth/status", "/config"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: expected status 200, got %d: %s", path, rec.Code, rec.Body.String())
		}
		assertSecurityHeaders(t, rec)
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s: expected Cache-Control no-store, got %q", path, got)
		}
	}

	body := `{"key":"photos/a.txt","expiresSeconds":3600}`
	req := httptest.NewRequest(http.MethodPost, "/buckets/test-bucket/presign", strings.NewReader(body))
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST presign: expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	assertSecurityHeaders(t, rec)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("POST presign: expected Cache-Control no-store, got %q", got)
	}
}
