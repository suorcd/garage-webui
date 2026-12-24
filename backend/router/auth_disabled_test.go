package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"khairul169/garage-webui/utils"
)

func TestAuthDisabledOverridesConfiguredCredentials(t *testing.T) {
	garage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/DeleteKey" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(garage.Close)

	t.Setenv("AUTH_USER_PASS", "admin:hash")
	t.Setenv("AUTH_DISABLED", "true")
	t.Setenv("API_BASE_URL", garage.URL)
	t.Setenv("API_ADMIN_KEY", "test-admin-key")

	utils.InitCacheManager()
	handler := newTestAPIHandler()

	readReq := httptest.NewRequest(http.MethodGet, "/config", nil)
	readRec := httptest.NewRecorder()
	handler.ServeHTTP(readRec, readReq)
	if readRec.Code != http.StatusOK {
		t.Fatalf("expected a protected GET to return 200, got %d: %s", readRec.Code, readRec.Body.String())
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/auth/status", nil)
	statusRec := httptest.NewRecorder()
	handler.ServeHTTP(statusRec, statusReq)
	if statusRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", statusRec.Code, statusRec.Body.String())
	}

	var status authStatusResponse
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("cannot decode status: %v", err)
	}
	if status.Enabled {
		t.Error("expected enabled false when auth is disabled, got true")
	}
	if !status.Authenticated {
		t.Error("expected authenticated true when auth is disabled, got false")
	}
	if status.Role != "admin" {
		t.Errorf("expected role admin when auth is disabled, got %q", status.Role)
	}

	mutationReq := httptest.NewRequest(http.MethodPost, "/v2/DeleteKey?id=key-1", strings.NewReader(`{}`))
	mutationReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	mutationRec := httptest.NewRecorder()
	handler.ServeHTTP(mutationRec, mutationReq)
	if mutationRec.Code != http.StatusOK {
		t.Fatalf("expected a mutation to return 200, got %d: %s", mutationRec.Code, mutationRec.Body.String())
	}
}

func TestAuthStillRejectsRequestsWithoutSessionWhenEnabled(t *testing.T) {
	t.Setenv("AUTH_USER_PASS", "admin:hash")
	t.Setenv("AUTH_DISABLED", "")

	handler := newTestAPIHandler()

	req := httptest.NewRequest(http.MethodGet, "/config", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401 when auth is enabled, got %d: %s", rec.Code, rec.Body.String())
	}
}
