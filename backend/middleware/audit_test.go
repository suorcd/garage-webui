package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"khairul169/garage-webui/utils"
)

func captureAuditOutput(t *testing.T, run func()) (string, string) {
	t.Helper()

	oldStdout, oldStderr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("cannot create stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		outR.Close()
		outW.Close()
		t.Fatalf("cannot create stderr pipe: %v", err)
	}

	os.Stdout, os.Stderr = outW, errW
	defer func() {
		os.Stdout, os.Stderr = oldStdout, oldStderr
	}()

	run()

	outW.Close()
	errW.Close()
	outBytes, err := io.ReadAll(outR)
	if err != nil {
		t.Fatalf("cannot read stdout: %v", err)
	}
	errBytes, err := io.ReadAll(errR)
	if err != nil {
		t.Fatalf("cannot read stderr: %v", err)
	}
	outR.Close()
	errR.Close()

	return string(outBytes), string(errBytes)
}

func TestAuditMiddlewareLogsStateChanges(t *testing.T) {
	t.Setenv("AUTH_USER_PASS", "alice:test-hash")
	t.Setenv("AUTH_DISABLED", "")
	sessionMgr := utils.InitSessionManager()

	handler := sessionMgr.LoadAndSave(AuditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))

	stdout, _ := captureAuditOutput(t, func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v2/DeleteKey", nil))
	})

	line := strings.TrimSpace(stdout)
	var event struct {
		User   string `json:"user"`
		Method string `json:"method"`
		Path   string `json:"path"`
		Status int    `json:"status"`
		Time   string `json:"time"`
	}
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatalf("cannot decode the audit line %q: %v", line, err)
	}

	if event.User != "alice" {
		t.Errorf("expected user alice, got %q", event.User)
	}
	if event.Method != http.MethodPost {
		t.Errorf("expected method POST, got %q", event.Method)
	}
	if event.Path != "/v2/DeleteKey" {
		t.Errorf("expected path /v2/DeleteKey, got %q", event.Path)
	}
	if event.Status != http.StatusNoContent {
		t.Errorf("expected status 204, got %d", event.Status)
	}
	if event.Time == "" {
		t.Error("expected a timestamp")
	}
}

func TestAuditMiddlewareWritesWholeJSONLineToStdout(t *testing.T) {
	t.Setenv("AUTH_USER_PASS", "alice:test-hash")
	t.Setenv("AUTH_DISABLED", "")
	sessionMgr := utils.InitSessionManager()

	handler := sessionMgr.LoadAndSave(AuditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))

	stdout, stderr := captureAuditOutput(t, func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v2/DeleteKey", nil))
	})

	if stderr != "" {
		t.Fatalf("expected the audit line on stdout only, got stderr %q", stderr)
	}
	if !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("expected one newline-terminated line on stdout, got %q", stdout)
	}
	line := strings.TrimSuffix(stdout, "\n")
	if strings.Contains(line, "\n") {
		t.Fatalf("expected one line on stdout, got %q", stdout)
	}

	var event auditEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatalf("expected the whole stdout line to be JSON without a prefix, got %q: %v", line, err)
	}
	if event.Method != http.MethodPost || event.Path != "/v2/DeleteKey" {
		t.Fatalf("unexpected audit event: %+v", event)
	}
}

func TestAuditMiddlewareUsesSessionUsername(t *testing.T) {
	t.Setenv("AUTH_USER_PASS", "admin:test-hash")
	t.Setenv("AUTH_DISABLED", "")

	sessionMgr := utils.InitSessionManager()
	req := httptest.NewRequest(http.MethodPost, "/v2/DeleteKey", nil)
	ctx, err := sessionMgr.Load(req.Context(), "")
	if err != nil {
		t.Fatalf("cannot load the session: %v", err)
	}
	sessionMgr.Put(ctx, "username", "viewer")
	req = req.WithContext(ctx)

	handler := AuditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	stdout, _ := captureAuditOutput(t, func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	})

	line := strings.TrimSpace(stdout)
	if !strings.Contains(line, `"user":"viewer"`) {
		t.Fatalf("expected the session username in the audit line, got %s", line)
	}
}

func TestAuditMiddlewareSkipsPresignRequest(t *testing.T) {
	t.Setenv("AUTH_USER_PASS", "alice:test-hash")
	t.Setenv("AUTH_DISABLED", "")
	sessionMgr := utils.InitSessionManager()

	handler := sessionMgr.LoadAndSave(AuditMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	stdout, _ := captureAuditOutput(t, func() {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/buckets/b1/presign", nil))
	})

	if got := strings.TrimSpace(stdout); got != "" {
		t.Fatalf("expected no audit line for a presign request, got %q", got)
	}
}
